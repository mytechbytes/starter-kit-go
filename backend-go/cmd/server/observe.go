package main

// How a running process is watched: its log, its metrics and its faults.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"starterkit/internal/platform/config"
	"starterkit/internal/platform/metrics"
	"starterkit/internal/platform/report"
	"starterkit/internal/platform/tracing"
)

// observed is what watching a process is made of.
type observed struct {
	log      *slog.Logger
	metrics  *metrics.Metrics
	reporter report.Reporter
	tracer   *tracing.Tracer
	// close sends what waits to be reported. It may be called more than once.
	close func()
}

// flushWithin bounds how long stopping waits for reports to leave.
const flushWithin = 5 * time.Second

// watch gives a process its log: every fault logged through it is counted, and reported if a service is configured.
// A process that answers requests or does jobs is traced too, if a collector is configured.
func watch(ctx context.Context, command string, cfg config.Config, plain *slog.Logger) (observed, func(), error) {
	m := metrics.New(cfg.Release)
	var reporter report.Reporter = report.None{}
	flush := func(context.Context) {}
	if cfg.ErrorDSN != nil {
		// Its own failures go to the plain log, or they would report themselves.
		sentry := report.NewSentry(report.Options{
			DSN: *cfg.ErrorDSN, Environment: string(cfg.Env), Release: cfg.Release, Logger: plain, Count: m.Report,
		})
		reporter, flush = sentry, sentry.Close
	}
	var tracer *tracing.Tracer
	if command == "serve" || command == "worker" {
		service := "starterkit-api"
		if command == "worker" {
			service = "starterkit-worker"
		}
		var err error
		tracer, err = tracing.New(ctx, tracing.Options{
			Endpoint: cfg.TraceEndpoint, Ratio: cfg.TraceRatio, Service: service, Release: cfg.Release,
			Environment: string(cfg.Env), Logger: plain,
		})
		if err != nil {
			return observed{}, nil, err
		}
	}
	closing := sync.OnceFunc(func() {
		ctx, cancel := context.WithTimeout(context.Background(), flushWithin)
		defer cancel()
		if err := tracer.Close(ctx); err != nil {
			plain.Warn("traces not sent", "error", err.Error())
		}
		flush(ctx)
	})
	source := report.Server
	if command == "worker" {
		source = report.Worker
	}
	log := slog.New(report.NewHandler(plain.Handler(), reporter, source, func(s report.Source) { m.Fault(string(s)) }))
	return observed{log: log, metrics: m, reporter: reporter, tracer: tracer, close: closing}, closing, nil
}

// crash, deferred, logs a panic that is about to end the process, waits for it to be reported, and lets it go on.
func crash(log *slog.Logger, flush func()) {
	value := recover()
	if value == nil {
		return
	}
	log.Error("crashed", "error", fmt.Sprintf("panic: %v\n%s", value, debug.Stack()))
	flush()
	panic(value)
}

// serveMetrics answers /metrics on its own address, if one is set, and returns how to stop.
func serveMetrics(address string, watched observed) (func(), error) {
	if address == "" {
		return func() {}, nil
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("METRICS_ADDR: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", watched.metrics.Handler())
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			watched.log.Error("metrics stopped being answered", "error", err.Error())
		}
	}()
	watched.log.Info("answering metrics", "address", listener.Addr().String())
	return func() { _ = server.Close() }, nil
}
