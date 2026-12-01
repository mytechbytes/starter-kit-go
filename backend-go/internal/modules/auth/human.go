// Making sure a person, not a program, is asking: joining always, and the other ways in once they have been tried
// repeatedly. Off unless a CAPTCHA is set up.

package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"starterkit/internal/platform/captcha"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/requestmeta"
)

// What a person is asked to confirm they are one for. The screen's check is made for one of these and passes no other.
const (
	HumanRegister = "register"
	HumanSignIn   = "sign_in"
	HumanEmail    = "email"
	HumanCode     = "phone_code"
)

// How much may be tried before a person is asked to show that they are one.
var (
	// Wrong passwords from one network, and for one address from anywhere.
	askAfterFailures        = ratelimit.Rule{Name: "ask_failures_ip", Max: 3, Window: 15 * time.Minute}
	askAfterAccountFailures = ratelimit.Rule{Name: "ask_failures_account", Max: 6, Window: 15 * time.Minute}
	// Messages asked for from one network: links by email, codes by text.
	askAfterMessages = ratelimit.Rule{Name: "ask_messages_ip", Max: 3, Window: time.Hour}
)

// human refuses a request that does not show, with what the CAPTCHA gave the browser, that a person makes it. Where
// the CAPTCHA cannot be asked, it is refused too: what it protects against does not wait.
func (s *Service) human(ctx context.Context, action, token string) error {
	if s.o.Captcha == nil {
		return nil
	}
	if token == "" {
		return httpx.New(http.StatusForbidden, httpx.CodeCaptcha, "Confirm that you are a person, then try again.")
	}
	err := s.o.Captcha.Verify(ctx, token, action, requestmeta.From(ctx).IP)
	switch {
	case errors.Is(err, captcha.ErrFailed):
		return httpx.New(http.StatusForbidden, httpx.CodeCaptcha, "The check that you are a person did not pass. Try it again.")
	case err != nil:
		s.o.Logger.ErrorContext(ctx, "could not check a captcha", "error", err)
		return httpx.New(http.StatusBadGateway, httpx.CodeProviderAway, "We could not check that you are a person just now. Try again shortly.")
	}
	return nil
}

// humanAfter asks for the check only once a limit has been reached.
func (s *Service) humanAfter(ctx context.Context, action, token string, tried ...counted) error {
	if s.o.Captcha == nil {
		return nil
	}
	for _, t := range tried {
		reached, _, err := s.o.Limiter.Reached(ctx, t.rule, t.subject)
		if err != nil {
			return err
		}
		if reached {
			return s.human(ctx, action, token)
		}
	}
	return nil
}

type counted struct {
	rule    ratelimit.Rule
	subject string
}

// count notes one more try towards asking.
func (s *Service) count(ctx context.Context, tried ...counted) error {
	if s.o.Captcha == nil {
		return nil
	}
	for _, t := range tried {
		if _, _, err := s.o.Limiter.Hit(ctx, t.rule, t.subject); err != nil {
			return err
		}
	}
	return nil
}

// messageAsked is a request that sends something: counted, and asked about once there have been several.
func (s *Service) messageAsked(ctx context.Context, action, token string) error {
	from := counted{askAfterMessages, caller(ctx)}
	if err := s.humanAfter(ctx, action, token, from); err != nil {
		return err
	}
	return s.count(ctx, from)
}
