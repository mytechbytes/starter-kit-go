package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"starterkit/internal/installed"
	"starterkit/internal/testsupport"
)

// safe is a buffer the commands may write their log to while the test reads it.
type safe struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safe) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safe) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !done(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
	}
}

// The commands an installation is run with, one after another on an empty database.
func TestAnInstallationIsSetUpRunAndTakenDown(t *testing.T) {
	database, redis := testsupport.EmptyDatabaseURL(t), testsupport.RedisURL(t)
	address := freeAddress(t)
	values := map[string]string{
		"APP_ENV": "test", "APP_ORIGIN": "http://localhost:5180", "DATABASE_URL": database, "REDIS_URL": redis,
		"AUTH_SECRET": strings.Repeat("s", 32), "ENCRYPTION_KEY": strings.Repeat("ab", 32), "HTTP_ADDR": address,
		// Nothing listens there, so that a message is tried and kept for later.
		"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "SMTP_TLS": "none", "MAIL_FROM": "no-reply@example.com",
		"STORAGE_PATH": t.TempDir(), "SEED_PASSWORD": "a-long-enough-password", "DATABASE_APP_ROLE": testsupport.AppRole,
	}
	// Stand-ins for the error service and the trace collector.
	var reported, traced safe
	errorService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(&reported, r.Body) }))
	defer errorService.Close()
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = traced.Write([]byte(r.URL.Path + "\n")) }))
	defer collector.Close()
	serverMetrics, workerMetrics := freeAddress(t), freeAddress(t)
	values["METRICS_ADDR"], values["APP_VERSION"] = serverMetrics, "9.9.9"
	values["ERROR_REPORTING_DSN"] = strings.Replace(errorService.URL, "://", "://key@", 1) + "/1"
	values["OTEL_EXPORTER_OTLP_ENDPOINT"], values["TRACE_SAMPLE_RATIO"] = collector.URL, "1"
	metricsAt := func(address string) string {
		response, err := http.Get("http://" + address + "/metrics")
		if err != nil {
			return ""
		}
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		return string(body)
	}
	getenv := func(name string) string { return values[name] }
	command := func(args ...string) string {
		t.Helper()
		out := &safe{}
		if err := run(context.Background(), args, getenv, out); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return out.String()
	}
	// background runs a command until told to stop, and reports how it ended.
	background := func(args ...string) (log *safe, stop func()) {
		ctx, cancel := context.WithCancel(context.Background())
		log = &safe{}
		ended := make(chan error, 1)
		go func() { ended <- run(ctx, args, getenv, log) }()
		return log, func() {
			t.Helper()
			cancel()
			select {
			case err := <-ended:
				if err != nil {
					t.Errorf("%v ended with %v", args, err)
				}
			case <-time.After(30 * time.Second):
				t.Errorf("%v did not stop", args)
			}
		}
	}
	count := func(query string) (n int) {
		t.Helper()
		conn, err := pgx.Connect(context.Background(), database)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if err := conn.QueryRow(context.Background(), query).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}

	if out := command("migrate", "up"); !strings.Contains(out, "dirty: false") {
		t.Fatalf("migrate: %s", out)
	}
	command("migrate", "version")
	command("seed")
	if count(`SELECT count(*) FROM users`) < 3 {
		t.Error("no sample accounts")
	}
	command("administrator", "first@example.com", "First Admin")
	if count(`SELECT count(*) FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
		WHERE u.email = 'first@example.com' AND r.key = 'super_admin'`) != 1 {
		t.Error("no administrator")
	}

	// The server, as the application's own database account.
	owner := values["DATABASE_URL"]
	u, err := url.Parse(owner)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(testsupport.AppRole, "test-only")
	values["DATABASE_URL"] = u.String()
	_, stopServer := background("serve")
	eventually(t, "the server answers", func() bool {
		return run(context.Background(), []string{"healthcheck"}, getenv, &safe{}) == nil
	})
	values["METRICS_ADDR"] = workerMetrics
	log, stopWorker := background("worker")
	eventually(t, "the worker tries the invitation", func() bool {
		return count(`SELECT count(*) FROM notification_deliveries WHERE attempts > 0`) > 0
	})
	eventually(t, "the worker's figures are answered", func() bool {
		m := metricsAt(workerMetrics)
		return strings.Contains(m, `starterkit_messages_total{channel="email",result="retry"}`) &&
			strings.Contains(m, `starterkit_job_runs_total{result="success",task="sweep"}`) &&
			strings.Contains(m, `starterkit_build_info{release="9.9.9"} 1`)
	})
	// The server's own, on its own address: never on the one requests come to.
	if m := metricsAt(serverMetrics); !strings.Contains(m, "starterkit_worker_alive 1") || !strings.Contains(m, `route="/healthz"`) {
		t.Errorf("the server's figures: %.300s", m)
	}
	if got := metricsAt(address); strings.Contains(got, "starterkit_") {
		t.Error("metrics are answered where requests are")
	}
	// A fault in the server reaches the error service.
	rename := func(statement string) {
		t.Helper()
		conn, err := pgx.Connect(context.Background(), owner)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	rename(`ALTER TABLE feature_flags RENAME TO feature_flags_away`)
	response, err := http.Get("http://" + address + "/api/v1/features")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	rename(`ALTER TABLE feature_flags_away RENAME TO feature_flags`)
	if response.StatusCode != 500 {
		t.Errorf("status %d", response.StatusCode)
	}
	eventually(t, "the fault is reported", func() bool { return strings.Contains(reported.String(), `"type":"request failed"`) })
	stopWorker()
	stopServer()
	// What waited to be sent left as the processes stopped.
	if !strings.Contains(traced.String(), "/v1/traces") {
		t.Error("no traces reached the collector")
	}
	if !strings.Contains(log.String(), "message not sent") {
		t.Errorf("the failure was not logged: %s", log)
	}
	if err := run(context.Background(), []string{"healthcheck"}, getenv, &safe{}); err == nil {
		t.Error("a stopped server is reported alive")
	}
	if strings.Contains(log.String(), values["SEED_PASSWORD"]) || strings.Contains(log.String(), "#token=") {
		t.Error("the log holds a secret")
	}

	values["DATABASE_URL"] = owner
	command("migrate", "down", "1")
	command("migrate", "up")
	// A module's migrations are stepped back by its name, where the program has a module with any.
	if sources := installed.Migrations(); len(sources) > 1 {
		command("migrate", "down", "1", sources[1].Name)
		command("migrate", "up")
	}
	command("migrate", "down", "all")
	if count(`SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name NOT LIKE 'schema\_migrations%'`) != 0 {
		t.Error("tables remain")
	}
}

func TestSeedingNeedsAPassword(t *testing.T) {
	values := environment("development")
	err := run(context.Background(), []string{"seed"}, func(name string) string {
		if name == "SEED_PASSWORD" {
			return ""
		}
		return values(name)
	}, &safe{})
	if err == nil || !strings.Contains(err.Error(), "SEED_PASSWORD") {
		t.Errorf("err = %v", err)
	}
}
