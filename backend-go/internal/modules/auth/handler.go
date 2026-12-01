package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/files"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Access reads what a user may do.
type Access interface {
	PlatformRole(context.Context, uuid.UUID) (rbac.Role, bool, error)
	PlatformPermissions(context.Context, uuid.UUID) ([]rbac.Permission, error)
	TeamRoles(context.Context, uuid.UUID) (map[uuid.UUID]rbac.Role, error)
	TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]rbac.Permission, error)
}

// Memberships lists a user's teams.
type Memberships interface {
	ListForUser(context.Context, uuid.UUID) ([]teams.Membership, error)
}

// Handler answers the sign-in addresses.
type Handler struct {
	Service     *Service
	Access      Access
	Memberships Memberships
	Cookies     security.Cookies
	Responder   httpx.Responder
	Guard       rbac.Guard
	// Modules are the optional modules the program is built with, which the screens are told.
	Modules []string
}

// Routes adds every sign-in address under /auth.
func (h Handler) Routes(r chi.Router) {
	handle := h.Responder.Handle
	r.Get("/auth/config", handle(h.config))
	r.Post("/auth/register", handle(h.register))
	// Joining by an invitation makes an account, so it belongs here rather than with teams.
	r.Post("/team-invitations/register", handle(h.registerInvited))
	r.Post("/auth/login", handle(h.login))
	r.Post("/auth/email/check", handle(h.checkEmail))
	r.Post("/auth/email/verify", handle(h.verifyEmail))
	r.Post("/auth/verification/resend", handle(h.resendVerification))
	// An invitation an administrator sent, taken up by whoever holds its link.
	r.Post("/auth/invitations/check", handle(h.checkInvitation))
	r.Post("/auth/invitations/accept", handle(h.acceptInvitation))
	r.Post("/auth/password/forgot", handle(h.forgotPassword))
	r.Post("/auth/password/check", handle(h.checkReset))
	r.Post("/auth/password/reset", handle(h.resetPassword))
	r.Post("/auth/otp/request", handle(h.requestCode))
	r.Post("/auth/otp/verify", handle(h.verifyCode))
	r.Get("/auth/registration", handle(h.registration))
	r.Post("/auth/registration", handle(h.completeRegistration))
	r.Get("/auth/link", handle(h.pendingLink))
	r.Get("/auth/mfa", handle(h.challenge))
	r.Post("/auth/mfa/verify", handle(h.completeChallenge))
	h.passkeyRoutes(r)
	r.Get("/auth/oauth/{provider}/start", h.startProvider)
	r.Get("/auth/oauth/{provider}/callback", h.providerCallback)

	r.Group(func(r chi.Router) {
		r.Use(RequireSignedIn(h.Responder))
		r.Get("/auth/me", handle(h.me))
		r.Post("/auth/logout-all", handle(h.logoutAll))
	})
	// The answer is the session, as the team chosen is part of it.
	r.With(h.Guard.RequireTeam(teams.ReadTeam)).Post("/teams/{teamId}/switch", handle(h.switchTeam))
}

// SessionRoutes adds the addresses that work on the cookies themselves. They must not be behind Authenticate: asking
// for new tokens is not activity, or an idle session would renew itself by asking whether it may be renewed.
func (h Handler) SessionRoutes(r chi.Router) {
	r.Post("/auth/refresh", h.Responder.Handle(h.refresh))
	r.Post("/auth/logout", h.Responder.Handle(h.logout))
	// Ending a view works however it stands, ended already included, and asks nothing about who is looking.
	r.Post("/support/end", h.Responder.Handle(h.endSupport))
}

// CrossSiteRoutes adds the address a provider posts to from its own site. It must not be behind the cross-origin
// check; the state it brings and the browser's cookie protect it.
func (h Handler) CrossSiteRoutes(r chi.Router) {
	r.Post("/auth/oauth/{provider}/callback", h.providerCallback)
}

