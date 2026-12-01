package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/requestmeta"
)

// ExternalIdentity is a person as a provider describes them.
type ExternalIdentity struct {
	Provider security.Method
	// Issuer and Subject name the person for good. Nothing else here does.
	Issuer, Subject string
	Email           string
	// EmailVerified means the provider vouches that the address is the person's.
	EmailVerified       bool
	FirstName, LastName string
}

// Provider is an identity provider reached over OpenID Connect.
type Provider interface {
	Method() security.Method
	// AuthURL is where to send the browser.
	AuthURL(ctx context.Context, state, nonce, verifier, redirect string) (string, error)
	// Exchange turns the code the browser brought back into a checked identity.
	Exchange(ctx context.Context, code, nonce, verifier, redirect string) (ExternalIdentity, error)
	// FormPost reports that the provider answers with a cross-site form submission.
	FormPost() bool
}

const (
	flowLifetime = 10 * time.Minute
	// ChallengeLifetime is how long the second step may take.
	ChallengeLifetime    = 5 * time.Minute
	RegistrationLifetime = 30 * time.Minute
	LinkLifetime         = 10 * time.Minute

	kindFlow         = "oauth"
	kindRegistration = "registration"
	kindLink         = "link"
	kindChallenge    = "challenge"
)

// flow is a visit to a provider that has not come back yet.
type flow struct {
	Provider        security.Method
	Binding         []byte // hash of the browser's cookie
	Nonce, Verifier string
	// For connecting a provider to the account already signed in.
	UserID, SessionID uuid.UUID
	// Link names a provider waiting to be connected once this sign-in proves the account.
	Link     string
	Next     string
	Remember bool
}

// Registration is someone who has proved who they are but has no account yet.
type Registration struct {
	Method   security.Method
	Phone    string
	Identity *ExternalIdentity
	Remember bool
	Next     string
}

type pendingLink struct {
	UserID   uuid.UUID
	Identity ExternalIdentity
}

func (s *Service) provider(method security.Method) (Provider, error) {
	for _, p := range s.o.Providers {
		if p.Method() == method {
			return p, nil
		}
	}
	return nil, httpx.NotFound()
}

func (s *Service) redirectURL(method security.Method) string {
	return s.o.AppOrigin + "/api/v1/auth/oauth/" + string(method) + "/callback"
}

// Departure is a browser about to be sent to a provider.
type Departure struct {
	URL string
	// Binding goes in a cookie: only the browser that left may come back.
	Binding  string
	FormPost bool
}

// StartOptions say why someone is going to a provider.
type StartOptions struct {
	Next     string
	Remember bool
	// Link is the token of a provider waiting to be connected.
	Link string
	// Connect asks to attach this provider to the signed-in account, which Password shows may be done.
	Connect  bool
	Password string
}

// StartProvider begins a visit to a provider.
func (s *Service) StartProvider(ctx context.Context, method security.Method, options StartOptions) (Departure, error) {
	provider, err := s.provider(method)
	if err != nil {
		return Departure{}, err
	}
	if err := s.allowed(ctx, method); err != nil {
		// A browser on its way is told on the screen; someone connecting a provider is answered.
		var off *httpx.Error
		if !options.Connect && errors.As(err, &off) {
			return Departure{}, ErrSwitchedOff
		}
		return Departure{}, err
	}
	// Each visit is remembered for a while, so their number is bounded too.
	if err := s.limit(ctx, limitDepartures, caller(ctx)); err != nil {
		return Departure{}, err
	}
	nonce, err := secrets.NewToken()
	if err != nil {
		return Departure{}, err
	}
	binding, err := secrets.NewToken()
	if err != nil {
		return Departure{}, err
	}
	f := flow{
		Provider: method, Binding: secrets.HashToken(binding), Nonce: nonce,
		Verifier: oauth2.GenerateVerifier(), Link: options.Link, Next: SafeNext(options.Next), Remember: options.Remember,
	}
	if options.Connect {
		// Another way to sign in is as good as a password to whoever adds it.
		account, who, err := s.proven(ctx, options.Password)
		if err != nil {
			return Departure{}, err
		}
		f.UserID, f.SessionID = account.ID, who.SessionID
	}
	// The state sent to the provider is the random token under which the visit is kept.
	state, err := s.o.Pending.Put(ctx, kindFlow, f, flowLifetime)
	if err != nil {
		return Departure{}, err
	}
	address, err := provider.AuthURL(ctx, state, nonce, f.Verifier, s.redirectURL(method))
	if err != nil {
		return Departure{}, err
	}
	return Departure{URL: address, Binding: binding, FormPost: provider.FormPost()}, nil
}

