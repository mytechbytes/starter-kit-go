// Package tracing follows a request or a job through the application and says where its time went, in OpenTelemetry's
// form. It is the only code that knows the exporter. Every method works on a nil *Tracer, doing nothing.
//
// A span names what ran: the pattern of an address, a query's name, a job. It holds no address as typed, no query's
// values and no message of an error from the database, which can repeat what a person entered.
package tracing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Tracer makes spans and sends them.
type Tracer struct {
	provider *sdktrace.TracerProvider
	tracer   trace.Tracer
}

// Options say where spans go and what they say they come from.
type Options struct {
	// Endpoint is a collector spoken to over HTTP, such as http://collector:4318. Empty for no tracing.
	Endpoint string
	// Ratio is the share of requests and jobs traced.
	Ratio                         float64
	Service, Release, Environment string
	Logger                        *slog.Logger
}

// New starts tracing; with no endpoint it returns nil, which traces nothing.
func New(ctx context.Context, o Options) (*Tracer, error) {
	if o.Endpoint == "" {
		return nil, nil
	}
	address, err := url.Parse(o.Endpoint)
	if err != nil {
		return nil, errors.New("the trace collector's address cannot be read")
	}
	// As the OpenTelemetry convention has it: the variable names the collector, and traces are under it.
	address.Path = strings.TrimRight(address.Path, "/") + "/v1/traces"
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(address.String()))
	if err != nil {
		return nil, fmt.Errorf("tracing: %w", err)
	}
	// A collector that is away is worth a warning, not a fault.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { o.Logger.Warn("traces not sent", "error", err.Error()) }))
	return With(sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(o.Ratio)),
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", o.Service), attribute.String("service.version", o.Release),
			attribute.String("deployment.environment.name", o.Environment),
		)),
	)), nil
}

// With is a Tracer using a provider, for tests.
func With(provider *sdktrace.TracerProvider) *Tracer {
	return &Tracer{provider: provider, tracer: provider.Tracer("starterkit")}
}

// Close sends what waits, as long as ctx allows.
func (t *Tracer) Close(ctx context.Context) error {
	if t == nil {
		return nil
	}
	return t.provider.Shutdown(ctx)
}

// ID is the trace the context belongs to, for the log; empty if it is not traced.
func ID(ctx context.Context) string {
	if span := trace.SpanFromContext(ctx).SpanContext(); span.IsSampled() {
		return span.TraceID().String()
	}
	return ""
}

// HTTP traces each request. What a caller sends about a trace of their own is not taken up: anyone can send it.
func (t *Tracer) HTTP(next http.Handler) http.Handler {
	if t == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Asked every few seconds by machines, and says nothing. A live connection stays open on purpose.
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || strings.HasSuffix(r.URL.Path, "/stream") {
			next.ServeHTTP(w, r)
			return
		}
		ctx, span := t.tracer.Start(r.Context(), "request", trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		wrapped := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
		r = r.WithContext(ctx)
		next.ServeHTTP(wrapped, r)

		route := "unmatched"
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			route = rc.RoutePattern()
		}
		status := wrapped.Status()
		if status == 0 {
			status = http.StatusOK
		}
		span.SetName(r.Method + " " + route)
		span.SetAttributes(
			attribute.String("http.request.method", r.Method), attribute.String("http.route", route),
			attribute.Int("http.response.status_code", status),
		)
		if status >= 500 {
			span.SetStatus(codes.Error, "")
		}
	})
}

// Job traces one run of a job.
func (t *Tracer) Job(ctx context.Context, name string, run func(context.Context) error) error {
	if t == nil {
		return run(ctx)
	}
	ctx, span := t.tracer.Start(ctx, "job "+name)
	defer span.End()
	err := run(ctx)
	if err != nil {
		// The log has the reason.
		span.SetStatus(codes.Error, "")
	}
	return err
}

// Queries traces the database queries made inside a traced request or job; nil for no tracing.
func (t *Tracer) Queries() pgx.QueryTracer {
	if t == nil {
		return nil
	}
	return queries{t.tracer}
}

type queries struct{ tracer trace.Tracer }

type queryKey struct{}

// queryName is the name sqlc gave a query, or the first word of one written by hand.
func queryName(sql string) string {
	sql = strings.TrimSpace(sql)
	if rest, named := strings.CutPrefix(sql, "-- name: "); named {
		name, _, _ := strings.Cut(rest, " ")
		return name
	}
	word := sql
	if i := strings.IndexAny(sql, " \n\t("); i > 0 {
		word = sql[:i]
	}
	if word == "" || len(word) > 20 {
		return "query"
	}
	return strings.ToLower(word)
}

// TraceQueryStart implements pgx.QueryTracer.
func (q queries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	// A query outside anything traced, such as a look for work every few seconds, makes no trace of its own.
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx
	}
	ctx, span := q.tracer.Start(ctx, "db "+queryName(data.SQL), trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("db.system.name", "postgresql")))
	return context.WithValue(ctx, queryKey{}, span)
}

// TraceQueryEnd implements pgx.QueryTracer.
func (q queries) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span, ok := ctx.Value(queryKey{}).(trace.Span)
	if !ok {
		return
	}
	if data.Err != nil && !errors.Is(data.Err, pgx.ErrNoRows) {
		code := ""
		var refused *pgconn.PgError
		if errors.As(data.Err, &refused) {
			code = refused.Code
		}
		span.SetStatus(codes.Error, code)
	}
	span.End()
}