// The cookies that carry a step not yet finished.
const (
	registrationCookie = "registration_token"
	linkCookie         = "link_token"
	bindingCookie      = "oauth_binding"
	challengeCookie    = "mfa_token"
	flowPath           = "/api/v1/auth"
)

func (h Handler) setFlowCookie(w http.ResponseWriter, name, value string, lifetime time.Duration, sameSite http.SameSite) {
	cookie := &http.Cookie{
		Name: name, Value: value, Path: flowPath, HttpOnly: true, Secure: h.Cookies.Secure, SameSite: sameSite,
		MaxAge: int(lifetime.Seconds()),
	}
	if value == "" {
		cookie.MaxAge = -1
	}
	http.SetCookie(w, cookie)
}

func cookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h Handler) config(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	allow, err := h.Service.o.Settings.AllowRegistration(ctx)
	if err != nil {
		return err
	}
	required, err := h.Service.o.Settings.RequiredFields(ctx)
	if err != nil {
		return err
	}
	providers, err := h.Service.Providers(ctx)
	if err != nil {
		return err
	}
	codes, err := h.Service.codes(ctx)
	if err != nil {
		return err
	}
	passkeys, err := h.Service.PasskeysOn(ctx)
	if err != nil {
		return err
	}
	response := ConfigResponse{
		AllowRegistration: allow, RequiredFields: orEmpty(required), Providers: providers, Passkeys: passkeys,
		Modules: orEmpty(h.Modules),
	}
	if h.Service.o.Captcha != nil {
		response.Captcha = &CaptchaConfig{SiteKey: h.Service.o.CaptchaSiteKey}
	}
	if sms := h.Service.o.SMS; codes {
		response.Mobile = &MobileConfig{DefaultCountry: sms.DefaultCountry, Countries: Countries(sms)}
	}
	httpx.JSON(w, http.StatusOK, response)
	return nil
}

// answer sends the outcome of a step, setting the cookies that go with it.
func (h Handler) answer(w http.ResponseWriter, r *http.Request, result Result) error {
	response := ResultResponse{Status: result.Outcome}
	switch result.Outcome {
	case SignedIn:
		session, err := h.session(r.Context(), principal.Principal{UserID: result.UserID, SessionID: result.Tokens.SessionID})
		if err != nil {
			return err
		}
		h.Cookies.Set(w, result.Tokens)
		// Whoever has just signed in is not looking as anyone.
		h.Cookies.ClearSupport(w)
		h.setFlowCookie(w, linkCookie, "", 0, http.SameSiteLaxMode)
		h.setFlowCookie(w, challengeCookie, "", 0, http.SameSiteLaxMode)
		response.Session = &session
	case SecondStepRequired:
		h.setFlowCookie(w, challengeCookie, result.Pending, ChallengeLifetime, http.SameSiteLaxMode)
	case RegistrationRequired:
		h.setFlowCookie(w, registrationCookie, result.Pending, RegistrationLifetime, http.SameSiteLaxMode)
	}
	httpx.JSON(w, http.StatusOK, response)
	return nil
}

// step reads a request body, performs one step and answers with its outcome.
func step[T any](h Handler, w http.ResponseWriter, r *http.Request, perform func(context.Context, T) (Result, error)) error {
	var input T
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	result, err := perform(r.Context(), input)
	if err != nil {
		return err
	}
	return h.answer(w, r, result)
}

func (h Handler) register(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in registerRequest) (Result, error) {
		return h.Service.Register(ctx, in.Details, in.Password, in.CaptchaToken)
	})
}

func waitingLink(r *http.Request, asked bool) string {
	if !asked {
		return ""
	}
	return cookieValue(r, linkCookie)
}

func (h Handler) login(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in loginRequest) (Result, error) {
		return h.Service.Login(ctx, in.Email, in.Password, in.Remember, waitingLink(r, in.Link), in.CaptchaToken)
	})
}

