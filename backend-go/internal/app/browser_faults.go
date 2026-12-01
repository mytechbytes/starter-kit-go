package app

// Faults that happen in people's browsers. The browser tells the application, on its own address, and the application
// tells the error service: no page loads anything from elsewhere, and what leaves is scrubbed here.

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/metrics"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/report"
	"starterkit/internal/shared/requestmeta"
)

// Anyone may report, signed in or not, so how often is bounded: for a caller, and for everyone together.
var (
	limitFaultsFromOne = ratelimit.Rule{Name: "browser_fault_ip", Max: 20, Window: 10 * time.Minute}
	limitFaults        = ratelimit.Rule{Name: "browser_fault", Max: 300, Window: time.Minute}
)

// maxFaultBytes bounds a report's body.
const maxFaultBytes = 16 << 10

type browserFault struct {
	// Kind is the name of the error, such as "TypeError".
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Stack   string `json:"stack"`
	// Page is the path of the page, without what follows "?" or "#".
	Page string `json:"page"`
}

func (f browserFault) problems() map[string]string {
	problems := map[string]string{}
	for field, limit := range map[string]struct {
		value string
		max   int
	}{"kind": {f.Kind, 100}, "message": {f.Message, 2000}, "stack": {f.Stack, 8000}, "page": {f.Page, 200}} {
		if utf8.RuneCountInString(limit.value) > limit.max {
			problems[field] = "This is too long."
		}
	}
	if strings.TrimSpace(f.Message) == "" {
		problems["message"] = "Say what went wrong."
	}
	if f.Page != "" && !strings.HasPrefix(f.Page, "/") {
		problems["page"] = "Give the path of the page."
	}
	return problems
}

type browserFaults struct {
	limiter  *ratelimit.Limiter
	reporter report.Reporter
	metrics  *metrics.Metrics
	logger   *slog.Logger
}

func (h browserFaults) receive(w http.ResponseWriter, r *http.Request) error {
	for _, limit := range []struct {
		rule    ratelimit.Rule
		subject string
	}{{limitFaultsFromOne, requestmeta.From(r.Context()).Network()}, {limitFaults, "all"}} {
		allowed, wait, err := h.limiter.Hit(r.Context(), limit.rule, limit.subject)
		if err != nil {
			return err
		}
		if !allowed {
			return httpx.TooMany(wait)
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFaultBytes)
	var input browserFault
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if problems := input.problems(); len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	path, _, _ := strings.Cut(input.Page, "?")
	path, _, _ = strings.Cut(path, "#")
	event := report.Clean(report.Event{
		Source: report.Browser, Kind: input.Kind, Message: input.Message, Stack: input.Stack, Route: path,
		RequestID: requestmeta.From(r.Context()).RequestID,
	})
	if event.Kind == "" {
		event.Kind = "Error"
	}
	h.metrics.Fault(string(report.Browser))
	// A warning, not an error: the application's own faults are what the server logs as errors, and this one is
	// reported here, as the browser's.
	h.logger.WarnContext(r.Context(), "browser fault", "kind", event.Kind, "error", event.Message, "page", event.Route,
		"request_id", event.RequestID)
	h.reporter.Report(r.Context(), event)
	httpx.NoContent(w)
	return nil
}
