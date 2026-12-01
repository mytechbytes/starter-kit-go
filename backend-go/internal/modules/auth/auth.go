// Package auth knows who is calling: registration, every way of signing in, recovery, and what people sign in with.
// Sessions, once someone has proved who they are, belong to the security module.
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/captcha"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Accounts is what signing in needs of users.
type Accounts interface {
	Create(context.Context, users.NewAccount) (users.Account, error)
	ReplaceDetails(context.Context, uuid.UUID, users.NewAccount) error
	Get(context.Context, uuid.UUID) (users.Account, error)
	Profile(context.Context, uuid.UUID) (users.Profile, error)
	FindByEmail(context.Context, string) (users.Account, error)
	FindByPhone(context.Context, string) (users.Account, error)
	Activate(context.Context, uuid.UUID) error
	MarkEmailVerified(context.Context, uuid.UUID, string) error
	AttachVerifiedEmail(context.Context, uuid.UUID, string) error
	RemovePhone(context.Context, uuid.UUID) error
	DiscardPending(context.Context, uuid.UUID) error
	ChangeEmail(context.Context, uuid.UUID, string) error
	SetPhone(context.Context, uuid.UUID, string) error
	Deactivate(context.Context, uuid.UUID) error
	Erase(context.Context, uuid.UUID) error
	AcceptInvitation(ctx context.Context, id uuid.UUID, name string) error
}

// Roles gives a new account its platform role.
type Roles interface {
	PlatformRole(context.Context, uuid.UUID) (rbac.Role, bool, error)
	AssignPlatformRole(ctx context.Context, userID, roleID uuid.UUID, by *uuid.UUID) error
	IsLastAdministrator(context.Context, uuid.UUID) (bool, error)
}

// Teams makes a new person's own team, and lets someone invited join one.
type Teams interface {
	// Claim returns what an invitation offers, holding its team until the transaction ends. Accept joins the signed-in
	// person to it.
	Claim(context.Context, string) (teams.Offer, error)
	Look(context.Context, string) (teams.Offer, error)
	Accept(context.Context, string) (teams.Team, error)
	Create(context.Context, teams.NewTeam) (teams.Team, error)
	ListForUser(context.Context, uuid.UUID) ([]teams.Membership, error)
	OwnedWithOthers(context.Context, uuid.UUID) ([]string, error)
	LeaveAll(context.Context, uuid.UUID) error
}

// Settings are the installation's choices about joining and signing in.
type Settings interface {
	AllowRegistration(context.Context) (bool, error)
	RequireEmailVerification(context.Context) (bool, error)
	CreatePersonalTeam(context.Context) (bool, error)
	RequiredFields(context.Context) ([]string, error)
	DefaultPlatformRole(context.Context) (uuid.UUID, error)
	ConsentVersions(context.Context) (terms, privacy string, err error)
	WorkspaceName(context.Context) (string, error)
	Regional(context.Context) (timezone, language string, err error)
}

// Sessions holds the sign-ins.
type Sessions interface {
	Start(ctx context.Context, userID uuid.UUID, method security.Method, remember, secondFactor bool) (security.Tokens, error)
	Get(context.Context, uuid.UUID) (security.Session, error)
	SetActiveTeam(ctx context.Context, sessionID, teamID uuid.UUID) error
	EndOthers(ctx context.Context, userID, keep uuid.UUID, reason string) error
	Erase(context.Context, uuid.UUID) error
	Refresh(ctx context.Context, token string) (security.Tokens, error)
	End(ctx context.Context, access, refresh string) error
	EndSupport(ctx context.Context, access string) (*security.Viewed, error)
	EndAll(ctx context.Context, userID uuid.UUID, reason string) error
	Running(ctx context.Context, sessionID uuid.UUID) (bool, error)
	RecordLogin(context.Context, security.Login) error
	// Unfamiliar describes the device calling if the account has signed in before and never with it.
	Unfamiliar(context.Context, uuid.UUID) (string, bool, error)
}

// Messages tells people things. Send is for what joining and recovery cannot do without; Notify for news about an
// account, on the channels its owner has left on.
type Messages interface {
	Send(context.Context, notifications.Message) error
	Notify(context.Context, notifications.Notice) error
	Erase(context.Context, uuid.UUID) error
}

