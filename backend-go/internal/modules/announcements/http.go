package announcements

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// Handler answers the addresses of announcements.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
}

type shownResponse struct {
	ID       uuid.UUID       `json:"id"`
	Level    Level           `json:"level"`
	StartsAt time.Time       `json:"startsAt"`
	Texts    map[string]Text `json:"texts"`
}

type announcementResponse struct {
	shownResponse
	RoleID    *uuid.UUID `json:"roleId"`
	RoleName  string     `json:"roleName"`
	EndsAt    *time.Time `json:"endsAt"`
	CreatedBy string     `json:"createdBy"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type draftRequest struct {
	Level    Level           `json:"level"`
	RoleID   *uuid.UUID      `json:"roleId"`
	StartsAt *time.Time      `json:"startsAt"`
	EndsAt   *time.Time      `json:"endsAt"`
	Texts    map[string]Text `json:"texts"`
}

// Routes adds what a signed-in person asks about those meant for them.
func (h Handler) Routes(r chi.Router, signedIn func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	r.With(signedIn).Get("/announcements", handle(h.mine))
	r.With(signedIn).Post("/announcements/{announcementId}/dismiss", handle(h.dismiss))
}

// AdminRoutes adds the administrators' addresses, behind the platform's permissions.
func (h Handler) AdminRoutes(r chi.Router, read, update func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	const base = "/admin/announcements"
	r.With(read).Get(base, handle(h.list))
	r.With(update).Post(base, handle(h.publish))
	r.With(update).Put(base+"/{announcementId}", handle(h.change))
	r.With(update).Delete(base+"/{announcementId}", handle(h.remove))
}

func shown(a Announcement) shownResponse {
	return shownResponse{ID: a.ID, Level: a.Level, StartsAt: a.StartsAt, Texts: a.Texts}
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "announcementId"))
	if err != nil {
		return uuid.Nil, httpx.NotFound()
	}
	return id, nil
}

func (h Handler) mine(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	found, err := h.Service.Mine(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	items := make([]shownResponse, len(found))
	for i, a := range found {
		items[i] = shown(a)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h Handler) dismiss(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := h.Service.Dismiss(r.Context(), who.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) error {
	params, err := httpx.ParseList(r, "-startsAt")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Page(r.Context(), params.PageSize, params.Offset())
	if err != nil {
		return err
	}
	items := make([]announcementResponse, len(found))
	for i, a := range found {
		items[i] = announcementResponse{
			shownResponse: shown(a), RoleID: a.RoleID, RoleName: a.RoleName, EndsAt: a.EndsAt,
			CreatedBy: a.CreatedByName, UpdatedAt: a.UpdatedAt,
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) publish(w http.ResponseWriter, r *http.Request) error {
	var input draftRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Publish(r.Context(), Draft(input)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (h Handler) change(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var input draftRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Change(r.Context(), id, Draft(input)); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) remove(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := h.Service.Remove(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
