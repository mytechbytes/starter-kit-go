package auth

// Getting someone back into an account an administrator is helping with.

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
)

// ConfirmIdentity asks, before a sensitive change, that the person at the keyboard is still the caller.
func (s *Service) ConfirmIdentity(ctx context.Context, currentPassword string) error {
	account, who, err := s.own(ctx)
	if err != nil {
		return err
	}
	return s.reauthenticate(ctx, account, who, currentPassword)
}

// StartRecovery emails a link to a new address for an account whose person cannot sign in, and tells the address in
// use. The account is unchanged until the link is followed. It must run in a transaction.
func (s *Service) StartRecovery(ctx context.Context, account users.Account, email string) error {
	if err := s.limit(ctx, limitMailToAddress, s.subject("recovery", strings.ToLower(email))); err != nil {
		return err
	}
	if err := s.sendEmailLink(ctx, account, email, ForRecovery); err != nil {
		return err
	}
	return s.tell(ctx, account, notifications.RecoveryStarted, map[string]string{"New": email})
}

// Reopen readies an account that was deleted and has been brought back: one waiting to be taken up is sent a new
// invitation, as its password is gone; any other gets the team of its own again. It must run in a transaction.
func (s *Service) Reopen(ctx context.Context, account users.Account, by uuid.UUID) error {
	if account.Status == users.Invited {
		return s.Invite(ctx, account, by)
	}
	return s.ensurePersonalTeam(ctx, account)
}

// Forget removes what is kept about how a deleted account was signed in to, before the account itself is erased. It
// must run in a transaction.
func (s *Service) Forget(ctx context.Context, account users.Account) error {
	phone := ""
	if account.Phone != nil {
		phone = *account.Phone
	}
	return s.forget(ctx, account.ID, phone)
}

// recover follows a recovery link: the account takes the address and the password chosen, and every other way of
// signing in to it that might be what was lost, or what someone else holds, is taken away.
func (s *Service) recover(ctx context.Context, link EmailLink, account users.Account, password string, remember bool) (Result, error) {
	if err := ValidPassword(password); err != nil {
		return Result{}, httpx.InvalidField("password", "Use 8 to 128 characters.")
	}
	hash, err := s.o.Passwords.Hash(password)
	if err != nil {
		return Result{}, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		ctx = as(ctx, account.ID)
		worked, err := s.o.Repository.UseEmailLink(ctx, link.ID)
		if err != nil {
			return err
		}
		if !worked {
			return spentLink()
		}
		if err := s.applyEmailChange(ctx, account, link.Email); errors.Is(err, users.ErrEmailTaken) {
			return httpx.Conflict("This address is now used by another account.")
		} else if err != nil {
			return err
		}
		if err := s.o.Passwords.Store(ctx, account.ID, hash); err != nil {
			return err
		}
		if err := s.removeOtherWays(ctx, account.ID); err != nil {
			return err
		}
		for _, purpose := range []Purpose{ForRegistration, ForAddress, ForChange} {
			if err := s.o.Repository.EndEmailLinks(ctx, account.ID, purpose); err != nil {
				return err
			}
		}
		if err := s.o.Factors.Disable(ctx, account.ID); err != nil && !errors.Is(err, security.ErrFactorOff) {
			return err
		}
		if err := s.o.Sessions.EndAll(ctx, account.ID, security.ReasonCredentials); err != nil {
			return err
		}
		return s.auditSecurity(ctx, "account.recovered", account.ID, nil)
	})
	if err != nil {
		return Result{}, err
	}
	account.Email = &link.Email
	return s.completeSignIn(ctx, account, security.Password, remember, link.Email, "")
}
