package metrics

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func read(t *testing.T, m *Metrics) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body, err := io.ReadAll(w.Body)
	if err != nil || w.Code != 200 {
		t.Fatal(w.Code, err)
	}
	return string(body)
}

func TestRequestsAreGroupedByPattern(t *testing.T) {
	m := New("1.2.3")
	r := chi.NewRouter()
	r.Use(m.HTTP)
	r.Get("/teams/{teamId}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	r.Get("/broken", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	for _, request := range [][2]string{
		{"GET", "/teams/acme"}, {"GET", "/teams/globex"}, {"GET", "/broken"}, {"GET", "/nothing/secret-token"}, {"MADEUP", "/teams/x"},
	} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(request[0], request[1], nil))
	}
	got := read(t, m)
	for _, want := range []string{
		`starterkit_http_requests_total{method="GET",route="/teams/{teamId}",status="204"} 2`,
		`starterkit_http_requests_total{method="GET",route="/broken",status="500"} 1`,
		`starterkit_http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`method="other"`,
		`starterkit_http_request_duration_seconds_count{method="GET",route="/teams/{teamId}"} 2`,
		`starterkit_http_requests_in_flight 0`, `starterkit_build_info{release="1.2.3"} 1`, `starterkit_faults_total{source="browser"} 0`,
		"go_goroutines",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, leaked := range []string{"acme", "secret-token", "MADEUP"} {
		if strings.Contains(got, leaked) {
			t.Errorf("%q became a label", leaked)
		}
	}
}

func TestJobsMessagesAndReadings(t *testing.T) {
	m := New("")
	ctx := context.Background()
	_ = m.Job(ctx, "billing", func(context.Context) error { return nil })
	broken := errors.New("no database")
	if err := m.Job(ctx, "billing", func(context.Context) error { return broken }); !errors.Is(err, broken) {
		t.Error(err)
	}
	stopping, stop := context.WithCancel(ctx)
	stop()
	_ = m.Job(stopping, "prune", func(context.Context) error { return context.Canceled })
	m.Message("email", "sent")
	m.Fault("worker")
	m.Report("failed")
	known := true
	m.Watch(
		Reading{Name: "messages_waiting", Help: "w", Read: func(context.Context) (float64, bool) { return 7, true }},
		Reading{Name: "worker_alive", Help: "a", Read: func(context.Context) (float64, bool) { return 1, known }},
	)
	got := read(t, m)
	for _, want := range []string{
		`starterkit_job_runs_total{result="success",task="billing"} 1`, `starterkit_job_runs_total{result="failure",task="billing"} 1`,
		`starterkit_job_last_success_timestamp_seconds{task="billing"}`, `starterkit_messages_total{channel="email",result="sent"} 1`,
		`starterkit_faults_total{source="worker"} 1`, `starterkit_fault_reports_total{outcome="failed"} 1`,
		"starterkit_messages_waiting 7", "starterkit_worker_alive 1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(got, `task="prune"`) {
		t.Error("a job cut off by stopping was counted")
	}
	known = false
	if strings.Contains(read(t, m), "starterkit_worker_alive") {
		t.Error("a figure that cannot be had was given")
	}
}

func TestNothingIsAskedOfNoMetrics(t *testing.T) {
	var m *Metrics
	m.Fault("server")
	m.Message("sms", "sent")
	m.Report("sent")
	m.Watch(Reading{})
	ran := false
	if err := m.Job(context.Background(), "x", func(context.Context) error { ran = true; return nil }); err != nil || !ran {
		t.Error("the job did not run")
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	w := httptest.NewRecorder()
	m.HTTP(next).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 204 {
		t.Error(w.Code)
	}
}