func (h Handler) refresh(w http.ResponseWriter, r *http.Request) error {
	token := h.Cookies.Refresh(r)
	if token == "" {
		return httpx.Unauthorized()
	}
	tokens, err := h.Service.o.Sessions.Refresh(r.Context(), token)
	if errors.Is(err, security.ErrSessionEnded) {
		h.Cookies.Clear(w)
		return httpx.Unauthorized()
	}
	if err != nil {
		return err
	}
	h.Cookies.Set(w, tokens)
	httpx.NoContent(w)
	return nil
}

func (h Handler) logout(w http.ResponseWriter, r *http.Request) error {
	// The browser forgets the sign-in even if the server cannot end it, and the answer then says so.
	h.Cookies.Clear(w)
	if _, err := h.Service.o.Sessions.EndSupport(r.Context(), h.Cookies.Support(r)); err != nil {
		return err
	}
	if err := h.Service.o.Sessions.End(r.Context(), h.Cookies.Access(r), h.Cookies.Refresh(r)); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// endSupport stops a view of someone else's account. The sign-in of whoever was looking goes on as it was.
func (h Handler) endSupport(w http.ResponseWriter, r *http.Request) error {
	h.Cookies.ClearSupport(w)
	if _, err := h.Service.o.Sessions.EndSupport(r.Context(), h.Cookies.Support(r)); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) logoutAll(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	if err := h.Service.o.Sessions.EndAll(r.Context(), who.UserID, security.ReasonSignedOutAll); err != nil {
		return err
	}
	h.Cookies.Clear(w)
	httpx.NoContent(w)
	return nil
}

func (h Handler) checkEmail(w http.ResponseWriter, r *http.Request) error {
	var in tokenRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	link, err := h.Service.CheckEmailLink(r.Context(), in.Token)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, emailLinkResponse{Email: link.Email, Purpose: link.Purpose})
	return nil
}

func (h Handler) verifyEmail(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in verifyEmailRequest) (Result, error) {
		return h.Service.VerifyEmail(ctx, in.Token, in.Password, in.Remember)
	})
}

// send reads a body, performs something and answers that it is done.
func send[T any](w http.ResponseWriter, r *http.Request, perform func(context.Context, T) error) error {
	var input T
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := perform(r.Context(), input); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) resendVerification(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in emailRequest) error {
		return h.Service.ResendVerification(ctx, in.Email, in.CaptchaToken)
	})
}

func (h Handler) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in emailRequest) error {
		return h.Service.ForgotPassword(ctx, in.Email, in.CaptchaToken)
	})
}

func (h Handler) checkInvitation(w http.ResponseWriter, r *http.Request) error {
	var in tokenRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	offer, err := h.Service.CheckInvitation(r.Context(), in.Token)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, offer)
	return nil
}

func (h Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in acceptRequest) (Result, error) {
		return h.Service.AcceptInvitation(ctx, in.Token, in.Name, in.Password, in.AcceptTerms)
	})
}

func (h Handler) checkReset(w http.ResponseWriter, r *http.Request) error {
	var in tokenRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	email, err := h.Service.CheckResetLink(r.Context(), in.Token)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, emailRequest{Email: email})
	return nil
}

func (h Handler) resetPassword(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in resetRequest) error {
		return h.Service.ResetPassword(ctx, in.Token, in.Password)
	})
}

func (h Handler) requestCode(w http.ResponseWriter, r *http.Request) error {
	var in codeRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	phone, err := h.Service.RequestCode(r.Context(), in.Phone, in.Country, in.CaptchaToken)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, codeResponse{
		Phone: phone, ResendAfterSeconds: int(CodeResend.Seconds()), ExpiresInSeconds: int(CodeLifetime.Seconds()),
	})
	return nil
}

func (h Handler) verifyCode(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in verifyCodeRequest) (Result, error) {
		return h.Service.VerifyCode(ctx, in.Phone, in.Country, in.Code, in.Remember, waitingLink(r, in.Link))
	})
}

