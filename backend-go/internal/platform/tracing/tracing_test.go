package tracing

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func recorded(t *testing.T) (*Tracer, *tracetest.SpanRecorder) {
	t.Helper()
	spans := tracetest.NewSpanRecorder()
	return With(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))), spans
}

func TestARequestItsQueriesAndNothingPrivate(t *testing.T) {
	tracer, spans := recorded(t)
	var id string
	r := chi.NewRouter()
	r.Use(tracer.HTTP)
	r.Get("/teams/{teamId}", func(w http.ResponseWriter, req *http.Request) {
		id = ID(req.Context())
		q := tracer.Queries()
		ctx := q.TraceQueryStart(req.Context(), nil, pgx.TraceQueryStartData{
			SQL: "-- name: GetTeam :one\nSELECT * FROM teams WHERE id = $1", Args: []any{"sam@example.com"},
		})
		q.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: &pgconn.PgError{Code: "23505", Message: "Key (email)=(sam@example.com)"}})
		ctx = q.TraceQueryStart(req.Context(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
		q.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: pgx.ErrNoRows})
		w.WriteHeader(500)
	})
	r.Get("/healthz", func(http.ResponseWriter, *http.Request) {})
	request := httptest.NewRequest("GET", "/teams/secret-name?token=abc", nil)
	// A caller's own word about a trace is not taken up.
	request.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	r.ServeHTTP(httptest.NewRecorder(), request)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))

	got := spans.Ended()
	var names []string
	for _, s := range got {
		names = append(names, s.Name())
		everything := s.Name() + s.Status().Description
		for _, a := range s.Attributes() {
			everything += a.Value.Emit()
		}
		if strings.Contains(everything, "secret-name") || strings.Contains(everything, "sam@") || strings.Contains(everything, "abc") {
			t.Errorf("private in %s", everything)
		}
	}
	if strings.Join(names, "; ") != "db GetTeam; db select; GET /teams/{teamId}" {
		t.Fatalf("%v", names)
	}
	request3 := got[2]
	if request3.Status().Code != codes.Error || got[0].Status().Description != "23505" || got[1].Status().Code == codes.Error {
		t.Errorf("statuses %v %v %v", request3.Status(), got[0].Status(), got[1].Status())
	}
	if got[0].Parent().SpanID() != request3.SpanContext().SpanID() {
		t.Error("the query is not under the request")
	}
	if id != request3.SpanContext().TraceID().String() || strings.HasPrefix(id, "0123456789") {
		t.Errorf("id %s", id)
	}
}

func TestJobsAreTracedAndLoneQueriesAreNot(t *testing.T) {
	tracer, spans := recorded(t)
	broken := errors.New("no")
	err := tracer.Job(context.Background(), "billing", func(ctx context.Context) error {
		q := tracer.Queries()
		q.TraceQueryEnd(q.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: "UPDATE x"}), nil, pgx.TraceQueryEndData{})
		return broken
	})
	q := tracer.Queries()
	q.TraceQueryEnd(q.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 2"}), nil, pgx.TraceQueryEndData{})
	if !errors.Is(err, broken) || len(spans.Ended()) != 2 || spans.Ended()[1].Name() != "job billing" || spans.Ended()[1].Status().Code != codes.Error {
		t.Errorf("%v %v", err, spans.Ended())
	}
}

func TestSpansReachTheCollector(t *testing.T) {
	var asked atomic.Value
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked.Store(r.URL.Path) }))
	defer collector.Close()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tracer, err := New(context.Background(), Options{Endpoint: collector.URL + "/", Ratio: 1, Service: "test", Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	_ = tracer.Job(context.Background(), "x", func(context.Context) error { return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tracer.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if asked.Load() != "/v1/traces" {
		t.Errorf("asked %v", asked.Load())
	}
}

func TestNoTracerDoesNothing(t *testing.T) {
	tracer, err := New(context.Background(), Options{})
	if tracer != nil || err != nil || tracer.Queries() != nil || tracer.Close(context.Background()) != nil || ID(context.Background()) != "" {
		t.Fatal("something was made of nothing")
	}
	ran := false
	_ = tracer.Job(context.Background(), "x", func(context.Context) error { ran = true; return nil })
	w := httptest.NewRecorder()
	tracer.HTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !ran || w.Code != 204 {
		t.Error("the work was not done")
	}
}
