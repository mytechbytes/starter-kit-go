package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/shared/requestmeta"
)

// NoContent answers that it is done.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// JSON answers with body.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The status is sent already; a failure here means the caller has gone.
	_ = json.NewEncoder(w).Encode(body)
}

// Responder turns handler errors into answers.
type Responder struct {
	Logger *slog.Logger
	// Say, if set, puts a message into the caller's language.
	Say func(ctx context.Context, message string) string
}

// Handler is an http handler that may fail.
type Handler func(w http.ResponseWriter, r *http.Request) error

// Handle adapts h to net/http.
func (p Responder) Handle(h Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			p.Fail(w, r, err)
		}
	}
}

// worded is a refusal in the caller's language. The one given is left as it was.
func (p Responder) worded(ctx context.Context, refusal *Error) *Error {
	if p.Say == nil {
		return refusal
	}
	out := *refusal
	out.Message = p.Say(ctx, refusal.Message)
	if refusal.Fields != nil {
		out.Fields = make(map[string]string, len(refusal.Fields))
		for name, message := range refusal.Fields {
			out.Fields[name] = p.Say(ctx, message)
		}
	}
	return &out
}

// Fail answers with err. Anything other than an *Error is logged and reported without detail.
func (p Responder) Fail(w http.ResponseWriter, r *http.Request, err error) {
	var refusal *Error
	if !errors.As(err, &refusal) {
		// A caller who left is not a fault of ours.
		if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
			return
		}
		// The pattern, such as /teams/{teamId}: it groups faults without saying whose address it was.
		route := ""
		if rc := chi.RouteContext(r.Context()); rc != nil {
			route = rc.RoutePattern()
		}
		p.Logger.ErrorContext(r.Context(), "request failed",
			"error", err.Error(), "request_id", requestmeta.From(r.Context()).RequestID, "route", route)
		refusal = &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "Something went wrong. Please try again."}
	}
	if refusal.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(refusal.RetryAfter.Seconds()))))
	}
	JSON(w, refusal.Status, map[string]*Error{"error": p.worded(r.Context(), refusal)})
}
