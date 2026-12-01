package report

import (
	"context"
	"log/slog"
	"strings"
)

// requestSummary is the line written for every request. A failed one has logged its fault already, so reporting this
// too would count it twice.
const requestSummary = "request"

// Handler passes every record on and reports those at the level of an error: whatever the application logs as a fault
// reaches the error service, without each place having to say so.
type Handler struct {
	next     slog.Handler
	reporter Reporter
	source   Source
	// count, if set, is told of each fault.
	count func(Source)
	attrs []slog.Attr
}

// NewHandler wraps next.
func NewHandler(next slog.Handler, reporter Reporter, source Source, count func(Source)) *Handler {
	return &Handler{next: next, reporter: reporter, source: source, count: count}
}

// Enabled implements slog.Handler.
func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle implements slog.Handler.
func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level >= slog.LevelError && record.Message != requestSummary {
		e := Event{Source: h.source, Kind: record.Message, Message: record.Message}
		look := func(a slog.Attr) bool {
			switch a.Key {
			case "error":
				// A recovered panic carries where it happened on the lines after the first.
				first, rest, _ := strings.Cut(a.Value.String(), "\n")
				e.Message, e.Stack = record.Message+": "+first, rest
			case "request_id":
				e.RequestID = a.Value.String()
			case "route":
				e.Route = a.Value.String()
			}
			return true
		}
		for _, a := range h.attrs {
			look(a)
		}
		record.Attrs(look)
		if h.count != nil {
			h.count(h.source)
		}
		h.reporter.Report(ctx, e)
	}
	return h.next.Handle(ctx, record)
}

// WithAttrs implements slog.Handler.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := *h
	out.next = h.next.WithAttrs(attrs)
	out.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &out
}

// WithGroup implements slog.Handler. What is grouped is not looked into.
func (h *Handler) WithGroup(name string) slog.Handler {
	out := *h
	out.next = h.next.WithGroup(name)
	return &out
}
