package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
)

const emailLinkLifetime = 24 * time.Hour

// Details are what a person says about themselves when joining.
type Details struct {
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	Email       string `json:"email"`
	Company     string `json:"company"`
	JobTitle    string `json:"jobTitle"`
	Country     string `json:"country"`
	AcceptTerms bool   `json:"acceptTerms"`
}

// check reports what is wrong with the details. emailNeeded says an address must be given.
func (d *Details) check(required []string, emailNeeded bool) map[string]string {
	problems := map[string]string{}
	for _, f := range []*string{&d.FirstName, &d.LastName, &d.Email, &d.Company, &d.JobTitle} {
		*f = strings.TrimSpace(*f)
	}
	d.Country = strings.ToUpper(strings.TrimSpace(d.Country))
	field := func(name, value, missing string, needed bool) {
		switch {
		case value == "" && (needed || slices.Contains(required, name)):
			problems[name] = missing
		case utf8.RuneCountInString(value) > 80 && name != "email":
			problems[name] = "Use at most 80 characters."
		}
	}
	field("firstName", d.FirstName, "Enter your first name.", true)
	field("lastName", d.LastName, "Enter your last name.", false)
	field("company", d.Company, "Enter your company.", false)
	field("jobTitle", d.JobTitle, "Enter your job title.", false)
	field("country", d.Country, "Choose your country.", false)
	field("email", d.Email, "Enter your email address.", emailNeeded)
	if d.Email != "" {
		if _, err := users.NormalizeEmail(d.Email); err != nil {
			problems["email"] = "Enter a valid email address."
		}
	}
	if d.Country != "" && (len(d.Country) != 2 || d.Country[0] < 'A' || d.Country[0] > 'Z' || d.Country[1] < 'A' || d.Country[1] > 'Z') {
		problems["country"] = "Choose your country."
	}
	if !d.AcceptTerms {
		problems["acceptTerms"] = "Accept the terms and the privacy policy to continue."
	}
	return problems
}

func (d Details) account(status users.Status) users.NewAccount {
	return users.NewAccount{
		Status: status, FirstName: d.FirstName, LastName: d.LastName, Company: d.Company, Designation: d.JobTitle, Country: d.Country,
	}
}

func emailTaken() error {
	e := httpx.InvalidField("email", "This email is already in use.")
	e.Status, e.Code = 409, httpx.CodeConflict
	return e
}

// Register makes an account that signs in with an email address and password.
//
// Where addresses must be confirmed, the answer is the same whether or not the address has an account: only its owner
// learns which, by email. An account never confirmed takes the details of the newest registration, and confirming asks
// for the password, so that nobody can prepare an account for someone else's address and then share it.
func (s *Service) Register(ctx context.Context, details Details, password, human string) (Result, error) {
	if err := s.limit(ctx, limitRegister, caller(ctx)); err != nil {
		return Result{}, err
	}
	allowed, err := s.o.Settings.AllowRegistration(ctx)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{}, closed()
	}
	required, err := s.o.Settings.RequiredFields(ctx)
	if err != nil {
		return Result{}, err
	}
	problems := details.check(required, true)
	if err := ValidPassword(password); err != nil {
		problems["password"] = "Use 8 to 128 characters."
	}
	if len(problems) > 0 {
		return Result{}, httpx.Invalid(problems)
	}
	// After what the person can put right, so that a mistake does not spend the check.
	if err := s.human(ctx, HumanRegister, human); err != nil {
		return Result{}, err
	}
	verify, err := s.o.Settings.RequireEmailVerification(ctx)
	if err != nil {
		return Result{}, err
	}
	// Done before looking for the account, so that both answers take as long.
	hash, err := s.o.Passwords.Hash(password)
	if err != nil {
		return Result{}, err
	}
	email, err := users.NormalizeEmail(details.Email)
	if err != nil {
		return Result{}, err
	}

	var made users.Account
	// Whether the answer is "look in your email" rather than a sign-in.
	awaiting := verify
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		existing, err := s.o.Accounts.FindByEmail(ctx, email)
		switch {
		case err == nil && existing.Status == users.Pending:
			awaiting = true
			// Beyond a few messages an hour nothing changes: the newest link sent must keep working, and nobody's
			// inbox can be filled.
			if send, err := s.maySend(ctx, mailRegistration, email); err != nil || !send {
				return err
			}
			ctx := as(ctx, existing.ID)
			if err := s.o.Accounts.ReplaceDetails(ctx, existing.ID, details.account(users.Pending)); err != nil {
				return err
			}
			if err := s.o.Passwords.Store(ctx, existing.ID, hash); err != nil {
				return err
			}
			if err := s.consent(ctx, existing.ID); err != nil {
				return err
			}
			return s.sendEmailLink(ctx, existing, email, ForRegistration)
		case err == nil:
			if !verify {
				return emailTaken()
			}
			if send, err := s.maySend(ctx, mailRegistration, email); err != nil || !send {
				return err
			}
			return s.sendAccountExists(ctx, *existing.Email)
		case !notFound(err):
			return err
		}

		status := users.Active
		if verify {
			status = users.Pending
		}
		input := details.account(status)
		input.Email = email
		account, err := s.createAccount(ctx, input)
		if err != nil {
			return err
		}
		ctx = as(ctx, account.ID)
		if err := s.o.Passwords.Store(ctx, account.ID, hash); err != nil {
			return err
		}
		made = account
		if verify {
			if _, err := s.maySend(ctx, mailRegistration, email); err != nil {
				return err
			}
			return s.sendEmailLink(ctx, account, email, ForRegistration)
		}
		return s.sendEmailLink(ctx, account, email, ForAddress)
	})
	// Someone registered the same address a moment ago.
	if errors.Is(err, users.ErrEmailTaken) {
		if verify {
			return Result{Outcome: VerificationRequired}, nil
		}
		return Result{}, emailTaken()
	}
	if err != nil {
		return Result{}, err
	}
	if awaiting {
		return Result{Outcome: VerificationRequired}, nil
	}
	return s.completeSignIn(ctx, made, security.Password, false, email, "")
}

