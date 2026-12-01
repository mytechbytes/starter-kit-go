package auth

import (
	"context"
	"errors"

	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
)

// RegisterInvited makes an account for someone who holds an invitation sent to an address that has none, joins them to
// the team and signs them in. The address is the invitation's, and following its link has shown it is theirs.
func (s *Service) RegisterInvited(ctx context.Context, token string, details Details, password string) (Result, error) {
	if err := s.limit(ctx, limitRegister, caller(ctx)); err != nil {
		return Result{}, err
	}
	offer, err := s.o.Teams.Look(ctx, token)
	if err != nil {
		return Result{}, err
	}
	// Whoever holds the link learns no more than that it invites an address, which the link itself shows them.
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
	details.Email = offer.Invitation.Email
	problems := details.check(required, true)
	if err := ValidPassword(password); err != nil {
		problems["password"] = "Use 8 to 128 characters."
	}
	if len(problems) > 0 {
		return Result{}, httpx.Invalid(problems)
	}
	hash, err := s.o.Passwords.Hash(password)
	if err != nil {
		return Result{}, err
	}

	var made users.Account
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		offer, err := s.o.Teams.Claim(ctx, token)
		if err != nil {
			return err
		}
		existing, err := s.o.Accounts.FindByEmail(ctx, offer.Invitation.Email)
		switch {
		case err == nil && existing.Status == users.Pending:
			// Never confirmed, so nobody has shown it is theirs. This person just has.
			if err := s.o.Accounts.DiscardPending(ctx, existing.ID); err != nil {
				return err
			}
		case err == nil:
			return haveAccount()
		case !notFound(err):
			return err
		}
		input := details.account(users.Active)
		input.Email, input.EmailVerified = offer.Invitation.Email, true
		if made, err = s.createAccount(ctx, input); err != nil {
			return err
		}
		ctx = as(ctx, made.ID)
		if err := s.o.Passwords.Store(ctx, made.ID, hash); err != nil {
			return err
		}
		_, err = s.o.Teams.Accept(ctx, token)
		return err
	})
	if errors.Is(err, users.ErrEmailTaken) {
		return Result{}, haveAccount()
	}
	if err != nil {
		return Result{}, err
	}
	return s.completeSignIn(ctx, made, security.Password, false, offer.Invitation.Email, "")
}

func haveAccount() error {
	return httpx.Conflict("You already have an account. Sign in to accept the invitation.")
}
