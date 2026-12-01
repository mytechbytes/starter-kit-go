package auth

// What a signed-in person does to their own account: the credentials, the addresses they sign in with, and leaving.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/principal"
)

// RecentSignIn is how long after signing in a person without a password may make sensitive changes.
const RecentSignIn = 10 * time.Minute

var (
	limitReauth       = ratelimit.Rule{Name: "reauth", Max: 10, Window: 15 * time.Minute}
	limitEmailChanges = ratelimit.Rule{Name: "email_change", Max: 5, Window: time.Hour}
	// However many numbers are named: each code costs money and reaches a stranger if the number is not one's own.
	limitPhoneChanges = ratelimit.Rule{Name: "phone_change", Max: 10, Window: 24 * time.Hour}
)

// own returns the account and session of the caller, who must be signed in to an account in use.
func (s *Service) own(ctx context.Context) (users.Account, principal.Principal, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return users.Account{}, who, httpx.Unauthorized()
	}
	account, err := s.o.Accounts.Get(ctx, who.UserID)
	if notFound(err) || (err == nil && account.Status != users.Active) {
		return users.Account{}, who, httpx.Unauthorized()
	}
	return account, who, err
}

func (s *Service) recentlySignedIn(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	session, err := s.o.Sessions.Get(ctx, sessionID)
	if errors.Is(err, security.ErrSessionEnded) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return session.RevokedAt == nil && time.Since(session.CreatedAt) <= RecentSignIn, nil
}

// reauthenticate asks, before a sensitive change, that the person at the keyboard is still the account's: by the
// password, or for an account without one by having signed in a few minutes ago. A session someone else got hold of is
// then not enough to take the account.
func (s *Service) reauthenticate(ctx context.Context, account users.Account, who principal.Principal, password string) error {
	has, err := s.o.Passwords.Has(ctx, account.ID)
	if err != nil {
		return err
	}
	if !has {
		recent, err := s.recentlySignedIn(ctx, who.SessionID)
		if err != nil {
			return err
		}
		if !recent {
			return httpx.New(http.StatusForbidden, httpx.CodeReauthentication, "To confirm it is you, sign in again, then try this once more.")
		}
		return nil
	}
	if password == "" {
		return httpx.InvalidField("currentPassword", "Enter your current password.")
	}
	if err := s.limit(ctx, limitReauth, account.ID.String()); err != nil {
		return err
	}
	matches, err := s.o.Passwords.Matches(ctx, account.ID, password)
	if err != nil {
		return err
	}
	if !matches {
		return httpx.InvalidField("currentPassword", "This is not your current password.")
	}
	return s.o.Limiter.Reset(ctx, limitReauth, account.ID.String())
}

// proven is own followed by reauthenticate.
func (s *Service) proven(ctx context.Context, password string) (users.Account, principal.Principal, error) {
	account, who, err := s.own(ctx)
	if err != nil {
		return account, who, err
	}
	return account, who, s.reauthenticate(ctx, account, who, password)
}

// Confirm asks, for another module, what reauthenticate asks: that the person signed in is still at the keyboard.
func (s *Service) Confirm(ctx context.Context, password string) error {
	_, _, err := s.proven(ctx, password)
	return err
}

// tell tells the account's owner about a change to it: in the application, and by email at the address the account
// had when it was read, if any.
func (s *Service) tell(ctx context.Context, account users.Account, event notifications.Event, data map[string]string) error {
	notice := notifications.Notice{Event: event, UserID: account.ID, Data: data, Path: "/settings/security", NoEmail: account.Email == nil}
	if account.Email != nil {
		notice.Email = *account.Email
	}
	return s.o.Messages.Notify(ctx, notice)
}

// ChangePassword sets a new password, or a first one, and signs the other devices out.
func (s *Service) ChangePassword(ctx context.Context, currentPassword, newPassword string) error {
	if err := ValidPassword(newPassword); err != nil {
		return httpx.InvalidField("newPassword", "Use 8 to 128 characters.")
	}
	account, who, err := s.own(ctx)
	if err != nil {
		return err
	}
	has, err := s.o.Passwords.Has(ctx, account.ID)
	if err != nil {
		return err
	}
	// A password signs in together with an address, which must be known to be the person's.
	if !has && (account.Email == nil || account.EmailVerifiedAt == nil) {
		return httpx.Conflict("Add and confirm an email address first, then set a password.")
	}
	if err := s.reauthenticate(ctx, account, who, currentPassword); err != nil {
		return err
	}
	hash, err := s.o.Passwords.Hash(newPassword)
	if err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.o.Passwords.Store(ctx, account.ID, hash); err != nil {
			return err
		}
		if err := s.o.Repository.EndResetLinks(ctx, account.ID); err != nil {
			return err
		}
		if err := s.o.Sessions.EndOthers(ctx, account.ID, who.SessionID, security.ReasonCredentials); err != nil {
			return err
		}
		if err := s.auditSecurity(ctx, "password.changed", account.ID, nil); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.PasswordChanged, map[string]string{"Devices": "your other devices were"})
	})
}

