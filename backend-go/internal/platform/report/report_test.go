package report

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestScrubRemovesWhoAndSecrets(t *testing.T) {
	for given, leaked := range map[string]string{
		`send to sam.taylor@example.com failed`:                                       "sam.taylor",
		`dial postgres://app:hunter2secret@db:5432/app: refused`:                      "hunter2secret",
		`GET https://x.test/reset-password#token=abc123def failed`:                    "abc123def",
		`GET /verify-email?token=abc123def failed`:                                    "abc123def",
		`password=correct-horse was wrong`:                                            "correct-horse",
		`Authorization: Bearer abc.def.ghi`:                                           "abc.def",
		`bad jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJlaGVyZQ`:             "c2lnbmF0",
		`key 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef leaked`: "0123456789abcdef0123456789",
		`code: 482913 expired`:                                                        "482913",
		`sms to +91 98765 43210 failed`:                                               "98765",
	} {
		if got := Scrub(given); strings.Contains(got, leaked) {
			t.Errorf("%q → %q", given, got)
		}
	}
	// What says what went wrong stays.
	for _, text := range []string{
		"relation \"users\" does not exist (SQLSTATE 42P01)", "context deadline exceeded",
		"user 019f0c2e-7b2a-7c11-9d4e-1a2b3c4d5e6f not found", "goroutine 12 [running]: starterkit/internal/app.(*Modules).Do()",
	} {
		if got := Scrub(text); got != text {
			t.Errorf("%q → %q", text, got)
		}
	}
}

func TestLongTextIsCutAtACharacter(t *testing.T) {
	e := Clean(Event{Message: strings.Repeat("नमस्ते ", 1000), Kind: "a\xff b"})
	if len(e.Message) > maxMessage+len("…") || !utf8.ValidString(e.Message) || !utf8.ValidString(e.Kind) {
		t.Errorf("%d bytes, valid %v", len(e.Message), utf8.ValidString(e.Message))
	}
}

func TestDSN(t *testing.T) {
	for raw, endpoint := range map[string]string{
		"https://abc@errors.example.com/42":       "https://errors.example.com/api/42/envelope/",
		"https://abc@example.com/tools/sentry/7":  "https://example.com/tools/sentry/api/7/envelope/",
		"http://abc:old-secret@localhost:9000/1/": "http://localhost:9000/api/1/envelope/",
	} {
		dsn, err := ParseDSN(raw)
		if err != nil || dsn.endpoint != endpoint || dsn.key != "abc" {
			t.Errorf("%s: %+v %v", raw, dsn, err)
		}
	}
	for _, raw := range []string{"", "errors.example.com/1", "https://errors.example.com/1", "https://abc@errors.example.com/", "ftp://abc@h/1"} {
		_, err := ParseDSN(raw)
		if err == nil {
			t.Errorf("%q accepted", raw)
		} else if raw != "" && strings.Contains(err.Error(), "abc@errors.example.com/\n") {
			t.Error("the error repeats the DSN")
		}
	}
}

type received struct {
	auth, path string
	lines      []map[string]any
}

// service stands for an error tracking service.
func service(t *testing.T, status int) (DSN, func() []received) {
	t.Helper()
	var mu sync.Mutex
	var got []received
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		one := received{auth: r.Header.Get("X-Sentry-Auth"), path: r.URL.Path}
		lines := bufio.NewScanner(r.Body)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var line map[string]any
			if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
				t.Error(err)
			}
			one.lines = append(one.lines, line)
		}
		mu.Lock()
		got = append(got, one)
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	dsn, err := ParseDSN(strings.Replace(server.URL, "://", "://public-key@", 1) + "/9")
	if err != nil {
		t.Fatal(err)
	}
	return dsn, func() []received {
		mu.Lock()
		defer mu.Unlock()
		return append([]received(nil), got...)
	}
}

type counts struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *counts) add(outcome string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[outcome]++
}

func closeSoon(s *Sentry) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.Close(ctx)
}

func TestWhatIsLoggedAsAFaultReachesTheService(t *testing.T) {
	dsn, got := service(t, 200)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tally := &counts{}
	sentry := NewSentry(Options{DSN: dsn, Environment: "test", Release: "1.2.3", Logger: quiet, Count: tally.add})
	faults := 0
	var written strings.Builder
	logger := slog.New(NewHandler(slog.NewJSONHandler(&written, nil), sentry, Server, func(Source) { faults++ }))

	logger.Info("serving")
	logger.Warn("message not sent")
	logger.With("request_id", "req-1").Error("request failed", "error", "panic: boom for sam@example.com\ngoroutine 1 [running]:\nmain.main()")
	logger.Error("request", "status", 500) // the summary of the same request
	closeSoon(sentry)

	reports := got()
	if len(reports) != 1 || faults != 1 || tally.n[Sent] != 1 {
		t.Fatalf("%d reports, %d faults, %v", len(reports), faults, tally.n)
	}
	r := reports[0]
	if r.path != "/api/9/envelope/" || !strings.Contains(r.auth, "sentry_key=public-key") || len(r.lines) != 3 || r.lines[1]["type"] != "event" {
		t.Fatalf("%+v", r)
	}
	body, _ := json.Marshal(r.lines[2])
	for _, want := range []string{`"type":"request failed"`, "panic: boom for [email]", "goroutine 1 [running]", `"request_id":"req-1"`, `"release":"1.2.3"`, `"environment":"test"`, `"source":"server"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(string(body), "sam@example.com") {
		t.Error("the address left the application")
	}
	// The log keeps everything.
	if !strings.Contains(written.String(), "sam@example.com") || !strings.Contains(written.String(), "message not sent") {
		t.Error("the log lost something")
	}
}

func TestAFloodIsCutShortAndAFailureIsOnlyLogged(t *testing.T) {
	dsn, got := service(t, 500)
	var warned strings.Builder
	var mu sync.Mutex
	logger := slog.New(slog.NewTextHandler(writer(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return warned.Write(p)
	}), nil))
	tally := &counts{}
	sentry := NewSentry(Options{DSN: dsn, Logger: logger, Count: tally.add})
	for range 500 {
		sentry.Report(context.Background(), Event{Source: Worker, Kind: "again", Message: "again"})
	}
	closeSoon(sentry)
	sentry.Report(context.Background(), Event{Kind: "late"}) // after closing: dropped, not a crash
	closeSoon(sentry)
	if n := len(got()); n == 0 || n > perMinute {
		t.Errorf("%d sent to the service", n)
	}
	if tally.n[Sent] != 0 || tally.n[Failed] == 0 || tally.n[Failed]+tally.n[Dropped] != 501 {
		t.Errorf("%v", tally.n)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(warned.String(), "fault not reported") || strings.Contains(warned.String(), "public-key") {
		t.Errorf("%.200s", warned.String())
	}
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }

// A service that cannot be reached must not name the key in the log.
func TestAnUnreachableService(t *testing.T) {
	dsn, err := ParseDSN("http://public-key@127.0.0.1:1/9")
	if err != nil {
		t.Fatal(err)
	}
	var warned strings.Builder
	sentry := NewSentry(Options{DSN: dsn, Logger: slog.New(slog.NewTextHandler(&warned, nil))})
	sentry.Report(context.Background(), Event{Kind: "x"})
	closeSoon(sentry)
	if !strings.Contains(warned.String(), "fault not reported") || strings.Contains(warned.String(), "public-key") {
		t.Errorf("%s", warned.String())
	}
}