// Kinds of message are counted apart, so that someone flooding one cannot stop another, such as a password link.
const (
	mailRegistration = "registration"
	mailReset        = "reset"
)

// maySend counts a message to an address and reports whether one more may go.
func (s *Service) maySend(ctx context.Context, kind, email string) (bool, error) {
	allowed, _, err := s.o.Limiter.Hit(ctx, limitMailToAddress, s.subject(kind, strings.ToLower(email)))
	return allowed, err
}

func (s *Service) sendAccountExists(ctx context.Context, email string) error {
	return s.mail(ctx, email, nil, notifications.AccountExists,
		map[string]string{"SignIn": s.link("/sign-in", ""), "Reset": s.link("/forgot-password", "")}, 0)
}

// sendEmailLink replaces any earlier link of the same purpose and emails a new one. It must run in a transaction.
func (s *Service) sendEmailLink(ctx context.Context, account users.Account, email string, purpose Purpose) error {
	token, err := secrets.NewToken()
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := s.o.Repository.EndEmailLinks(ctx, account.ID, purpose); err != nil {
		return err
	}
	link := EmailLink{ID: id, UserID: account.ID, Email: email, Purpose: purpose}
	if err := s.o.Repository.AddEmailLink(ctx, link, secrets.HashToken(token), time.Now().Add(emailLinkLifetime)); err != nil {
		return err
	}
	event := notifications.ConfirmEmail
	switch purpose {
	case ForRegistration:
		event = notifications.VerifyRegistration
	case ForRecovery:
		event = notifications.AccountRecovery
	}
	return s.mail(ctx, email, &account.ID, event,
		map[string]string{"Name": account.DisplayName, "Link": s.link("/verify-email", token)}, emailLinkLifetime)
}

func spentLink() error { return httpx.Expired("This link has expired or was already used.") }

// emailLink finds a working link and its account.
func (s *Service) emailLink(ctx context.Context, token string) (EmailLink, users.Account, error) {
	if err := s.limit(ctx, limitLinks, caller(ctx)); err != nil {
		return EmailLink{}, users.Account{}, err
	}
	link, err := s.o.Repository.FindEmailLink(ctx, secrets.HashToken(token))
	if errors.Is(err, ErrNotFound) {
		return EmailLink{}, users.Account{}, spentLink()
	}
	if err != nil {
		return EmailLink{}, users.Account{}, err
	}
	account, err := s.o.Accounts.Get(ctx, link.UserID)
	usable := account.Status == users.Active
	if link.Purpose == ForRegistration {
		usable = account.Status == users.Pending
	}
	if notFound(err) || (err == nil && !usable) {
		return EmailLink{}, users.Account{}, spentLink()
	}
	return link, account, err
}