// RequestEmailChange sends a link to a new address. The account keeps the old one until the link is followed. If the
// new address belongs to another account its owner is told instead, and the answer is the same.
func (s *Service) RequestEmailChange(ctx context.Context, newEmail, currentPassword string) error {
	email, err := users.NormalizeEmail(newEmail)
	if err != nil {
		return httpx.InvalidField("email", "Enter a valid email address.")
	}
	account, who, err := s.own(ctx)
	if err != nil {
		return err
	}
	if account.Email != nil && strings.EqualFold(*account.Email, email) && account.EmailVerifiedAt != nil {
		return httpx.InvalidField("email", "This is your address already.")
	}
	if err := s.reauthenticate(ctx, account, who, currentPassword); err != nil {
		return err
	}
	return s.sendChange(ctx, account, email)
}

func (s *Service) sendChange(ctx context.Context, account users.Account, email string) error {
	if err := s.limit(ctx, limitEmailChanges, account.ID.String()); err != nil {
		return err
	}
	if err := s.limit(ctx, limitMailToAddress, s.subject("change", strings.ToLower(email))); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		existing, err := s.o.Accounts.FindByEmail(ctx, email)
		if err != nil && !notFound(err) {
			return err
		}
		if err == nil && existing.ID != account.ID && existing.Status != users.Pending {
			// A link nobody receives, so that this account shows the same waiting change.
			if err := s.unsentLink(ctx, account.ID, email); err != nil {
				return err
			}
			if err := s.sendAccountExists(ctx, *existing.Email); err != nil {
				return err
			}
		} else if err := s.sendEmailLink(ctx, account, email, ForChange); err != nil {
			return err
		}
		return s.auditSecurity(ctx, "email.change_requested", account.ID, nil)
	})
}

// applyEmailChange moves an account to the address whose link was followed. It runs in a transaction.
func (s *Service) applyEmailChange(ctx context.Context, account users.Account, email string) error {
	// A registration never confirmed gives the address up: the person following the link has shown it is theirs.
	existing, err := s.o.Accounts.FindByEmail(ctx, email)
	switch {
	case err == nil && existing.ID != account.ID && existing.Status == users.Pending:
		if err := s.o.Accounts.DiscardPending(ctx, existing.ID); err != nil {
			return err
		}
	case err != nil && !notFound(err):
		return err
	}
	if err := s.o.Accounts.ChangeEmail(ctx, account.ID, email); err != nil {
		return err
	}
	// Links sent to the old address stop working.
	if err := s.o.Repository.EndResetLinks(ctx, account.ID); err != nil {
		return err
	}
	for _, purpose := range []Purpose{ForAddress, ForRecovery} {
		if err := s.o.Repository.EndEmailLinks(ctx, account.ID, purpose); err != nil {
			return err
		}
	}
	if err := s.o.Sessions.EndOthers(ctx, account.ID, sessionOf(ctx), security.ReasonCredentials); err != nil {
		return err
	}
	return s.tell(ctx, account, notifications.EmailChanged, map[string]string{"New": email})
}

// CancelEmailChange stops a change that is waiting.
func (s *Service) CancelEmailChange(ctx context.Context) error {
	account, _, err := s.own(ctx)
	if err != nil {
		return err
	}
	return s.o.Repository.EndEmailLinks(ctx, account.ID, ForChange)
}

// ResendEmailLink sends the link that is waiting once more: that of a change, or the confirmation of the address in
// use.
func (s *Service) ResendEmailLink(ctx context.Context) error {
	account, _, err := s.own(ctx)
	if err != nil {
		return err
	}
	waiting, err := s.o.Repository.OpenEmailLink(ctx, account.ID, ForChange)
	if err == nil {
		return s.sendChange(ctx, account, waiting.Email)
	}
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	if account.Email == nil || account.EmailVerifiedAt != nil {
		return httpx.Conflict("There is no address waiting to be confirmed.")
	}
	if err := s.limit(ctx, limitMailToAddress, s.subject(mailRegistration, strings.ToLower(*account.Email))); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		return s.sendEmailLink(ctx, account, *account.Email, ForAddress)
	})
}