func (h Handler) registration(w http.ResponseWriter, r *http.Request) error {
	pending, err := h.Service.PendingRegistration(r.Context(), cookieValue(r, registrationCookie))
	if err != nil {
		return err
	}
	required, err := h.Service.o.Settings.RequiredFields(r.Context())
	if err != nil {
		return err
	}
	response := registrationResponse{Method: pending.Method, Phone: pending.Phone, RequiredFields: orEmpty(required)}
	if identity := pending.Identity; identity != nil {
		response.Email, response.EmailLocked = identity.Email, pending.ProvenEmail() != ""
		response.FirstName, response.LastName = identity.FirstName, identity.LastName
	}
	httpx.JSON(w, http.StatusOK, response)
	return nil
}

func (h Handler) completeRegistration(w http.ResponseWriter, r *http.Request) error {
	var in Details
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	result, err := h.Service.CompleteRegistration(r.Context(), cookieValue(r, registrationCookie), in)
	if err != nil {
		return err
	}
	h.setFlowCookie(w, registrationCookie, "", 0, http.SameSiteLaxMode)
	return h.answer(w, r, result)
}

func (h Handler) pendingLink(w http.ResponseWriter, r *http.Request) error {
	waiting, err := h.Service.PendingLink(r.Context(), cookieValue(r, linkCookie))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, linkResponse{Provider: waiting.Provider, Email: waiting.Email})
	return nil
}

// depart gives the browser its half of the visit. A provider that answers by cross-site form submission needs a cookie
// the browser sends with one, which is only possible over https.
func (h Handler) depart(w http.ResponseWriter, departure Departure) {
	sameSite := http.SameSiteLaxMode
	if departure.FormPost {
		sameSite = http.SameSiteNoneMode
	}
	h.setFlowCookie(w, bindingCookie, departure.Binding, flowLifetime, sameSite)
}

// toScreen sends the browser to a screen of the application.
func (h Handler) toScreen(w http.ResponseWriter, r *http.Request, path string, query url.Values) {
	if len(query) > 0 {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		path += separator + query.Encode()
	}
	http.Redirect(w, r, h.Service.o.AppOrigin+path, http.StatusSeeOther)
}

func nextQuery(next string) url.Values {
	query := url.Values{}
	if next != "" && next != "/" {
		query.Set("next", next)
	}
	return query
}

// startProvider is opened by the browser itself, so problems lead to a screen rather than an answer in JSON.
func (h Handler) startProvider(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	departure, err := h.Service.StartProvider(r.Context(), security.Method(chi.URLParam(r, "provider")), StartOptions{
		Next: query.Get("next"), Remember: query.Get("remember") == "1", Link: waitingLink(r, query.Get("link") == "1"),
	})
	if err != nil {
		h.leadToProblem(w, r, "", err)
		return
	}
	h.depart(w, departure)
	http.Redirect(w, r, departure.URL, http.StatusSeeOther)
}

// connectProvider is asked for by the application, which then sends the browser on. Being a change, it cannot be
// started by another site.
func (h Handler) connectProvider(w http.ResponseWriter, r *http.Request) error {
	var in connectRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	departure, err := h.Service.StartProvider(r.Context(), security.Method(chi.URLParam(r, "provider")),
		StartOptions{Next: in.Next, Connect: true, Password: in.CurrentPassword})
	if err != nil {
		return err
	}
	h.depart(w, departure)
	httpx.JSON(w, http.StatusOK, urlResponse{URL: departure.URL})
	return nil
}

func (h Handler) leadToProblem(w http.ResponseWriter, r *http.Request, next string, err error) {
	code := ErrProviderFailed
	var known ProviderError
	if errors.As(err, &known) {
		code = known
	} else {
		h.Responder.Logger.ErrorContext(r.Context(), "provider sign-in failed", "error", err.Error(),
			"request_id", requestmeta.From(r.Context()).RequestID)
	}
	query := nextQuery(next)
	query.Set("error", string(code))
	h.toScreen(w, r, "/auth/callback", query)
}