// SecondFactor is the second step of signing in.
type SecondFactor interface {
	Status(context.Context, uuid.UUID) (security.FactorStatus, error)
	Setup(ctx context.Context, userID uuid.UUID, issuer, account string) (security.Enrollment, error)
	Enable(ctx context.Context, userID uuid.UUID, code string) ([]string, error)
	Verify(ctx context.Context, userID uuid.UUID, code string) error
	Disable(context.Context, uuid.UUID) error
	NewRecoveryCodes(context.Context, uuid.UUID) ([]string, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Options are everything the Service is made of.
type Options struct {
	TX         database.Transactor
	Repository Repository
	Accounts   Accounts
	Passwords  *Passwords
	Roles      Roles
	Teams      Teams
	Settings   Settings
	// Languages picks the one a request asks to be answered in.
	Languages interface {
		Choose(ctx context.Context, accepted string) string
	}
	Sessions Sessions
	Factors  SecondFactor
	Messages Messages
	Auditor  Auditor
	Limiter  *ratelimit.Limiter
	Codes    CodeStore
	Pending  PendingStore
	// Features says which ways of signing in are switched on.
	Features Features
	// Passkeys is nil where the application's address cannot have them; Captcha is nil where none is set up.
	Passkeys PasskeyCeremonies
	Captcha  captcha.Verifier
	// CaptchaSiteKey is the public key the screens show the check with.
	CaptchaSiteKey string
	// Providers are the identity providers that are configured.
	Providers []Provider
	SMS       config.SMS
	// AppOrigin is where links in messages lead.
	AppOrigin string
	MAC       secrets.MAC
	Logger    *slog.Logger
}

// Features says whether a feature is switched on.
type Features interface {
	Enabled(ctx context.Context, key string) (bool, error)
}

// Service holds the rules for joining and signing in.
type Service struct{ o Options }

// NewService returns a Service.
func NewService(o Options) *Service { return &Service{o: o} }

// Outcome is where a step of signing in or joining has led.
type Outcome string

const (
	SignedIn             Outcome = "signed_in"
	VerificationRequired Outcome = "verification_required" // an email has been sent
	RegistrationRequired Outcome = "registration_required" // a few details are still needed
	LinkRequired         Outcome = "link_required"         // an account exists: prove it is yours
	Linked               Outcome = "linked"
	Verified             Outcome = "verified"
	SecondStepRequired   Outcome = "mfa_required" // a code from the authenticator app is needed
)

// Result is an Outcome with what goes with it.
type Result struct {
	Outcome Outcome
	UserID  uuid.UUID
	// Tokens hold the new session when signed in.
	Tokens security.Tokens
	// Pending names what waits to be completed, when registration or linking is required.
	Pending string
}

// The limits on trying things. Each counts across every instance of the server.
var (
	limitRegister      = ratelimit.Rule{Name: "register_ip", Max: 20, Window: time.Hour}
	limitLogin         = ratelimit.Rule{Name: "login_ip", Max: 50, Window: 15 * time.Minute}
	limitDepartures    = ratelimit.Rule{Name: "oauth_ip", Max: 60, Window: 15 * time.Minute}
	lockFromOneAddress = ratelimit.Rule{Name: "login_pair", Max: 5, Window: 15 * time.Minute}
	// Higher, so that a stranger cannot easily lock someone out, yet guessing from many places still stops.
	lockEverywhere     = ratelimit.Rule{Name: "login_account", Max: 30, Window: 15 * time.Minute}
	limitMailRequests  = ratelimit.Rule{Name: "mail_ip", Max: 20, Window: time.Hour}
	limitMailToAddress = ratelimit.Rule{Name: "mail_address", Max: 3, Window: time.Hour}
	limitLinks         = ratelimit.Rule{Name: "link_ip", Max: 60, Window: 15 * time.Minute}
	limitVerifyTries   = ratelimit.Rule{Name: "verify_password", Max: 10, Window: time.Hour}
	limitPasskeys      = ratelimit.Rule{Name: "passkey_ip", Max: 60, Window: 15 * time.Minute}
)

// limit counts a try and refuses one too many.
func (s *Service) limit(ctx context.Context, rule ratelimit.Rule, subject string) error {
	allowed, wait, err := s.o.Limiter.Hit(ctx, rule, subject)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.TooMany(wait)
	}
	return nil
}

// caller is where a request came from, as a subject to limit.
func caller(ctx context.Context) string { return requestmeta.From(ctx).Network() }

// subject keeps addresses and numbers out of Redis key names.
func (s *Service) subject(parts ...string) string {
	return secretsHex(s.o.MAC.Sum(append([]string{"limit"}, parts...)...))
}

// sessionOf is the session the caller is using, or none.
func sessionOf(ctx context.Context) uuid.UUID {
	who, _ := principal.From(ctx)
	return who.SessionID
}

// as marks ctx as acting for a person who has just proved who they are, so that the audit trail names them.
func as(ctx context.Context, userID uuid.UUID) context.Context {
	return principal.With(ctx, principal.Principal{UserID: userID})
}

func closed() error {
	return httpx.New(http.StatusForbidden, httpx.CodeRegistrationClosed, "Registration is closed. Ask an administrator for an account.")
}

func disabled() error {
	return httpx.New(http.StatusForbidden, httpx.CodeAccountDisabled, "This account is disabled. Ask an administrator.")
}

// signIn is one sign-in on its way to a session.
type signIn struct {
	UserID     uuid.UUID
	Method     security.Method
	Remember   bool
	Identifier string
	// Link names a provider waiting to be connected, if the person chose to connect it by signing in.
	Link string
}

// usable refuses an account that may not be signed in to, noting the attempt where that says something.
func (s *Service) usable(ctx context.Context, account users.Account, identifier string, method security.Method) error {
	switch account.Status {
	case users.Active:
		return nil
	case users.Suspended, users.Deactivated:
		if err := s.failed(ctx, &account.ID, identifier, method, "account_disabled"); err != nil {
			return err
		}
		return disabled()
	}
	return httpx.Unauthorized()
}

// completeSignIn takes someone who has proved who they are by one means to a session, or to the second step: the one
// way in, whatever the method. link names a provider waiting to be connected.
func (s *Service) completeSignIn(ctx context.Context, account users.Account, method security.Method, remember bool, identifier, link string) (Result, error) {
	if err := s.usable(ctx, account, identifier, method); err != nil {
		return Result{}, err
	}
	factor, err := s.o.Factors.Status(ctx, account.ID)
	if err != nil {
		return Result{}, err
	}
	attempt := signIn{UserID: account.ID, Method: method, Remember: remember, Identifier: identifier, Link: link}
	if factor.Enabled {
		token, err := s.o.Pending.Put(ctx, kindChallenge, attempt, ChallengeLifetime)
		if err != nil {
			return Result{}, err
		}
		return Result{Outcome: SecondStepRequired, UserID: account.ID, Pending: token}, nil
	}
	return s.openSession(ctx, account, attempt, false)
}

func (s *Service) openSession(ctx context.Context, account users.Account, attempt signIn, secondFactor bool) (Result, error) {
	ctx = as(ctx, account.ID)
	var tokens security.Tokens
	err := s.o.TX.InTx(ctx, func(ctx context.Context) error {
		var err error
		if tokens, err = s.o.Sessions.Start(ctx, account.ID, attempt.Method, attempt.Remember, secondFactor); err != nil {
			return err
		}
		// Whoever can sign in needs no recovery; one that was started is not left waiting to be used.
		if err := s.o.Repository.EndEmailLinks(ctx, account.ID, ForRecovery); err != nil {
			return err
		}
		// Asked before this sign-in joins the history.
		if err := s.warnOfNewDevice(ctx, account); err != nil {
			return err
		}
		login := security.Login{UserID: &account.ID, Identifier: attempt.Identifier, Method: attempt.Method, Success: true}
		if err := s.o.Sessions.RecordLogin(ctx, login); err != nil {
			return err
		}
		return s.o.Auditor.Record(ctx, audit.Entry{
			Category: audit.Security, Action: "session.started", TargetType: "session", TargetID: &tokens.SessionID,
			Metadata: map[string]any{"method": attempt.Method, "secondStep": secondFactor},
		})
	})
	if err != nil {
		return Result{}, err
	}
	if attempt.Link != "" {
		// The person is signed in whatever happens to the connection.
		if err := s.completeLink(ctx, account, attempt.Link); err != nil {
			s.o.Logger.ErrorContext(ctx, "provider not connected", "error", err.Error())
		}
	}
	return Result{Outcome: SignedIn, UserID: account.ID, Tokens: tokens}, nil
}

// warnOfNewDevice tells the owner of an account when it is signed in to from a device it has not used before.
func (s *Service) warnOfNewDevice(ctx context.Context, account users.Account) error {
	device, unfamiliar, err := s.o.Sessions.Unfamiliar(ctx, account.ID)
	if err != nil || !unfamiliar {
		return err
	}
	address := "unknown"
	if ip := requestmeta.From(ctx).IP; ip.IsValid() {
		address = ip.String()
	}
	return s.tell(ctx, account, notifications.NewSignIn, map[string]string{
		"Device": device, "Address": address, "Time": notifications.At(time.Now()),
	})
}

func (s *Service) failed(ctx context.Context, userID *uuid.UUID, identifier string, method security.Method, reason string) error {
	return s.o.Sessions.RecordLogin(ctx, security.Login{UserID: userID, Identifier: identifier, Method: method, Reason: reason})
}

// createAccount makes an account with its role and consents, and its own team if it can be used at once.
// It must run in a transaction.
func (s *Service) createAccount(ctx context.Context, input users.NewAccount) (users.Account, error) {
	// A new person starts with the installation's time zone and language, and changes them in their profile.
	var err error
	if input.Timezone, input.Language, err = s.o.Settings.Regional(ctx); err != nil {
		return users.Account{}, err
	}
	// Someone joining keeps reading in the language they joined in.
	if accepts := requestmeta.From(ctx).Accepts; accepts != "" {
		input.Language = s.o.Languages.Choose(ctx, accepts)
	}
	account, err := s.o.Accounts.Create(ctx, input)
	if err != nil {
		return users.Account{}, err
	}
	ctx = as(ctx, account.ID)
	role, err := s.o.Settings.DefaultPlatformRole(ctx)
	if err != nil {
		return users.Account{}, err
	}
	if err := s.o.Roles.AssignPlatformRole(ctx, account.ID, role, nil); err != nil {
		return users.Account{}, err
	}
	if err := s.consent(ctx, account.ID); err != nil {
		return users.Account{}, err
	}
	if account.Status == users.Active {
		return account, s.welcome(ctx, account)
	}
	return account, nil
}

func (s *Service) consent(ctx context.Context, userID uuid.UUID) error {
	terms, privacy, err := s.o.Settings.ConsentVersions(ctx)
	if err != nil {
		return err
	}
	if err := s.o.Repository.AddConsent(ctx, userID, "terms", terms, requestmeta.From(ctx).IP); err != nil {
		return err
	}
	return s.o.Repository.AddConsent(ctx, userID, "privacy", privacy, requestmeta.From(ctx).IP)
}

// activate lets a pending account be used.
func (s *Service) activate(ctx context.Context, account *users.Account) error {
	if err := s.o.Accounts.Activate(ctx, account.ID); err != nil {
		return err
	}
	account.Status = users.Active
	return s.welcome(ctx, *account)
}

// welcome greets a new person and makes what they start with.
func (s *Service) welcome(ctx context.Context, account users.Account) error {
	if err := s.o.Messages.Notify(ctx, notifications.Notice{Event: notifications.Welcome, UserID: account.ID, Path: "/profile"}); err != nil {
		return err
	}
	return s.ensurePersonalTeam(ctx, account)
}

// ensurePersonalTeam gives a person the team of their own the installation wants them to have, unless they have one.
func (s *Service) ensurePersonalTeam(ctx context.Context, account users.Account) error {
	wanted, err := s.o.Settings.CreatePersonalTeam(ctx)
	if err != nil || !wanted {
		return err
	}
	memberships, err := s.o.Teams.ListForUser(ctx, account.ID)
	if err != nil {
		return err
	}
	for _, m := range memberships {
		if m.IsPersonal {
			return nil
		}
	}
	name := []rune(account.DisplayName)
	_, err = s.o.Teams.Create(ctx, teams.NewTeam{Name: string(name[:min(len(name), 73)]) + "'s team", OwnerID: account.ID, IsPersonal: true})
	return err
}

// link is an address of the application with a token after the "#", which browsers never send to a server.
func (s *Service) link(path, token string) string {
	if token == "" {
		return s.o.AppOrigin + path
	}
	return s.o.AppOrigin + path + "#token=" + token
}

// mail queues an email to someone.
func (s *Service) mail(ctx context.Context, to string, userID *uuid.UUID, event notifications.Event, data map[string]string, lifetime time.Duration) error {
	m := notifications.Message{Channel: notifications.Email, To: to, UserID: userID, Event: event, Data: data}
	if lifetime > 0 {
		m.ExpiresAt = time.Now().Add(lifetime)
	}
	return s.o.Messages.Send(ctx, m)
}

// SafeNext returns where to go after signing in: only an address within the application.
func SafeNext(next string) string {
	if len(next) > 512 || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n\t\x00") {
		return "/"
	}
	return next
}

func notFound(err error) bool { return errors.Is(err, users.ErrNotFound) }