// RequestPhoneChange sends a code to a new mobile number.
func (s *Service) RequestPhoneChange(ctx context.Context, number, country, currentPassword string) (string, error) {
	phone, err := s.phone(number, country)
	if err != nil {
		return "", err
	}
	account, who, err := s.own(ctx)
	if err != nil {
		return "", err
	}
	if account.Phone != nil && *account.Phone == phone {
		return "", httpx.InvalidField("phone", "This is your number already.")
	}
	if err := s.reauthenticate(ctx, account, who, currentPassword); err != nil {
		return "", err
	}
	if err := s.limit(ctx, limitPhoneChanges, account.ID.String()); err != nil {
		return "", err
	}
	if err := s.sendLimits(ctx, phone); err != nil {
		return "", err
	}
	return phone, s.sendCode(ctx, s.changeKey(account.ID, phone), phone, purposeChange,
		func(context.Context) (*uuid.UUID, error) { return &account.ID, nil })
}

// changeKey ties a code to one account changing to one number.
func (s *Service) changeKey(userID uuid.UUID, phone string) string {
	return s.subject("change_phone", userID.String(), phone)
}

// ConfirmPhoneChange gives the account the number whose code is right.
func (s *Service) ConfirmPhoneChange(ctx context.Context, number, code string) error {
	phone, err := s.phone(number, "")
	if err != nil {
		return err
	}
	account, _, err := s.own(ctx)
	if err != nil {
		return err
	}
	if err := s.limit(ctx, triesFromAddress, caller(ctx)); err != nil {
		return err
	}
	if _, err := s.tryCode(ctx, s.changeKey(account.ID, phone), phone, purposeChange, code); err != nil {
		return err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.o.Accounts.SetPhone(ctx, account.ID, phone); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.PhoneChanged, map[string]string{"Number": phone})
	})
	// Said only to someone who received the code, so to whoever holds the number.
	if errors.Is(err, users.ErrPhoneTaken) {
		return httpx.Conflict("This number is used by another account.")
	}
	return err
}

// ways counts the ways an account can be signed in to as things stand, leaving out one.
func (s *Service) ways(ctx context.Context, account users.Account, without string) (int, error) {
	n := 0
	has, err := s.o.Passwords.Has(ctx, account.ID)
	if err != nil {
		return 0, err
	}
	if has && account.Email != nil && without != "password" {
		n++
	}
	codes, err := s.codes(ctx)
	if err != nil {
		return 0, err
	}
	if account.Phone != nil && codes && without != "phone" {
		n++
	}
	connections, err := s.o.Repository.Identities(ctx, account.ID)
	if err != nil {
		return 0, err
	}
	providers, err := s.Providers(ctx)
	if err != nil {
		return 0, err
	}
	for _, c := range connections {
		if string(c.Provider) != without && slices.Contains(providers, c.Provider) {
			n++
		}
	}
	on, err := s.PasskeysOn(ctx)
	if err != nil {
		return 0, err
	}
	if on {
		held, err := s.o.Repository.Passkeys(ctx, account.ID)
		if err != nil {
			return 0, err
		}
		for _, p := range held {
			if withoutPasskey(p.ID) != without {
				n++
			}
		}
	}
	return n, nil
}

func (s *Service) keepsAWayIn(ctx context.Context, account users.Account, without string) error {
	n, err := s.ways(ctx, account, without)
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.Conflict("This is your only way to sign in. Add another first.")
	}
	return nil
}

// RemovePhone takes the mobile number off the account.
func (s *Service) RemovePhone(ctx context.Context, currentPassword string) error {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil || account.Phone == nil {
		return err
	}
	if err := s.keepsAWayIn(ctx, account, "phone"); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.o.Accounts.RemovePhone(ctx, account.ID); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.PhoneRemoved, nil)
	})
}

// Disconnect removes a provider from the account.
func (s *Service) Disconnect(ctx context.Context, provider security.Method, currentPassword string) error {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return err
	}
	connections, err := s.o.Repository.Identities(ctx, account.ID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(connections, func(c Connection) bool { return c.Provider == provider }) {
		return httpx.NotFound()
	}
	if err := s.keepsAWayIn(ctx, account, string(provider)); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		removed, err := s.o.Repository.RemoveIdentity(ctx, account.ID, provider)
		if err != nil || !removed {
			return err
		}
		if err := s.auditSecurity(ctx, "identity.disconnected", account.ID, map[string]any{"provider": provider}); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.IdentityRemoved, map[string]string{"Provider": providerNames[provider]})
	})
}