func (h Handler) providerCallback(w http.ResponseWriter, r *http.Request) {
	method := security.Method(chi.URLParam(r, "provider"))
	if err := r.ParseForm(); err != nil {
		h.leadToProblem(w, r, "", ErrProviderFailed)
		return
	}
	// A form post is read from its body alone, a redirect from its address.
	values := r.URL.Query()
	if r.Method == http.MethodPost {
		values = r.PostForm
	}
	back := Return{
		State: values.Get("state"), Code: values.Get("code"), Error: values.Get("error"), Binding: cookieValue(r, bindingCookie),
	}
	var apple struct {
		Name struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"name"`
	}
	if raw := values.Get("user"); raw != "" && json.Unmarshal([]byte(raw), &apple) == nil {
		back.FirstName, back.LastName = apple.Name.FirstName, apple.Name.LastName
	}

	arrival, err := h.Service.FinishProvider(r.Context(), method, back)
	h.setFlowCookie(w, bindingCookie, "", 0, http.SameSiteLaxMode)
	if err != nil {
		h.leadToProblem(w, r, arrival.Next, err)
		return
	}
	switch arrival.Outcome {
	case SignedIn:
		h.Cookies.Set(w, arrival.Tokens)
		h.Cookies.ClearSupport(w)
		h.setFlowCookie(w, linkCookie, "", 0, http.SameSiteLaxMode)
		h.toScreen(w, r, arrival.Next, nil)
	case SecondStepRequired:
		h.setFlowCookie(w, challengeCookie, arrival.Pending, ChallengeLifetime, http.SameSiteLaxMode)
		h.setFlowCookie(w, linkCookie, "", 0, http.SameSiteLaxMode)
		h.toScreen(w, r, "/two-factor", nextQuery(arrival.Next))
	case RegistrationRequired:
		h.setFlowCookie(w, registrationCookie, arrival.Pending, RegistrationLifetime, http.SameSiteLaxMode)
		h.toScreen(w, r, "/complete-profile", nextQuery(arrival.Next))
	case LinkRequired:
		h.setFlowCookie(w, linkCookie, arrival.Pending, LinkLifetime, http.SameSiteLaxMode)
		h.toScreen(w, r, "/link-account", nextQuery(arrival.Next))
	case Linked:
		h.toScreen(w, r, arrival.Next, url.Values{"linked": {string(method)}})
	default:
		h.leadToProblem(w, r, arrival.Next, ErrProviderFailed)
	}
}

func (h Handler) challenge(w http.ResponseWriter, r *http.Request) error {
	token := cookieValue(r, challengeCookie)
	if err := h.Service.Challenged(r.Context(), token); err != nil {
		return err
	}
	passkey, err := h.Service.ChallengeHasPasskey(r.Context(), token)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"passkey": passkey})
	return nil
}

func (h Handler) completeChallenge(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in codeOnly) (Result, error) {
		return h.Service.CompleteChallenge(ctx, cookieValue(r, challengeCookie), in.Code)
	})
}

func (h Handler) me(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	session, err := h.session(r.Context(), who)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, session)
	return nil
}

func (h Handler) session(ctx context.Context, who principal.Principal) (SessionResponse, error) {
	account, err := h.Service.o.Accounts.Get(ctx, who.UserID)
	// A sign-in does not outlive its account, or the account's right to be used.
	if errors.Is(err, users.ErrNotFound) || (err == nil && account.Status != users.Active) {
		return SessionResponse{}, httpx.Unauthorized()
	}
	if err != nil {
		return SessionResponse{}, err
	}
	role, _, err := h.Access.PlatformRole(ctx, who.UserID)
	if err != nil {
		return SessionResponse{}, err
	}
	permissions, err := h.Access.PlatformPermissions(ctx, who.UserID)
	if err != nil {
		return SessionResponse{}, err
	}
	memberships, err := h.Memberships.ListForUser(ctx, who.UserID)
	if err != nil {
		return SessionResponse{}, err
	}
	teamRoles, err := h.Access.TeamRoles(ctx, who.UserID)
	if err != nil {
		return SessionResponse{}, err
	}

	profile, err := h.Service.o.Accounts.Profile(ctx, who.UserID)
	if err != nil {
		return SessionResponse{}, err
	}

	session := SessionResponse{
		User:            users.NewResponse(account, role),
		Timezone:        profile.Timezone,
		Language:        profile.Language,
		Permissions:     orEmpty(permissions),
		Teams:           []TeamResponse{},
		TeamPermissions: []rbac.Permission{},
	}
	if view := who.Impersonator; view != nil {
		viewer, err := h.Service.o.Accounts.Get(ctx, view.UserID)
		if err != nil {
			return SessionResponse{}, err
		}
		session.Support = &SupportResponse{ByName: viewer.DisplayName, EndsAt: view.Until}
	}
	// A team put away is not one to work in.
	for _, m := range memberships {
		if m.ArchivedAt != nil {
			continue
		}
		r := teamRoles[m.TeamID]
		team := TeamResponse{ID: m.TeamID, Name: m.Name, Slug: m.Slug, IsPersonal: m.IsPersonal, RoleID: optionalID(r.ID), RoleName: r.Name}
		if m.LogoID != nil {
			url := files.URL(*m.LogoID)
			team.LogoURL = &url
		}
		session.Teams = append(session.Teams, team)
	}
	if len(session.Teams) == 0 {
		return session, nil
	}
	chosen, err := h.chosenTeam(ctx, who)
	if err != nil {
		return SessionResponse{}, err
	}
	// The team last chosen, if the person still belongs to it; otherwise the first.
	active := session.Teams[0].ID
	for _, team := range session.Teams {
		if chosen != nil && team.ID == *chosen {
			active = team.ID
		}
	}
	held, err := h.Access.TeamPermissions(ctx, who.UserID, active)
	if errors.Is(err, rbac.ErrNotMember) {
		return session, nil // removed a moment ago
	}
	if err != nil {
		return SessionResponse{}, err
	}
	session.ActiveTeamID = &active
	session.TeamPermissions = orEmpty(held)
	return session, nil
}

// chosenTeam is the team the caller's session last switched to, if any.
func (h Handler) chosenTeam(ctx context.Context, who principal.Principal) (*uuid.UUID, error) {
	if who.ActiveTeamID != nil || who.SessionID == uuid.Nil {
		return who.ActiveTeamID, nil
	}
	session, err := h.Service.o.Sessions.Get(ctx, who.SessionID)
	if errors.Is(err, security.ErrSessionEnded) {
		return nil, nil
	}
	return session.ActiveTeamID, err
}

func (h Handler) switchTeam(w http.ResponseWriter, r *http.Request) error {
	who, signedIn := principal.From(r.Context())
	access, admitted := rbac.TeamFrom(r.Context())
	if !signedIn || !admitted {
		return httpx.Unauthorized()
	}
	memberships, err := h.Memberships.ListForUser(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	for _, m := range memberships {
		if m.TeamID == access.TeamID && m.ArchivedAt != nil {
			return httpx.Conflict("This team is archived. Restore it to work in it.")
		}
	}
	if err := h.Service.o.Sessions.SetActiveTeam(r.Context(), who.SessionID, access.TeamID); err != nil {
		return err
	}
	who.ActiveTeamID = &access.TeamID
	session, err := h.session(r.Context(), who)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, session)
	return nil
}

func (h Handler) registerInvited(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in invitedRequest) (Result, error) {
		return h.Service.RegisterInvited(ctx, in.Token, in.Details, in.Password)
	})
}

func optionalID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// orEmpty makes an empty list appear as [] rather than null.
func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