// Return is what a browser brings back from a provider.
type Return struct {
	State, Code, Error string
	Binding            string
	// FirstName and LastName are sent by Apple beside the token, the first time only.
	FirstName, LastName string
}

// ProviderError is why a visit to a provider led nowhere; the screens turn it into words.
type ProviderError string

func (e ProviderError) Error() string { return "sign-in with provider: " + string(e) }

const (
	ErrCancelled         ProviderError = "cancelled"
	ErrFlowExpired       ProviderError = "expired"
	ErrProviderFailed    ProviderError = "failed"
	ErrAccountDisabled   ProviderError = "disabled"
	ErrRegistrationShut  ProviderError = "registration_closed"
	ErrIdentityInUse     ProviderError = "identity_in_use"
	ErrProviderConnected ProviderError = "provider_already_linked"
	ErrSwitchedOff       ProviderError = "switched_off"
)

// Arrival is where a visit to a provider has led.
type Arrival struct {
	Result
	Next string
}

// FinishProvider checks what came back and signs in, connects, or leads on.
//
// An address a provider reports never connects it to an account by itself: the person proves the account is theirs by
// signing in to it. Providers differ in how far their addresses can be believed.
func (s *Service) FinishProvider(ctx context.Context, method security.Method, back Return) (Arrival, error) {
	provider, err := s.provider(method)
	if err != nil {
		return Arrival{}, err
	}
	var f flow
	// Taken, so that an answer is accepted once.
	if err := s.o.Pending.Take(ctx, kindFlow, back.State, &f); errors.Is(err, ErrNotFound) {
		return Arrival{}, ErrFlowExpired
	} else if err != nil {
		return Arrival{}, err
	}
	if f.Provider != method || subtle.ConstantTimeCompare(f.Binding, secrets.HashToken(back.Binding)) != 1 {
		return Arrival{}, ErrFlowExpired
	}
	arrival := Arrival{Next: f.Next}
	// Switched off while the browser was away.
	if err := s.allowed(ctx, method); err != nil {
		var off *httpx.Error
		if errors.As(err, &off) {
			return arrival, ErrSwitchedOff
		}
		return arrival, err
	}
	if back.Error != "" || back.Code == "" {
		if back.Error == "access_denied" || back.Error == "user_cancelled_authorize" {
			return arrival, ErrCancelled
		}
		return arrival, ErrProviderFailed
	}
	external, err := provider.Exchange(ctx, back.Code, f.Nonce, f.Verifier, s.redirectURL(method))
	if err != nil {
		s.o.Logger.WarnContext(ctx, "provider sign-in refused", "provider", string(method), "error", err.Error(), "request_id", requestmeta.From(ctx).RequestID)
		return arrival, ErrProviderFailed
	}
	external.Provider = method
	if external.FirstName == "" && external.LastName == "" {
		external.FirstName, external.LastName = back.FirstName, back.LastName
	}

	identity, err := s.o.Repository.FindIdentity(ctx, external.Issuer, external.Subject)
	known := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return arrival, err
	}

	if f.UserID != uuid.Nil {
		return s.connect(ctx, arrival, f, external, identity, known)
	}
	if known {
		account, err := s.o.Accounts.Get(ctx, identity.UserID)
		if notFound(err) {
			return arrival, ErrAccountDisabled
		}
		if err != nil {
			return arrival, err
		}
		if err := s.o.Repository.TouchIdentity(ctx, identity.ID, external); err != nil {
			return arrival, err
		}
		result, err := s.completeSignIn(ctx, account, method, f.Remember, external.Subject, f.Link)
		var refusal *httpx.Error
		if errors.As(err, &refusal) {
			return arrival, ErrAccountDisabled
		}
		arrival.Result = result
		return arrival, err
	}

	if external.Email != "" {
		account, err := s.o.Accounts.FindByEmail(ctx, external.Email)
		switch {
		// A registration never confirmed has no owner to ask.
		case err == nil && account.Status != users.Pending:
			token, err := s.o.Pending.Put(ctx, kindLink, pendingLink{UserID: account.ID, Identity: external}, LinkLifetime)
			arrival.Result = Result{Outcome: LinkRequired, Pending: token}
			return arrival, err
		case err != nil && !notFound(err):
			return arrival, err
		}
	}
	allowed, err := s.o.Settings.AllowRegistration(ctx)
	if err != nil {
		return arrival, err
	}
	if !allowed {
		return arrival, ErrRegistrationShut
	}
	arrival.Result, err = s.awaitRegistration(ctx, Registration{Method: method, Identity: &external, Remember: f.Remember, Next: f.Next})
	return arrival, err
}

