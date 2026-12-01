// Package captcha checks that a person, not a program, filled in a form. Cloudflare Turnstile does the asking in the
// browser; the server has Turnstile confirm what the browser brought back, as
// https://developers.cloudflare.com/turnstile/get-started/server-side-validation/ describes.
package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
)

// VerifyURL is where Turnstile confirms an answer.
const VerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

const (
	timeout = 10 * time.Second
	// maxToken is the longest answer Turnstile makes.
	maxToken  = 2048
	maxAnswer = 64 << 10
)

// ErrFailed means the answer does not show a person: wrong, used already, out of date or made for something else.
// Any other error means it could not be checked.
var ErrFailed = errors.New("the check that a person is there did not pass")

// Verifier checks an answer given for an action, such as "register", from an address.
type Verifier interface {
	Verify(ctx context.Context, token, action string, from netip.Addr) error
}

// Options are the widget's keys.
type Options struct {
	// URL is VerifyURL unless a test stands in.
	URL, Secret string
	// Host, if set, is the only host name an answer may have been given on.
	Host   string
	Client *http.Client
}

// Turnstile checks answers with Cloudflare.
type Turnstile struct{ o Options }

// New returns a Turnstile.
func New(o Options) *Turnstile {
	if o.Client == nil {
		// The secret goes with the request, so a redirect is not followed.
		o.Client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	if o.URL == "" {
		o.URL = VerifyURL
	}
	return &Turnstile{o}
}

// Verify implements Verifier.
func (t *Turnstile) Verify(ctx context.Context, token, action string, from netip.Addr) error {
	if token == "" || len(token) > maxToken {
		return ErrFailed
	}
	form := url.Values{"secret": {t.o.Secret}, "response": {token}}
	if from.IsValid() {
		form.Set("remoteip", from.String())
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.o.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := t.o.Client.Do(request)
	if err != nil {
		return fmt.Errorf("turnstile: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	var answer struct {
		Success  bool     `json:"success"`
		Errors   []string `json:"error-codes"`
		Action   string   `json:"action"`
		Hostname string   `json:"hostname"`
	}
	// A refusal comes with an answer too, so the answer is read whatever the status.
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer); err != nil {
		return fmt.Errorf("turnstile answered %d with what cannot be read: %w", response.StatusCode, err)
	}
	switch {
	case answer.Success && response.StatusCode == http.StatusOK:
	case slices.ContainsFunc(answer.Errors, func(code string) bool {
		return code == "invalid-input-response" || code == "timeout-or-duplicate" || code == "missing-input-response"
	}):
		return ErrFailed
	default:
		// A wrong secret, or Turnstile's own fault: put right here, not by the person.
		return fmt.Errorf("turnstile answered %d: %s", response.StatusCode, strings.Join(answer.Errors, ", "))
	}
	// An answer given for one form does not pass another. Test keys name neither.
	if answer.Action != "" && answer.Action != action {
		return ErrFailed
	}
	if t.o.Host != "" && answer.Hostname != t.o.Host {
		return ErrFailed
	}
	return nil
}
