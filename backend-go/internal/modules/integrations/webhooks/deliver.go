package webhooks

// Sending what is waiting. The worker does it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"starterkit/internal/modules/integrations"
	"starterkit/internal/platform/outbound"
)

// retryAfter is the wait following each failed attempt; after the last the delivery is given up.
var retryAfter = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour}

const (
	// timeout is how long a receiver has to answer.
	timeout = 10 * time.Second
	// lease is how long a delivery taken up is left to whoever took it, should it never report back.
	lease = 2 * time.Minute
	// batch is how many are taken up at once, and together how many are sent at the same time.
	batch    = 40
	together = 8
)

// Sender sends deliveries.
type Sender struct {
	Service *Service
	Client  *http.Client
	Logger  *slog.Logger
	// Observe, if set, is told the outcome of each attempt: "sent", "retry", "failed" or "skipped".
	Observe func(result string)
}

// NewSender returns a Sender.
func NewSender(service *Service, logger *slog.Logger, observe func(string)) Sender {
	return Sender{Service: service, Client: outbound.Client(timeout, service.Insecure), Logger: logger, Observe: observe}
}

// Send sends what is due. A receiver's failure is recorded for another try and is not an error here.
func (s Sender) Send(ctx context.Context) error {
	for {
		due, err := s.Service.Repository.Claim(ctx, batch, lease)
		if err != nil {
			return err
		}
		var wait sync.WaitGroup
		slots := make(chan struct{}, together)
		faults := make(chan error, len(due))
		for _, delivery := range due {
			slots <- struct{}{}
			wait.Go(func() {
				defer func() { <-slots }()
				if err := s.deliver(ctx, delivery); err != nil {
					faults <- err
				}
			})
		}
		wait.Wait()
		close(faults)
		var failed []error
		for err := range faults {
			failed = append(failed, err)
		}
		if len(failed) > 0 || len(due) < batch || ctx.Err() != nil {
			return errors.Join(failed...)
		}
	}
}

func (s Sender) observed(result string) {
	if s.Observe != nil {
		s.Observe(result)
	}
}

func (s Sender) deliver(ctx context.Context, d Delivery) error {
	repository := s.Service.Repository
	skip := func(why string) error {
		s.observed(string(Skipped))
		return repository.Finish(ctx, d.ID, Skipped, nil, why)
	}
	hook, err := repository.ByID(ctx, d.WebhookID)
	if errors.Is(err, ErrNotFound) {
		return skip("the team is gone")
	}
	if err != nil {
		return err
	}
	on, err := s.Service.Features.Enabled(ctx, integrations.Flag)
	if err != nil {
		return err
	}
	switch {
	case !on:
		return skip("integrations are switched off")
	case !hook.Enabled:
		return skip("the webhook is switched off")
	}
	// Asked now, not when the event happened: someone who has since lost the right sends nothing more.
	needed := hook.Events
	if d.Event != Ping {
		needed = []string{d.Event}
	}
	allowed, err := s.Service.allows(ctx, hook.TeamID, hook.KeptBy, needed)
	if err != nil {
		return err
	}
	if !allowed {
		return skip("whoever set the webhook up can no longer do so")
	}
	secret, err := s.Service.Box.Open(hook.Secret, hook.ID[:])
	if err != nil {
		return fmt.Errorf("decrypt a webhook's secret (was ENCRYPTION_KEY changed?): %w", err)
	}

	status, problem := s.post(ctx, hook, d, string(secret))
	log := s.Logger.With("delivery_id", d.ID, "webhook_id", hook.ID, "event", d.Event, "attempt", d.Attempts)
	switch {
	case problem == "":
		log.InfoContext(ctx, "webhook delivered")
		s.observed(string(Sent))
		return repository.Finish(ctx, d.ID, Sent, status, "")
	case d.Attempts > len(retryAfter):
		// The receiver's fault, not this application's: worth a warning, not an alarm.
		log.WarnContext(ctx, "webhook delivery given up", "error", problem)
		s.observed(string(Failed))
		return repository.Finish(ctx, d.ID, Failed, status, problem)
	}
	log.InfoContext(ctx, "webhook not delivered, will try again", "error", problem)
	s.observed("retry")
	return repository.Retry(ctx, d.ID, time.Now().Add(retryAfter[max(d.Attempts, 1)-1]), status, problem)
}

// post makes the request and says what went wrong, if anything: never with the address, which may hold a password.
func (s Sender) post(ctx context.Context, hook Webhook, d Delivery, secret string) (*int, string) {
	if _, err := outbound.Check(hook.URL, s.Service.Insecure); err != nil {
		return nil, "the address may not be called"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(d.Payload))
	if err != nil {
		return nil, "the address cannot be used"
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "StarterKit-Webhooks/1")
	request.Header.Set("Webhook-Event", d.Event)
	request.Header.Set("Webhook-Delivery", d.ID.String())
	request.Header.Set(SignatureHeader, Sign(secret, time.Now(), d.Payload))
	response, err := s.Client.Do(request)
	if err != nil {
		var failed *url.Error
		switch {
		case errors.Is(err, outbound.ErrRefused):
			return nil, "the address leads into a private network"
		case errors.As(err, &failed) && failed.Timeout():
			return nil, "no answer in time"
		}
		return nil, "could not connect"
	}
	defer func() { _ = response.Body.Close() }()
	// What a receiver says is not kept: only that it was heard.
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	status := response.StatusCode
	if status < 200 || status > 299 {
		return &status, fmt.Sprintf("answered %d", status)
	}
	return &status, ""
}
