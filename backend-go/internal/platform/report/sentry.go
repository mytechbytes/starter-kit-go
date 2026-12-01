package report

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DSN is where a project's faults are sent, as such services give it: https://KEY@host/PROJECT.
type DSN struct{ endpoint, key string }

// ParseDSN reads a DSN. The error never repeats it.
func ParseDSN(raw string) (DSN, error) {
	bad := errors.New("not a DSN such as https://key@errors.example.com/1")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User == nil || u.User.Username() == "" {
		return DSN{}, bad
	}
	// The project is the last part of the path; anything before it is where the service is installed.
	path := strings.TrimRight(u.Path, "/")
	i := strings.LastIndex(path, "/")
	if i < 0 || path[i+1:] == "" {
		return DSN{}, bad
	}
	return DSN{
		endpoint: u.Scheme + "://" + u.Host + path[:i] + "/api/" + path[i+1:] + "/envelope/",
		key:      u.User.Username(),
	}, nil
}

// How much waits to be sent, and how much may be sent in a minute: a fault that repeats ten thousand times says no more
// than one that repeats a hundred, and must not slow the application or fill the service.
const (
	waiting    = 100
	perMinute  = 60
	sendWithin = 10 * time.Second
)

// Outcomes of a report, for counting.
const (
	Sent    = "sent"
	Failed  = "failed"
	Dropped = "dropped"
)

// Sentry sends faults in the background.
type Sentry struct {
	dsn                  DSN
	environment, release string
	client               *http.Client
	logger               *slog.Logger
	count                func(outcome string)

	queue chan Event
	done  chan struct{}

	mu     sync.Mutex
	closed bool
	minute time.Time
	sent   int
}

// Options are what a Sentry is made of. Logger must not itself report, or a failure to report would report itself.
type Options struct {
	DSN                  DSN
	Environment, Release string
	Logger               *slog.Logger
	// Count, if set, is told the outcome of each report.
	Count func(outcome string)
}

// NewSentry starts sending. Close it to send what waits.
func NewSentry(o Options) *Sentry {
	if o.Count == nil {
		o.Count = func(string) {}
	}
	s := &Sentry{
		dsn: o.DSN, environment: o.Environment, release: o.Release, logger: o.Logger, count: o.Count,
		// A redirect would carry the key elsewhere.
		client: &http.Client{Timeout: sendWithin, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		queue:  make(chan Event, waiting), done: make(chan struct{}),
	}
	go s.run()
	return s
}

// Report implements Reporter.
func (s *Sentry) Report(_ context.Context, e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := time.Now(); now.Sub(s.minute) >= time.Minute {
		s.minute, s.sent = now, 0
	}
	if s.closed || s.sent >= perMinute {
		s.count(Dropped)
		return
	}
	select {
	case s.queue <- Clean(e):
		s.sent++
	default:
		s.count(Dropped)
	}
}

// Close sends what waits, as long as ctx allows.
func (s *Sentry) Close(ctx context.Context) {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.queue)
	}
	s.mu.Unlock()
	select {
	case <-s.done:
	case <-ctx.Done():
	}
}

func (s *Sentry) run() {
	defer close(s.done)
	for e := range s.queue {
		if err := s.send(e); err != nil {
			s.count(Failed)
			s.logger.Warn("fault not reported", "error", err.Error())
			continue
		}
		s.count(Sent)
	}
}

// envelope writes an event as the protocol asks: a header, then each item with a header of its own, a line each.
func (s *Sentry) envelope(e Event, id string, at time.Time) ([]byte, error) {
	platform := "go"
	if e.Source == Browser {
		platform = "javascript"
	}
	tags := map[string]string{"source": string(e.Source)}
	if e.Route != "" {
		tags["route"] = e.Route
	}
	if e.RequestID != "" {
		tags["request_id"] = e.RequestID
	}
	event := map[string]any{
		"event_id": id, "timestamp": at.UTC().Format(time.RFC3339), "platform": platform, "level": "error",
		"environment": s.environment, "tags": tags,
		"exception": map[string]any{"values": []map[string]string{{"type": e.Kind, "value": e.Message}}},
		// The same kind of fault is one problem, whatever its details say.
		"fingerprint": []string{string(e.Source), e.Kind},
	}
	if s.release != "" {
		event["release"] = s.release
	}
	if e.Stack != "" {
		event["extra"] = map[string]string{"stack": e.Stack}
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	for _, line := range []any{
		map[string]string{"event_id": id, "sent_at": at.UTC().Format(time.RFC3339)}, map[string]string{"type": "event"}, event,
	} {
		if err := encoder.Encode(line); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

func (s *Sentry) send(e Event) error {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	body, err := s.envelope(e, hex.EncodeToString(id), time.Now())
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, s.dsn.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("the address of the error service cannot be used")
	}
	request.Header.Set("Content-Type", "application/x-sentry-envelope")
	request.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_client=starterkit/1.0, sentry_key="+s.dsn.key)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("reach the error service: %w", errors.Unwrap(err))
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("the error service answered %d", response.StatusCode)
	}
	return nil
}
