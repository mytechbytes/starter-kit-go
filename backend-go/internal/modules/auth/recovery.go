package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/secrets"
)

const resetLinkLifetime = time.Hour

// mayReset says which accounts a password link is for: those in use, and registrations not yet confirmed.
func mayReset(a users.Account) bool {
	return a.Email != nil && (a.Status == users.Active || a.Status == users.Pending)
}

// ForgotPassword emails a link for choosing a new password. It answers the same for any address.
func (s *Service) ForgotPassword(ctx context.Context, email, human string) error {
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
	send, err := s.maySend(ctx, mailReset, email)
	if err != nil || !send {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		account, err := s.o.Accounts.FindByEmail(ctx, email)
		if notFound(err) || (err == nil && !mayReset(account)) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.sendReset(ctx, account)
	})
}

// sendReset replaces any earlier password link of an account and emails a new one. It must run in a transaction.
func (s *Service) sendReset(ctx context.Context, account users.Account) error {
	token, err := secrets.NewToken()
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := s.o.Repository.EndResetLinks(ctx, account.ID); err != nil {
		return err
	}
	if err := s.o.Repository.AddResetLink(ctx, ResetLink{ID: id, UserID: account.ID}, secrets.HashToken(token), time.Now().Add(resetLinkLifetime)); err != nil {
		return err
	}
	return s.mail(ctx, *account.Email, &account.ID, notifications.ResetPassword,
		map[string]string{"Name": account.DisplayName, "Link": s.link("/reset-password", token)}, resetLinkLifetime)
}

func (s *Service) resetLink(ctx context.Context, token string) (ResetLink, users.Account, error) {
	if err := s.limit(ctx, limitLinks, caller(ctx)); err != nil {
		return ResetLink{}, users.Account{}, err
	}
	link, err := s.o.Repository.FindResetLink(ctx, secrets.HashToken(token))
	if errors.Is(err, ErrNotFound) {
		return ResetLink{}, users.Account{}, spentLink()
	}
	if err != nil {
		return ResetLink{}, users.Account{}, err
	}
	account, err := s.o.Accounts.Get(ctx, link.UserID)
	if notFound(err) || (err == nil && !mayReset(account)) {
		return ResetLink{}, users.Account{}, spentLink()
	}
	return link, account, err
}

// CheckResetLink reports whose password a link changes.
func (s *Service) CheckResetLink(ctx context.Context, token string) (email string, err error) {
	_, account, err := s.resetLink(ctx, token)
	if err != nil {
		return "", err
	}
	return *account.Email, nil
}

// ResetPassword sets a new password from an emailed link and signs every device out.
//
// Following the link shows the address is the person's. If that had never been shown before, whoever made the account
// may be someone else: what they could sign in with, a connected provider or a mobile number, is removed.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := ValidPassword(password); err != nil {
		return httpx.InvalidField("password", "Use 8 to 128 characters.")
	}
	link, account, err := s.resetLink(ctx, token)
	if err != nil {
		return err
	}
	hash, err := s.o.Passwords.Hash(password)
	if err != nil {
		return err
	}
	email := *account.Email
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		ctx = as(ctx, account.ID)
		worked, err := s.o.Repository.UseResetLink(ctx, link.ID)
		if err != nil {
			return err
		}
		if !worked {
			return spentLink()
		}
		if account.EmailVerifiedAt == nil {
			if err := s.removeOtherWays(ctx, account.ID); err != nil {
				return err
			}
			if err := s.o.Accounts.RemovePhone(ctx, account.ID); err != nil {
				return err
			}
		}
		if err := s.o.Passwords.Store(ctx, account.ID, hash); err != nil {
			return err
		}
		if account.Status == users.Pending {
			if err := s.activate(ctx, &account); err != nil {
				return err
			}
		}
		if err := s.o.Accounts.MarkEmailVerified(ctx, account.ID, email); err != nil {
			return err
		}
		if err := s.o.Repository.EndEmailLinks(ctx, account.ID, ForRegistration); err != nil {
			return err
		}
		if err := s.o.Sessions.EndAll(ctx, account.ID, security.ReasonPasswordReset); err != nil {
			return err
		}
		if err := s.auditSecurity(ctx, "password.reset", account.ID, nil); err != nil {
			return err
		}
		account.Email = &email
		return s.tell(ctx, account, notifications.PasswordChanged, map[string]string{"Devices": "every device was"})
	})
	if err != nil {
		return err
	}
	// The owner of the address may sign in at once, whatever guesses locked it.
	key := strings.ToLower(email)
	if err := s.o.Limiter.Reset(ctx, lockEverywhere, s.subject(key)); err != nil {
		return err
	}
	return s.o.Limiter.Reset(ctx, lockFromOneAddress, s.subject(key, caller(ctx)))
}
