package security

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// SessionResponse is a place the person is signed in.
type SessionResponse struct {
	ID           uuid.UUID `json:"id"`
	Current      bool      `json:"current"`
	Method       Method    `json:"method"`
	Browser      string    `json:"browser"`
	OS           string    `json:"os"`
	Device       string    `json:"device"`
	IP           string    `json:"ip"`
	Remember     bool      `json:"remember"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActiveAt time.Time `json:"lastActiveAt"`
}

// LoginResponse is a try at signing in to the account.
type LoginResponse struct {
	ID      uuid.UUID `json:"id"`
	Method  Method    `json:"method"`
	Success bool      `json:"success"`
	// Reason says why a failed try failed, such as "wrong_credentials".
	Reason  string    `json:"reason"`
	Browser string    `json:"browser"`
	OS      string    `json:"os"`
	IP      string    `json:"ip"`
	At      time.Time `json:"at"`
}

// EventResponse is something done to the account.
type EventResponse struct {
	ID      uuid.UUID `json:"id"`
	Action  string    `json:"action"`
	Browser string    `json:"browser"`
	OS      string    `json:"os"`
	IP      string    `json:"ip"`
	At      time.Time `json:"at"`
}

// Events reads the audit trail of an account.
type Events interface {
	SecurityEvents(ctx context.Context, userID uuid.UUID, ascending bool, limit, offset int) ([]audit.Event, int, error)
}

// Handler answers where one is signed in and what has happened to one's account.
type Handler struct {
	Service *Service
	Events  Events
	// Describe puts an action into words; "" for one not shown.
	Describe func(action string) string
}

func caller(r *http.Request) (principal.Principal, error) {
	who, ok := principal.From(r.Context())
	if !ok {
		return who, httpx.Unauthorized()
	}
	return who, nil
}

// Views describes sessions, marking the one in use.
func Views(sessions []Session, current uuid.UUID) []SessionResponse {
	out := make([]SessionResponse, len(sessions))
	for i, s := range sessions {
		out[i] = SessionResponse{
			ID: s.ID, Current: s.ID == current, Method: s.Method, Browser: s.Device.Browser, OS: s.Device.OS, Device: s.Device.Kind,
			IP: s.IP, Remember: s.Remember, CreatedAt: s.CreatedAt, LastActiveAt: s.LastActiveAt,
		}
	}
	return out
}

// LoginViews describes attempts.
func LoginViews(attempts []Attempt) []LoginResponse {
	out := make([]LoginResponse, len(attempts))
	for i, a := range attempts {
		out[i] = LoginResponse{
			ID: a.ID, Method: a.Method, Success: a.Success, Reason: a.Reason, Browser: a.Device.Browser, OS: a.Device.OS, IP: a.IP, At: a.At,
		}
	}
	return out
}

// ListSessions answers GET /security/sessions.
func (h Handler) ListSessions(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	sessions, err := h.Service.Sessions(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": Views(sessions, who.SessionID)})
	return nil
}

// RevokeSession answers DELETE /security/sessions/{sessionId}.
func (h Handler) RevokeSession(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(chi.URLParam(r, "sessionId"))
	if err != nil {
		return httpx.NotFound()
	}
	if err := h.Service.RevokeOwn(r.Context(), who.UserID, id); errors.Is(err, ErrNoSession) {
		return httpx.NotFound()
	} else if err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// ListLogins answers GET /security/logins, all or "status=succeeded" or "status=failed".
func (h Handler) ListLogins(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	params, err := httpx.ParseList(r, "-at")
	if err != nil {
		return err
	}
	var success *bool
	switch r.URL.Query().Get("status") {
	case "":
	case "succeeded", "failed":
		wanted := r.URL.Query().Get("status") == "succeeded"
		success = &wanted
	default:
		return httpx.InvalidField("status", "Use succeeded or failed.")
	}
	attempts, total, err := h.Service.Logins(r.Context(), who.UserID, success, !params.Descending, params.PageSize, params.Offset())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(LoginViews(attempts), total, params))
	return nil
}

// EventViews describes audit events in words.
func (h Handler) EventViews(events []audit.Event) []EventResponse {
	out := make([]EventResponse, len(events))
	for i, e := range events {
		words := h.Describe(e.Action)
		if words == "" {
			words = e.Action // shown as recorded, so that the count stays true
		}
		device := Describe(e.UserAgent)
		out[i] = EventResponse{ID: e.ID, Action: words, Browser: device.Browser, OS: device.OS, IP: e.IP, At: e.At}
	}
	return out
}

// ListEvents answers GET /security/activity.
func (h Handler) ListEvents(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	params, err := httpx.ParseList(r, "-at")
	if err != nil {
		return err
	}
	events, total, err := h.Events.SecurityEvents(r.Context(), who.UserID, !params.Descending, params.PageSize, params.Offset())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(h.EventViews(events), total, params))
	return nil
}
