package maintenance

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/platform/httpx"
)

// Handler answers the addresses of maintenance mode.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
}

type stateResponse struct {
	Enabled     bool              `json:"enabled"`
	Messages    map[string]string `json:"messages"`
	ExpectedEnd *time.Time        `json:"expectedEnd"`
}

type detailResponse struct {
	stateResponse
	StartedAt *time.Time `json:"startedAt"`
	UpdatedAt *time.Time `json:"updatedAt"`
	UpdatedBy string     `json:"updatedBy"`
}

type changeRequest struct {
	Enabled     bool              `json:"enabled"`
	Messages    map[string]string `json:"messages"`
	ExpectedEnd *time.Time        `json:"expectedEnd"`
}

// PublicRoutes adds the address anyone may ask: the sign-in screen shows the notice too.
func (h Handler) PublicRoutes(r chi.Router) {
	r.Get("/maintenance", h.Responder.Handle(h.state))
}

// AdminRoutes adds the administrators' addresses, behind the permission to switch.
func (h Handler) AdminRoutes(r chi.Router, update func(http.Handler) http.Handler) {
	r.With(update).Get("/admin/maintenance", h.Responder.Handle(h.show))
	r.With(update).Put("/admin/maintenance", h.Responder.Handle(h.set))
}

func public(s State) stateResponse {
	// While it is off, what is being prepared is nobody's business.
	if !s.Enabled {
		return stateResponse{Messages: map[string]string{}}
	}
	out := stateResponse{Enabled: true, Messages: s.Messages, ExpectedEnd: s.ExpectedEnd}
	if out.Messages == nil {
		out.Messages = map[string]string{}
	}
	return out
}

func (h Handler) state(w http.ResponseWriter, r *http.Request) error {
	state, err := h.Service.Current(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	httpx.JSON(w, http.StatusOK, public(state))
	return nil
}

func (h Handler) show(w http.ResponseWriter, r *http.Request) error {
	s, err := h.Service.Current(r.Context())
	if err != nil {
		return err
	}
	out := detailResponse{
		stateResponse: stateResponse{Enabled: s.Enabled, Messages: s.Messages, ExpectedEnd: s.ExpectedEnd},
		StartedAt:     s.StartedAt, UpdatedAt: s.UpdatedAt, UpdatedBy: s.UpdatedByName,
	}
	if out.Messages == nil {
		out.Messages = map[string]string{}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (h Handler) set(w http.ResponseWriter, r *http.Request) error {
	var input changeRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Set(r.Context(), Change(input)); err != nil {
		return err
	}
	return h.show(w, r)
}

// allowed are the changes that go on during maintenance: getting in and out, reporting a fault, and the switch itself,
// which has a permission of its own.
var allowed = []string{
	"/api/v1/auth/login", "/api/v1/auth/otp/request", "/api/v1/auth/otp/verify", "/api/v1/auth/mfa/verify",
	"/api/v1/auth/refresh", "/api/v1/auth/logout", "/api/v1/auth/logout-all", "/api/v1/support/end", "/api/v1/errors",
	"/api/v1/admin/maintenance",
}

// Gate refuses changes while maintenance mode is on. It goes after authentication, which says who is asking.
func (s *Service) Gate(responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return responder.Handle(func(w http.ResponseWriter, r *http.Request) error {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				path := strings.TrimSuffix(r.URL.Path, "/")
				passes := false
				for _, a := range allowed {
					passes = passes || path == a
				}
				if !passes {
					if err := s.Check(r.Context()); err != nil {
						return err
					}
				}
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}
