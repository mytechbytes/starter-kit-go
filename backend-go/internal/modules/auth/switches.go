package auth

// Which ways of signing in an administrator has left switched on.

import (
	"context"

	"starterkit/internal/modules/features"
	"starterkit/internal/modules/security"
)

// Providers names the identity providers people may use now: those configured, unless that way is switched off.
func (s *Service) Providers(ctx context.Context) ([]security.Method, error) {
	out := []security.Method{}
	on, err := s.o.Features.Enabled(ctx, features.SocialSignIn)
	if err != nil || !on {
		return out, err
	}
	for _, p := range s.o.Providers {
		out = append(out, p.Method())
	}
	return out, nil
}

// codes reports whether signing in by a mobile number can be used now: there is a way to send codes, and it is on.
func (s *Service) codes(ctx context.Context) (bool, error) {
	if s.o.SMS.Provider == "" {
		return false, nil
	}
	return s.o.Features.Enabled(ctx, features.MobileSignIn)
}

// allowed refuses a way of signing in or joining that is switched off. An email and password cannot be.
func (s *Service) allowed(ctx context.Context, method security.Method) error {
	key := features.SocialSignIn
	switch method {
	case security.Password:
		return nil
	case security.OTP:
		key = features.MobileSignIn
	case security.Passkey:
		key = features.PasskeySignIn
	}
	on, err := s.o.Features.Enabled(ctx, key)
	if err == nil && !on {
		return features.Off()
	}
	return err
}
