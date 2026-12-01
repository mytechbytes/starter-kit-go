// Package metrics counts and times what the application does, for Prometheus to read. It is the only code that knows
// Prometheus. Every method works on a nil *Metrics, doing nothing, so that nothing else need ask whether there is one.
//
// No label holds anything a person chose or could be known by: addresses are grouped by their pattern.
package metrics

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const namespace = "starterkit"

// Metrics holds what is counted.
type Metrics struct {
	registry    *prometheus.Registry
	requests    *prometheus.CounterVec
	duration    *prometheus.HistogramVec
	inFlight    prometheus.Gauge
	faults      *prometheus.CounterVec
	reports     *prometheus.CounterVec
	messages    *prometheus.CounterVec
	jobs        *prometheus.CounterVec
	jobDuration *prometheus.HistogramVec
	jobSuccess  *prometheus.GaugeVec
}

// New starts counting. release names the version running, if known.
func New(release string) *Metrics {
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: namespace, Name: name, Help: help}, labels)
	}
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: counter("http_requests_total", "Requests answered.", "method", "route", "status"),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Name: "http_request_duration_seconds", Help: "How long requests took.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		}, []string{"method", "route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{Namespace: namespace, Name: "http_requests_in_flight", Help: "Requests being answered now."}),
		faults:   counter("faults_total", "Faults: errors logged by the server and the worker, and those browsers reported.", "source"),
		reports:  counter("fault_reports_total", "Reports to the error tracking service, by outcome.", "outcome"),
		messages: counter("messages_total", "Attempts to send an email, text message, browser notification or webhook, by outcome.", "channel", "result"),
		// "task", as Prometheus has a label "job" of its own.
		jobs: counter("job_runs_total", "Runs of the worker's jobs, by result.", "task", "result"),
		jobDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Name: "job_duration_seconds", Help: "How long runs of the worker's jobs took.",
			Buckets: []float64{.01, .05, .25, 1, 5, 30, 120},
		}, []string{"task"}),
		jobSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace, Name: "job_last_success_timestamp_seconds", Help: "When each job last succeeded.",
		}, []string{"task"}),
	}
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{Namespace: namespace, Name: "build_info", Help: "The version running."}, []string{"release"})
	build.WithLabelValues(release).Set(1)
	m.registry.MustRegister(m.requests, m.duration, m.inFlight, m.faults, m.reports, m.messages, m.jobs, m.jobDuration,
		m.jobSuccess, build, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	// So that an alert on an increase sees the first one.
	for _, source := range []string{"server", "worker", "browser"} {
		m.faults.WithLabelValues(source)
	}
	return m
}

// Handler answers with everything counted.
func (m *Metrics) Handler() http.Handler {
	if m == nil {
		return http.NotFoundHandler()
	}
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError})
}

// Gather returns the names of what is counted, for checking alert rules against.
func (m *Metrics) Gather() ([]string, error) {
	families, err := m.registry.Gather()
	var names []string
	for _, f := range families {
		names = append(names, f.GetName())
	}
	return names, err
}

var methods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// HTTP counts and times every request. It goes where the router's pattern is known once the request is answered.
func (m *Metrics) HTTP(next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m.inFlight.Inc()
		wrapped := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			m.inFlight.Dec()
			// What a caller makes up, a method or an address, must not become a series of its own.
			method, route := r.Method, "unmatched"
			if !slices.Contains(methods, method) {
				method = "other"
			}
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			status := wrapped.Status()
			if status == 0 {
				status = http.StatusOK
			}
			m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
			// A live connection stays open on purpose: how long says nothing about slowness.
			if wrapped.Header().Get("Content-Type") != "text/event-stream" {
				m.duration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
			}
		}()
		next.ServeHTTP(wrapped, r)
	})
}

// Fault counts a fault.
func (m *Metrics) Fault(source string) {
	if m != nil {
		m.faults.WithLabelValues(source).Inc()
	}
}

// Report counts the outcome of a report to the error service.
func (m *Metrics) Report(outcome string) {
	if m != nil {
		m.reports.WithLabelValues(outcome).Inc()
	}
}

// Message counts an attempt to send a message.
func (m *Metrics) Message(channel, result string) {
	if m != nil {
		m.messages.WithLabelValues(channel, result).Inc()
	}
}

// Job runs one of the worker's jobs, counting and timing it.
func (m *Metrics) Job(ctx context.Context, name string, run func(context.Context) error) error {
	if m == nil {
		return run(ctx)
	}
	start := time.Now()
	err := run(ctx)
	// A job cut off because the worker is stopping has not failed.
	if err != nil && ctx.Err() != nil {
		return err
	}
	m.jobDuration.WithLabelValues(name).Observe(time.Since(start).Seconds())
	if err != nil {
		m.jobs.WithLabelValues(name, "failure").Inc()
		return err
	}
	m.jobs.WithLabelValues(name, "success").Inc()
	m.jobSuccess.WithLabelValues(name).SetToCurrentTime()
	return nil
}

// Reading is a figure read when asked for.
type Reading struct {
	Name, Help string
	Labels     map[string]string
	// Read reports false if the figure cannot be had; it is then left out, which is not the same as zero.
	Read func(context.Context) (float64, bool)
}

// readTimeout bounds how long reading the figures may hold up an answer.
const readTimeout = 3 * time.Second

type reading struct {
	desc *prometheus.Desc
	read func(context.Context) (float64, bool)
}

func (r reading) Describe(into chan<- *prometheus.Desc) { into <- r.desc }

func (r reading) Collect(into chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	if value, ok := r.read(ctx); ok {
		into <- prometheus.MustNewConstMetric(r.desc, prometheus.GaugeValue, value)
	}
}

// Watch adds figures read each time the metrics are.
func (m *Metrics) Watch(readings ...Reading) {
	if m == nil {
		return
	}
	for _, r := range readings {
		m.registry.MustRegister(reading{prometheus.NewDesc(namespace+"_"+r.Name, r.Help, nil, r.Labels), r.Read})
	}
}
