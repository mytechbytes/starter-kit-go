// Package middleware holds what every request passes through.
package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/tracing"
	"starterkit/internal/shared/requestmeta"
)

// ClientIP finds the caller's address. X-Forwarded-For is believed only from the given proxy ranges; with none, the
// address of the connection is used and the header ignored.
func ClientIP(trustedProxies []string) func(http.Handler) http.Handler {
	if len(trustedProxies) == 0 {
		return chimw.ClientIPFromRemoteAddr
	}
	return chimw.ClientIPFromXFF(trustedProxies...)
}

// RequestMeta gives the request an id of our own choosing and notes where it came from. It follows ClientIP.
func RequestMeta(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent := r.UserAgent()
		if len(userAgent) > 512 {
			userAgent = userAgent[:512]
		}
		accepts := r.Header.Get("Accept-Language")
		if len(accepts) > 200 {
			accepts = accepts[:200]
		}
		meta := requestmeta.Meta{
			RequestID: uuid.NewString(),
			IP:        chimw.GetClientIPAddr(r.Context()),
			UserAgent: userAgent,
			Accepts:   accepts,
		}
		w.Header().Set("X-Request-ID", meta.RequestID)
		next.ServeHTTP(w, r.WithContext(requestmeta.With(r.Context(), meta)))
	})
}

// Log writes one line for each request. Queries and bodies are left out, as they can carry secrets.
func Log(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			wrapped := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(wrapped, r)

			status := wrapped.Status()
			if status == 0 {
				status = http.StatusOK
			}
			// The pattern, such as /teams/{teamId}, groups requests; unknown addresses are not echoed.
			route := ""
			if rc := chi.RouteContext(r.Context()); rc != nil {
				route = rc.RoutePattern()
			}
			level := slog.LevelInfo
			switch {
			case status >= 500:
				level = slog.LevelError
			case route == "/healthz" || route == "/readyz":
				level = slog.LevelDebug
			}
			meta := requestmeta.From(r.Context())
			logger.LogAttrs(r.Context(), level, "request",
				slog.String("request_id", meta.RequestID),
				slog.String("method", r.Method),
				slog.String("route", route),
				slog.Int("status", status),
				slog.Int("bytes", wrapped.BytesWritten()),
				slog.Duration("duration", time.Since(start)),
				slog.String("ip", meta.IP.String()),
				// Empty unless this request was traced.
				slog.String("trace_id", tracing.ID(r.Context())),
			)
		})
	}
}

// Recover answers a panic with a plain 500 and logs where it happened.
func Recover(responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				value := recover()
				if value == nil {
					return
				}
				// net/http's own signal to drop the connection.
				if value == http.ErrAbortHandler {
					panic(value)
				}
				responder.Fail(w, r, fmt.Errorf("panic: %v\n%s", value, debug.Stack()))
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders suits an API that serves only data: nothing may be run, framed or cached.
func SecurityHeaders(https bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			h.Set("Cache-Control", "no-store")
			if https {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CSRFHeader is the header changes must carry. A page of another site cannot add it without our permission.
const CSRFHeader = "X-Requested-With"

// CrossOrigin refuses changes started by another site. Cookies are SameSite as well; this does not rely on that.
func CrossOrigin(responder httpx.Responder, appOrigin string) (func(http.Handler) http.Handler, error) {
	protection := http.NewCrossOriginProtection()
	if err := protection.AddTrustedOrigin(appOrigin); err != nil {
		return nil, fmt.Errorf("trusted origin: %w", err)
	}
	refusal := &httpx.Error{Status: http.StatusForbidden, Code: httpx.CodeCrossOrigin, Message: "This request was not accepted. Reload the page and try again."}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if protection.Check(r) != nil || r.Header.Get(CSRFHeader) == "" {
					responder.Fail(w, r, refusal)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// Limit bounds how much is read from a request and how long it may take.
func Limit(maxBytes int64, timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