// Overview is what the security screen shows about an account.
type Overview struct {
	HasPassword   bool    `json:"hasPassword"`
	Email         *string `json:"email"`
	EmailVerified bool    `json:"emailVerified"`
	// PendingEmail is a new address waiting for its link to be followed.
	PendingEmail *string `json:"pendingEmail"`
	Phone        *string `json:"phone"`
	// RecentSignIn lets an account without a password make sensitive changes now.
	RecentSignIn bool              `json:"recentSignIn"`
	TwoStep      TwoStep           `json:"twoStep"`
	Connections  []Connection      `json:"connections"`
	Providers    []security.Method `json:"providers"`
}

// TwoStep says whether two-step verification is on.
type TwoStep struct {
	Enabled           bool       `json:"enabled"`
	EnabledAt         *time.Time `json:"enabledAt"`
	RecoveryCodesLeft int        `json:"recoveryCodesLeft"`
}

// Overview describes the caller's security settings.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	account, who, err := s.own(ctx)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Email: account.Email, EmailVerified: account.Email != nil && account.EmailVerifiedAt != nil, Phone: account.Phone}
	if o.Providers, err = s.Providers(ctx); err != nil {
		return Overview{}, err
	}
	if o.HasPassword, err = s.o.Passwords.Has(ctx, account.ID); err != nil {
		return Overview{}, err
	}
	if o.RecentSignIn, err = s.recentlySignedIn(ctx, who.SessionID); err != nil {
		return Overview{}, err
	}
	pending, err := s.o.Repository.OpenEmailLink(ctx, account.ID, ForChange)
	if err == nil {
		o.PendingEmail = &pending.Email
	} else if !errors.Is(err, ErrNotFound) {
		return Overview{}, err
	}
	factor, err := s.o.Factors.Status(ctx, account.ID)
	if err != nil {
		return Overview{}, err
	}
	if factor.Enabled {
		o.TwoStep = TwoStep{Enabled: true, EnabledAt: &factor.EnabledAt, RecoveryCodesLeft: factor.RecoveryCodesLeft}
	}
	if o.Connections, err = s.o.Repository.Identities(ctx, account.ID); err != nil {
		return Overview{}, err
	}
	o.Connections = orEmpty(o.Connections)
	return o, nil
}

// factorProblem puts a second-step error into words for the caller.
func factorProblem(err error) error {
	switch {
	case errors.Is(err, security.ErrWrongCode):
		return wrongCode("That code is wrong. Use the newest code from your app.")
	case errors.Is(err, security.ErrFactorOn):
		return httpx.Conflict("Two-step verification is on already.")
	case errors.Is(err, security.ErrFactorOff):
		return httpx.Conflict("Two-step verification is not on.")
	case errors.Is(err, security.ErrNoSetup):
		return httpx.Expired("The setup has expired. Start again.")
	}
	return err
}

// SetUpTwoStep makes the secret an authenticator app is set up with.
func (s *Service) SetUpTwoStep(ctx context.Context, currentPassword string) (security.Enrollment, error) {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return security.Enrollment{}, err
	}
	issuer, err := s.o.Settings.WorkspaceName(ctx)
	if err != nil {
		return security.Enrollment{}, err
	}
	// The name the app lists the account under.
	name := account.DisplayName
	if account.Email != nil {
		name = *account.Email
	} else if account.Phone != nil {
		name = *account.Phone
	}
	enrollment, err := s.o.Factors.Setup(ctx, account.ID, issuer, name)
	return enrollment, factorProblem(err)
}

// TurnOnTwoStep switches the second step on once a code proves the app, signs the other devices out, and returns the
// recovery codes. Starting the setup is what asked for the password.
func (s *Service) TurnOnTwoStep(ctx context.Context, code string) ([]string, error) {
	account, who, err := s.own(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.limit(ctx, limitFactorTries, account.ID.String()); err != nil {
		return nil, err
	}
	var codes []string
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if codes, err = s.o.Factors.Enable(ctx, account.ID, code); err != nil {
			return err
		}
		if err := s.o.Sessions.EndOthers(ctx, account.ID, who.SessionID, security.ReasonCredentials); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.TwoStepOn, nil)
	})
	if err != nil {
		return nil, factorProblem(err)
	}
	return codes, s.o.Limiter.Reset(ctx, limitFactorTries, account.ID.String())
}

