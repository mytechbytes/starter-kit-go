package onboarding

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/teams"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// Handler answers the addresses of the checklists.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
	Guard     rbac.Guard
}

type stepResponse struct {
	Key  string `json:"key"`
	Done bool   `json:"done"`
}

type checklistResponse struct {
	Steps     []stepResponse `json:"steps"`
	Dismissed bool           `json:"dismissed"`
}

// Routes adds a person's own list, behind the permissions of their profile, and a team's, for its members.
func (h Handler) Routes(r chi.Router, read, update func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	r.With(read).Get("/onboarding", handle(h.mine))
	r.With(update).Post("/onboarding/dismiss", handle(h.dismissMine))
	member := h.Guard.RequireTeam(teams.ReadTeam)
	r.With(member).Get("/teams/{teamId}/onboarding", handle(h.team))
	r.With(member).Post("/teams/{teamId}/onboarding/dismiss", handle(h.dismissTeam))
}

func write(w http.ResponseWriter, list Checklist) {
	steps := make([]stepResponse, len(list.Steps))
	for i, s := range list.Steps {
		steps[i] = stepResponse(s)
	}
	httpx.JSON(w, http.StatusOK, checklistResponse{Steps: steps, Dismissed: list.Dismissed})
}

func (h Handler) mine(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	list, err := h.Service.Mine(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	write(w, list)
	return nil
}

func (h Handler) dismissMine(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	if err := h.Service.Dismiss(r.Context(), who.UserID, nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h Handler) team(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	access, admitted := rbac.TeamFrom(r.Context())
	if !ok || !admitted {
		return httpx.Unauthorized()
	}
	list, err := h.Service.Team(r.Context(), who.UserID, access.TeamID, access.Permissions)
	if err != nil {
		return err
	}
	write(w, list)
	return nil
}

func (h Handler) dismissTeam(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	access, admitted := rbac.TeamFrom(r.Context())
	if !ok || !admitted {
		return httpx.Unauthorized()
	}
	if err := h.Service.Dismiss(r.Context(), who.UserID, &access.TeamID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