// connect attaches a provider to the account that set out to do so.
func (s *Service) connect(ctx context.Context, arrival Arrival, f flow, external ExternalIdentity, identity Identity, known bool) (Arrival, error) {
	// The sign-in that started this must still hold.
	running, err := s.o.Sessions.Running(ctx, f.SessionID)
	if err != nil {
		return arrival, err
	}
	if !running {
		return arrival, ErrFlowExpired
	}
	account, err := s.o.Accounts.Get(ctx, f.UserID)
	if notFound(err) || (err == nil && account.Status != users.Active) {
		return arrival, ErrAccountDisabled
	}
	if err != nil {
		return arrival, err
	}
	if known {
		if identity.UserID != account.ID {
			return arrival, ErrIdentityInUse
		}
	} else if err := s.attach(ctx, account, external); errors.Is(err, ErrIdentityTaken) {
		return arrival, ErrProviderConnected
	} else if err != nil {
		return arrival, err
	}
	arrival.Result = Result{Outcome: Linked, UserID: account.ID}
	return arrival, nil
}

var providerNames = map[security.Method]string{security.Google: "Google", security.Microsoft: "Microsoft", security.Apple: "Apple"}

// attach connects an identity and tells the person.
func (s *Service) attach(ctx context.Context, account users.Account, external ExternalIdentity) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		ctx = as(ctx, account.ID)
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := s.o.Repository.AddIdentity(ctx, id, account.ID, external); err != nil {
			return err
		}
		if err := s.auditSecurity(ctx, "identity.connected", account.ID, map[string]any{"provider": external.Provider}); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.IdentityConnected, map[string]string{"Provider": providerNames[external.Provider]})
	})
}

// completeLink connects a waiting provider to the account that has just proved to be the one it waits for.
func (s *Service) completeLink(ctx context.Context, account users.Account, token string) error {
	var waiting pendingLink
	if err := s.o.Pending.Take(ctx, kindLink, token, &waiting); errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if waiting.UserID != account.ID {
		return nil
	}
	// Nothing is connected for a way of signing in that has been switched off meanwhile.
	var off *httpx.Error
	if err := s.allowed(ctx, waiting.Identity.Provider); errors.As(err, &off) {
		return nil
	} else if err != nil {
		return err
	}
	if err := s.attach(ctx, account, waiting.Identity); !errors.Is(err, ErrIdentityTaken) {
		return err
	}
	return nil
}

// WaitingLink describes a provider waiting to be connected.
type WaitingLink struct {
	Provider security.Method
	Email    string
}

// PendingLink says what is waiting under a token.
func (s *Service) PendingLink(ctx context.Context, token string) (WaitingLink, error) {
	var waiting pendingLink
	if err := s.o.Pending.Get(ctx, kindLink, token, &waiting); errors.Is(err, ErrNotFound) {
		return WaitingLink{}, httpx.Expired("This step has expired. Start again from the sign-in page.")
	} else if err != nil {
		return WaitingLink{}, err
	}
	return WaitingLink{Provider: waiting.Identity.Provider, Email: waiting.Identity.Email}, nil
}

func (s *Service) awaitRegistration(ctx context.Context, registration Registration) (Result, error) {
	token, err := s.o.Pending.Put(ctx, kindRegistration, registration, RegistrationLifetime)
	if err != nil {
		return Result{}, err
	}
	return Result{Outcome: RegistrationRequired, Pending: token}, nil
}

func ipOf(ctx context.Context) netip.Addr { return requestmeta.From(ctx).IP }
