package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// CeremonyResponse is a question for the browser about a passkey, and the token its answer comes back with.
type CeremonyResponse struct {
	Ceremony string          `json:"ceremony"`
	Options  json.RawMessage `json:"options"`
}

// PasskeyResponse is one of the caller's passkeys.
type PasskeyResponse struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Synced     bool       `json:"synced"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// answerRequest carries the browser's answer to a question.
type answerRequest struct {
	Ceremony   string          `json:"ceremony"`
	Credential json.RawMessage `json:"credential"`
}

type passkeySignInRequest struct {
	answerRequest
	Remember bool `json:"remember"`
	Link     bool `json:"link"`
}

type newPasskeyRequest struct {
	answerRequest
	Name string `json:"name"`
}

func (h Handler) passkeyRoutes(r chi.Router) {
	handle := h.Responder.Handle
	r.Post("/auth/passkey/options", handle(h.passkeyQuestion))
	r.Post("/auth/passkey", handle(h.passkeySignIn))
	r.Post("/auth/mfa/passkey/options", handle(h.challengePasskeyQuestion))
	r.Post("/auth/mfa/passkey", handle(h.challengePasskey))
}

func (h Handler) ownPasskeyRoutes(r chi.Router, read, change func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	r.With(read).Get("/security/passkeys", handle(h.passkeys))
	r.With(change).Post("/security/passkeys/options", handle(h.beginPasskey))
	r.With(change).Post("/security/passkeys", handle(h.addPasskey))
	r.With(change).Delete("/security/passkeys/{passkeyId}", handle(h.removePasskey))
}

func ceremony(w http.ResponseWriter, c Ceremony, err error) error {
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, CeremonyResponse{c.Token, c.Options})
	return nil
}

func (h Handler) passkeyQuestion(w http.ResponseWriter, r *http.Request) error {
	c, err := h.Service.PasskeyQuestion(r.Context())
	return ceremony(w, c, err)
}

func (h Handler) passkeySignIn(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in passkeySignInRequest) (Result, error) {
		return h.Service.PasskeySignIn(ctx, in.Ceremony, in.Credential, in.Remember, waitingLink(r, in.Link))
	})
}

func (h Handler) challengePasskeyQuestion(w http.ResponseWriter, r *http.Request) error {
	c, err := h.Service.ChallengePasskeyQuestion(r.Context(), cookieValue(r, challengeCookie))
	return ceremony(w, c, err)
}

func (h Handler) challengePasskey(w http.ResponseWriter, r *http.Request) error {
	return step(h, w, r, func(ctx context.Context, in answerRequest) (Result, error) {
		return h.Service.CompleteChallengeWithPasskey(ctx, cookieValue(r, challengeCookie), in.Ceremony, in.Credential)
	})
}

func (h Handler) passkeys(w http.ResponseWriter, r *http.Request) error {
	held, err := h.Service.Passkeys(r.Context())
	if err != nil {
		return err
	}
	available, err := h.Service.PasskeysOn(r.Context())
	if err != nil {
		return err
	}
	items := make([]PasskeyResponse, len(held))
	for i, p := range held {
		items[i] = PasskeyResponse{ID: p.ID, Name: p.Name, Synced: p.Synced, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "available": available})
	return nil
}

func (h Handler) beginPasskey(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	c, err := h.Service.BeginPasskey(r.Context(), input.CurrentPassword)
	return ceremony(w, c, err)
}

func (h Handler) addPasskey(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in newPasskeyRequest) error {
		return h.Service.AddPasskey(ctx, in.Ceremony, in.Name, in.Credential)
	})
}

func (h Handler) removePasskey(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "passkeyId"))
	if err != nil {
		return httpx.NotFound()
	}
	return send(w, r, func(ctx context.Context, in struct {
		CurrentPassword string `json:"currentPassword"`
	}) error {
		return h.Service.RemovePasskey(ctx, id, in.CurrentPassword)
	})
}