// CheckEmailLink reports whose address a link confirms, and for what.
func (s *Service) CheckEmailLink(ctx context.Context, token string) (EmailLink, error) {
	link, _, err := s.emailLink(ctx, token)
	return link, err
}

// VerifyEmail follows an emailed link. For a registration it takes the password and signs the person in; for an
// address it needs them signed in to the account already.
func (s *Service) VerifyEmail(ctx context.Context, token, password string, remember bool) (Result, error) {
	link, account, err := s.emailLink(ctx, token)
	if err != nil {
		return Result{}, err
	}
	if link.Purpose == ForRecovery {
		return s.recover(ctx, link, account, password, remember)
	}
	if link.Purpose == ForRegistration {
		if err := s.limit(ctx, limitVerifyTries, link.ID.String()); err != nil {
			return Result{}, err
		}
		matches, err := s.o.Passwords.Matches(ctx, account.ID, password)
		if err != nil {
			return Result{}, err
		}
		if !matches {
			return Result{}, httpx.InvalidField("password", "That is not the password chosen for this account.")
		}
	} else {
		who, signedIn := principal.From(ctx)
		if !signedIn {
			return Result{}, httpx.Unauthorized()
		}
		if who.UserID != account.ID {
			return Result{}, httpx.New(403, httpx.CodeForbidden, "This link is for another account. Sign in to that one and open it again.")
		}
	}

	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if link.Purpose == ForRegistration {
			ctx = as(ctx, account.ID)
		}
		worked, err := s.o.Repository.UseEmailLink(ctx, link.ID)
		if err != nil {
			return err
		}
		if !worked {
			return spentLink()
		}
		if link.Purpose == ForRegistration {
			if err := s.activate(ctx, &account); err != nil {
				return err
			}
			return s.o.Accounts.MarkEmailVerified(ctx, account.ID, link.Email)
		}
		if link.Purpose == ForChange {
			return s.applyEmailChange(ctx, account, link.Email)
		}
		if account.Email == nil {
			err = s.o.Accounts.AttachVerifiedEmail(ctx, account.ID, link.Email)
		} else {
			err = s.o.Accounts.MarkEmailVerified(ctx, account.ID, link.Email)
		}
		switch {
		case errors.Is(err, users.ErrEmailTaken):
			return httpx.Conflict("This address is now used by another account.")
		case notFound(err):
			// The account has changed its address since the link was sent.
			return spentLink()
		}
		return err
	})
	if err != nil {
		return Result{}, err
	}
	if link.Purpose != ForRegistration {
		return Result{Outcome: Verified, UserID: account.ID}, nil
	}
	return s.completeSignIn(ctx, account, security.Password, remember, link.Email, "")
}

// ResendVerification sends a new confirmation link to a registration still waiting. It answers the same for every
// address.
func (s *Service) ResendVerification(ctx context.Context, email, human string) error {
	if err := s.limit(ctx, limitMailRequests, caller(ctx)); err != nil {
		return err
	}
	email, err := users.NormalizeEmail(email)
	if err != nil {
		return httpx.InvalidField("email", "Enter a valid email address.")
	}
	if err := s.messageAsked(ctx, HumanEmail, human); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		account, err := s.o.Accounts.FindByEmail(ctx, email)
		if notFound(err) || (err == nil && account.Status != users.Pending) {
			return nil
		}
		if err != nil {
			return err
		}
		if send, err := s.maySend(ctx, mailRegistration, email); err != nil || !send {
			return err
		}
		return s.sendEmailLink(as(ctx, account.ID), account, *account.Email, ForRegistration)
	})
}

// unsentLink records a change that is waiting without sending anything.
func (s *Service) unsentLink(ctx context.Context, userID uuid.UUID, email string) error {
	token, err := secrets.NewToken()
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := s.o.Repository.EndEmailLinks(ctx, userID, ForChange); err != nil {
		return err
	}
	link := EmailLink{ID: id, UserID: userID, Email: email, Purpose: ForChange}
	return s.o.Repository.AddEmailLink(ctx, link, secrets.HashToken(token), time.Now().Add(emailLinkLifetime))
}

// auditSecurity records a security event about an account.
func (s *Service) auditSecurity(ctx context.Context, action string, userID uuid.UUID, metadata map[string]any) error {
	return s.o.Auditor.Record(ctx, audit.Entry{
		Category: audit.Security, Action: action, TargetType: "user", TargetID: &userID, Metadata: metadata,
	})
}
