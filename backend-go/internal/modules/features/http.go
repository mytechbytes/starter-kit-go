package features

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
)

// Handler answers the addresses of feature flags.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
}

type statesResponse struct {
	Features map[string]bool `json:"features"`
}

type flagResponse struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Enabled     bool       `json:"enabled"`
	BuiltIn     bool       `json:"builtIn"`
	UpdatedAt   *time.Time `json:"updatedAt"`
	UpdatedBy   string     `json:"updatedBy"`
	// Targeted, with what follows, says who a flag that was added is on for.
	Targeted bool        `json:"targeted"`
	PlanIDs  []uuid.UUID `json:"planIds"`
	TeamIDs  []uuid.UUID `json:"teamIds"`
	Percent  int         `json:"percent"`
}

type audienceRequest struct {
	Targeted bool        `json:"targeted"`
	PlanIDs  []uuid.UUID `json:"planIds"`
	TeamIDs  []uuid.UUID `json:"teamIds"`
	Percent  int         `json:"percent"`
}

type choiceResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type addRequest struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type changeRequest struct {
	Enabled     *bool            `json:"enabled"`
	Name        *string          `json:"name"`
	Description *string          `json:"description"`
	Audience    *audienceRequest `json:"audience"`
}

// PublicRoutes adds the address anyone may ask which features are on: a sign-in screen needs to know too.
func (h Handler) PublicRoutes(r chi.Router) {
	r.Get("/features", h.Responder.Handle(h.states))
}

// AdminRoutes adds the administrators' addresses, behind the platform's permissions.
func (h Handler) AdminRoutes(r chi.Router, read, update func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	const base = "/admin/features"
	r.With(read).Get(base, handle(h.list))
	r.With(update).Post(base, handle(h.add))
	r.With(update).Patch(base+"/{key}", handle(h.change))
	r.With(update).Delete(base+"/{key}", handle(h.remove))
	// Not under the flags' own addresses, where any word names a flag.
	r.With(read).Get("/admin/feature-targets", handle(h.targets))
}

// TeamRoutes adds the address a team's members ask which features are on for them, behind the permission given.
func (h Handler) TeamRoutes(r chi.Router, member func(http.Handler) http.Handler) {
	r.With(member).Get("/teams/{teamId}/features", h.Responder.Handle(h.ofTeam))
}

func (h Handler) ofTeam(w http.ResponseWriter, r *http.Request) error {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return httpx.NotFound()
	}
	on, err := h.Service.ForTeam(r.Context(), access.TeamID)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	httpx.JSON(w, http.StatusOK, statesResponse{Features: on})
	return nil
}

func (h Handler) targets(w http.ResponseWriter, r *http.Request) error {
	plans, teams, err := h.Service.Choices(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	list := func(choices []Choice) []choiceResponse {
		out := make([]choiceResponse, len(choices))
		for i, c := range choices {
			out[i] = choiceResponse(c)
		}
		return out
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"plans": list(plans), "teams": list(teams)})
	return nil
}

func (h Handler) states(w http.ResponseWriter, r *http.Request) error {
	all, err := h.Service.All(r.Context())
	if err != nil {
		return err
	}
	out := statesResponse{Features: make(map[string]bool, len(all))}
	for _, f := range all {
		// One for some teams only is not on for whoever has not said which team they ask for.
		out.Features[f.Key] = f.Enabled && !f.Targeted
	}
	// Asked after each time, so that a switch shows at once.
	w.Header().Set("Cache-Control", "no-cache")
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

// answer sends the whole list, as it is after a change.
func (h Handler) answer(w http.ResponseWriter, r *http.Request, status int) error {
	all, err := h.Service.All(r.Context())
	if err != nil {
		return err
	}
	items := make([]flagResponse, len(all))
	for i, f := range all {
		items[i] = flagResponse{
			Key: f.Key, Name: f.Name, Description: f.Description, Enabled: f.Enabled, BuiltIn: f.BuiltIn, UpdatedAt: f.UpdatedAt,
			UpdatedBy: f.UpdatedBy, Targeted: f.Targeted, PlanIDs: ids(f.Plans), TeamIDs: ids(f.Teams), Percent: f.Percent,
		}
	}
	httpx.JSON(w, status, map[string]any{"items": items})
	return nil
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) error {
	return h.answer(w, r, http.StatusOK)
}

func (h Handler) add(w http.ResponseWriter, r *http.Request) error {
	var input addRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Add(r.Context(), input.Key, input.Name, input.Description); err != nil {
		return err
	}
	return h.answer(w, r, http.StatusCreated)
}

func (h Handler) change(w http.ResponseWriter, r *http.Request) error {
	var input changeRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	change := Change{Enabled: input.Enabled, Name: input.Name, Description: input.Description}
	if a := input.Audience; a != nil {
		change.Audience = &Audience{Targeted: a.Targeted, Plans: a.PlanIDs, Teams: a.TeamIDs, Percent: a.Percent}
	}
	if err := h.Service.Update(r.Context(), chi.URLParam(r, "key"), change); err != nil {
		return err
	}
	return h.answer(w, r, http.StatusOK)
}

func (h Handler) remove(w http.ResponseWriter, r *http.Request) error {
	if err := h.Service.Remove(r.Context(), chi.URLParam(r, "key")); err != nil {
		return err
	}
	return h.answer(w, r, http.StatusOK)
}

// ids is a list, empty rather than absent.
func ids(list []uuid.UUID) []uuid.UUID {
	if list == nil {
		return []uuid.UUID{}
	}
	return list
}
