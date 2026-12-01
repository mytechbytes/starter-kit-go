package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
)

func wrongCredentials() error {
	return httpx.New(http.StatusUnauthorized, httpx.CodeInvalidCredentials, "Email or password is wrong.")
}

// Login signs in with an email address and password. Failures lock the address for a while, whether or not it has an
// account, and the answers do not say which it is.
func (s *Service) Login(ctx context.Context, email, password string, remember bool, link, human string) (Result, error) {
	email, err := users.NormalizeEmail(email)
	problems := map[string]string{}
	if err != nil {
		problems["email"] = "Enter a valid email address."
	}
	if password == "" {
		problems["password"] = "Enter your password."
	}
	if len(problems) > 0 {
		return Result{}, httpx.Invalid(problems)
	}
	if err := s.limit(ctx, limitLogin, caller(ctx)); err != nil {
		return Result{}, err
	}
	key := strings.ToLower(email)
	// Asked about alike whether or not the address has an account.
	fromHere, forThis := counted{askAfterFailures, caller(ctx)}, counted{askAfterAccountFailures, s.subject(key)}
	if err := s.humanAfter(ctx, HumanSignIn, human, fromHere, forThis); err != nil {
		return Result{}, err
	}
	locks := []struct {
		rule    ratelimit.Rule
		subject string
	}{
		{lockFromOneAddress, s.subject(key, caller(ctx))},
		{lockEverywhere, s.subject(key)},
	}
	// Counted before the password is looked at: attempts made at once must not all slip under the limit.
	for _, lock := range locks {
		if err := s.limit(ctx, lock.rule, lock.subject); err != nil {
			return Result{}, err
		}
	}

	account, err := s.o.Accounts.FindByEmail(ctx, email)
	if err != nil && !notFound(err) {
		return Result{}, err
	}
	matches, err := s.o.Passwords.Matches(ctx, account.ID, password)
	if err != nil {
		return Result{}, err
	}
	if !matches {
		var userID *uuid.UUID
		if account.ID != uuid.Nil {
			userID = &account.ID
		}
		if err := s.count(ctx, fromHere, forThis); err != nil {
			return Result{}, err
		}
		if err := s.failed(ctx, userID, key, security.Password, "wrong_credentials"); err != nil {
			return Result{}, err
		}
		return Result{}, wrongCredentials()
	}
	// The password was right. The network's count stays: knowing one account's password excuses no guesses at others.
	if err := s.o.Limiter.Reset(ctx, forThis.rule, forThis.subject); err != nil {
		return Result{}, err
	}
	// Those tries were not guesses.
	for _, lock := range locks {
		if err := s.o.Limiter.Reset(ctx, lock.rule, lock.subject); err != nil {
			return Result{}, err
		}
	}
	switch account.Status {
	case users.Pending:
		if err := s.failed(ctx, &account.ID, key, security.Password, "email_unverified"); err != nil {
			return Result{}, err
		}
		return Result{}, httpx.New(http.StatusForbidden, httpx.CodeEmailUnverified, "Confirm your email address first. We sent you a link.")
	case users.Invited:
		return Result{}, wrongCredentials()
	}
	return s.completeSignIn(ctx, account, security.Password, remember, key, link)
}
