package auth

import (
	"context"
	"errors"
	"time"

	"starterkit/internal/modules/security"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/secrets"
)

var (
	// One sign-in gets a few tries, then starts again from the first step.
	limitChallengeTries = ratelimit.Rule{Name: "second_step", Max: 5, Window: ChallengeLifetime}
	// And one account only so many, however often the first step is repeated.
	limitFactorTries = ratelimit.Rule{Name: "second_step_account", Max: 10, Window: 15 * time.Minute}
)

func spentChallenge() error {
	return httpx.Expired("This sign-in has expired. Start again from the sign-in page.")
}

// Challenged reports whether a sign-in is waiting for its second step.
func (s *Service) Challenged(ctx context.Context, token string) error {
	var waiting signIn
	err := s.o.Pending.Get(ctx, kindChallenge, token, &waiting)
	if errors.Is(err, ErrNotFound) {
		return spentChallenge()
	}
	return err
}

// CompleteChallenge takes the second step: a code from the authenticator app, or a recovery code.
func (s *Service) CompleteChallenge(ctx context.Context, token, code string) (Result, error) {
	var waiting signIn
	if err := s.o.Pending.Get(ctx, kindChallenge, token, &waiting); errors.Is(err, ErrNotFound) {
		return Result{}, spentChallenge()
	} else if err != nil {
		return Result{}, err
	}
	if err := s.limit(ctx, limitFactorTries, waiting.UserID.String()); err != nil {
		return Result{}, err
	}
	allowed, _, err := s.o.Limiter.Hit(ctx, limitChallengeTries, secretsHex(secrets.HashToken(token)))
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		var spent signIn
		if err := s.o.Pending.Take(ctx, kindChallenge, token, &spent); err != nil && !errors.Is(err, ErrNotFound) {
			return Result{}, err
		}
		return Result{}, spentChallenge()
	}
	account, err := s.o.Accounts.Get(ctx, waiting.UserID)
	if notFound(err) {
		return Result{}, spentChallenge()
	}
	if err != nil {
		return Result{}, err
	}
	if err := s.usable(ctx, account, waiting.Identifier, waiting.Method); err != nil {
		return Result{}, err
	}
	switch err := s.o.Factors.Verify(as(ctx, account.ID), account.ID, code); {
	case errors.Is(err, security.ErrWrongCode):
		if err := s.failed(ctx, &account.ID, waiting.Identifier, waiting.Method, "wrong_second_step"); err != nil {
			return Result{}, err
		}
		return Result{}, wrongCode("That code is wrong. Use the newest code from your app, or a recovery code.")
	// Turned off since the first step: the first step still stands.
	case err != nil && !errors.Is(err, security.ErrFactorOff):
		return Result{}, err
	}
	// Taken, so that one first step opens one session.
	if err := s.o.Pending.Take(ctx, kindChallenge, token, &waiting); errors.Is(err, ErrNotFound) {
		return Result{}, spentChallenge()
	} else if err != nil {
		return Result{}, err
	}
	if err := s.o.Limiter.Reset(ctx, limitFactorTries, waiting.UserID.String()); err != nil {
		return Result{}, err
	}
	return s.openSession(ctx, account, waiting, true)
}