// secondProof asks for the password and a code: what turning the second step off, or replacing its recovery codes,
// takes.
func (s *Service) secondProof(ctx context.Context, currentPassword, code string) (users.Account, error) {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return account, err
	}
	if err := s.limit(ctx, limitFactorTries, account.ID.String()); err != nil {
		return account, err
	}
	if err := s.o.Factors.Verify(ctx, account.ID, code); err != nil {
		return account, factorProblem(err)
	}
	return account, s.o.Limiter.Reset(ctx, limitFactorTries, account.ID.String())
}

// TurnOffTwoStep switches the second step off.
func (s *Service) TurnOffTwoStep(ctx context.Context, currentPassword, code string) error {
	account, err := s.secondProof(ctx, currentPassword, code)
	if err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.o.Factors.Disable(ctx, account.ID); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.TwoStepOff, nil)
	})
}

// NewRecoveryCodes replaces the recovery codes.
func (s *Service) NewRecoveryCodes(ctx context.Context, currentPassword, code string) ([]string, error) {
	account, err := s.secondProof(ctx, currentPassword, code)
	if err != nil {
		return nil, err
	}
	codes, err := s.o.Factors.NewRecoveryCodes(ctx, account.ID)
	return codes, factorProblem(err)
}

// mayLeave refuses to remove someone others depend on. It runs in the transaction that removes them.
func (s *Service) mayLeave(ctx context.Context, userID uuid.UUID) error {
	last, err := s.o.Roles.IsLastAdministrator(ctx, userID)
	if err != nil {
		return err
	}
	if last {
		return httpx.Conflict("You are the only administrator. Make someone else one first.")
	}
	owned, err := s.o.Teams.OwnedWithOthers(ctx, userID)
	if err != nil {
		return err
	}
	if len(owned) > 0 {
		return httpx.Conflict("You own " + strings.Join(owned, ", ") + ", which others belong to. Hand it to someone else first.")
	}
	return nil
}

// Deactivate closes the caller's account without deleting anything. An administrator can open it again.
func (s *Service) Deactivate(ctx context.Context, currentPassword string) error {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.mayLeave(ctx, account.ID); err != nil {
			return err
		}
		if err := s.o.Accounts.Deactivate(ctx, account.ID); err != nil {
			return err
		}
		for _, purpose := range []Purpose{ForAddress, ForChange} {
			if err := s.o.Repository.EndEmailLinks(ctx, account.ID, purpose); err != nil {
				return err
			}
		}
		if err := s.o.Repository.EndResetLinks(ctx, account.ID); err != nil {
			return err
		}
		return s.o.Sessions.EndAll(ctx, account.ID, security.ReasonAccount)
	})
}

// Delete deletes the caller's account: what says who they were is removed, and their address and number become free.
// What others rely on, such as the audit trail, keeps only the account's id.
func (s *Service) Delete(ctx context.Context, currentPassword string) error {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return err
	}
	phone := ""
	if account.Phone != nil {
		phone = *account.Phone
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.mayLeave(ctx, account.ID); err != nil {
			return err
		}
		if err := s.o.Teams.LeaveAll(ctx, account.ID); err != nil {
			return err
		}
		if err := s.forget(ctx, account.ID, phone); err != nil {
			return err
		}
		if err := s.o.Accounts.Erase(ctx, account.ID); err != nil {
			return err
		}
		return nil
	})
}

// forget removes everything kept about how an account was signed in to and what was sent to it.
func (s *Service) forget(ctx context.Context, userID uuid.UUID, phone string) error {
	for _, step := range []func(context.Context) error{
		func(ctx context.Context) error { return s.removeOtherWays(ctx, userID) },
		func(ctx context.Context) error { return s.o.Repository.RemovePassword(ctx, userID) },
		func(ctx context.Context) error { return s.o.Factors.Disable(ctx, userID) },
		func(ctx context.Context) error { return s.o.Sessions.Erase(ctx, userID) },
		func(ctx context.Context) error { return s.o.Repository.Erase(ctx, userID, phone) },
		func(ctx context.Context) error { return s.o.Messages.Erase(ctx, userID) },
	} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Connections lists the providers connected to an account, for a copy of the person's data.
func (s *Service) Connections(ctx context.Context, userID uuid.UUID) ([]Connection, error) {
	list, err := s.o.Repository.Identities(ctx, userID)
	return orEmpty(list), err
}

// Consents lists what an account accepted.
func (s *Service) Consents(ctx context.Context, userID uuid.UUID) ([]Consent, error) {
	list, err := s.o.Repository.Consents(ctx, userID)
	return orEmpty(list), err
}
