package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
)

func spentRegistration() error {
	return httpx.Expired("This sign-up has expired. Start again from the sign-in page.")
}

// PendingRegistration returns what is known about someone about to join.
func (s *Service) PendingRegistration(ctx context.Context, token string) (Registration, error) {
	var registration Registration
	if err := s.o.Pending.Get(ctx, kindRegistration, token, &registration); errors.Is(err, ErrNotFound) {
		return Registration{}, spentRegistration()
	} else if err != nil {
		return Registration{}, err
	}
	return registration, nil
}

// ProvenEmail is the address the provider vouches for, which cannot be changed while joining; "" if none.
func (r Registration) ProvenEmail() string {
	if r.Identity != nil && r.Identity.EmailVerified {
		return r.Identity.Email
	}
	return ""
}

// CompleteRegistration makes the account of someone who proved their number or provider identity.
//
// An address that has not been proved is not given to the account. A link is sent to it, and it is attached when the
// person follows the link while signed in; if another account uses it, its owner is told instead.
func (s *Service) CompleteRegistration(ctx context.Context, token string, details Details) (Result, error) {
	pending, err := s.PendingRegistration(ctx, token)
	if err != nil {
		return Result{}, err
	}
	if err := s.allowed(ctx, pending.Method); err != nil {
		return Result{}, err
	}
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
	proven := pending.ProvenEmail()
	if proven != "" {
		details.Email = proven
	}
	if problems := details.check(required, false); len(problems) > 0 {
		return Result{}, httpx.Invalid(problems)
	}

	var made users.Account
	var identifier string
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		input := details.account(users.Active)
		input.Phone = pending.Phone
		identifier = pending.Phone
		if pending.Identity != nil {
			identifier = pending.Identity.Subject
		}
		if proven != "" {
			existing, err := s.o.Accounts.FindByEmail(ctx, proven)
			switch {
			case err == nil && existing.Status == users.Pending:
				if err := s.o.Accounts.DiscardPending(ctx, existing.ID); err != nil {
					return err
				}
			case err == nil:
				return httpx.Conflict("An account now uses this email address. Sign in to it instead.")
			case !notFound(err):
				return err
			}
			input.Email, input.EmailVerified = proven, true
		}
		account, err := s.createAccount(ctx, input)
		if err != nil {
			return err
		}
		ctx = as(ctx, account.ID)
		made = account
		if pending.Identity != nil {
			id, err := uuid.NewV7()
			if err != nil {
				return err
			}
			if err := s.o.Repository.AddIdentity(ctx, id, account.ID, *pending.Identity); err != nil {
				return err
			}
		}
		if proven != "" || details.Email == "" {
			return nil
		}
		return s.offerEmail(ctx, account, strings.TrimSpace(details.Email))
	})
	switch {
	case errors.Is(err, users.ErrPhoneTaken), errors.Is(err, ErrIdentityTaken):
		return Result{}, httpx.Conflict("An account exists for this sign-in now. Sign in to it instead.")
	case errors.Is(err, users.ErrEmailTaken):
		return Result{}, httpx.Conflict("An account now uses this email address. Sign in to it instead.")
	case err != nil:
		return Result{}, err
	}
	// Spent only now, so that a mistake leaves it to be corrected.
	var spent Registration
	if err := s.o.Pending.Take(ctx, kindRegistration, token, &spent); err != nil && !errors.Is(err, ErrNotFound) {
		return Result{}, err
	}
	return s.completeSignIn(ctx, made, pending.Method, pending.Remember, identifier, "")
}

// offerEmail sends the link that attaches an unproved address, or tells the address's owner of the attempt.
func (s *Service) offerEmail(ctx context.Context, account users.Account, email string) error {
	if send, err := s.maySend(ctx, mailRegistration, email); err != nil || !send {
		return err
	}
	existing, err := s.o.Accounts.FindByEmail(ctx, email)
	switch {
	case err == nil && existing.Status != users.Pending:
		return s.sendAccountExists(ctx, *existing.Email)
	case err != nil && !notFound(err):
		return err
	}
	return s.sendEmailLink(ctx, account, email, ForAddress)
}
