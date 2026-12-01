package webhooks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
)

// Proof asks that the person signed in is still the one at the keyboard.
type Proof interface {
	Confirm(ctx context.Context, password string) error
}

// Handler answers the addresses of a team's webhooks.
type Handler struct {
	Service   *Service
	Proof     Proof
	Responder httpx.Responder
	Guard     rbac.Guard
}

type webhookResponse struct {
	ID          uuid.UUID `json:"id"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	Events      []string  `json:"events"`
	Enabled     bool      `json:"enabled"`
	// Stopped means whoever last set it up no longer could: saving it again puts that right.
	Stopped   bool      `json:"stopped"`
	KeptBy    string    `json:"keptBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type listResponse struct {
	Items []webhookResponse `json:"items"`
	// Events are those the one asking could choose.
	Events []string `json:"events"`
}

type deliveryResponse struct {
	ID             uuid.UUID       `json:"id"`
	Event          string          `json:"event"`
	Status         Status          `json:"status"`
	Attempts       int             `json:"attempts"`
	ResponseStatus *int            `json:"responseStatus"`
	LastError      string          `json:"lastError"`
	Payload        json.RawMessage `json:"payload"`
	CreatedAt      time.Time       `json:"createdAt"`
	SentAt         *time.Time      `json:"sentAt"`
	// NextAttemptAt is when it is tried again, for one that is waiting.
	NextAttemptAt *time.Time `json:"nextAttemptAt"`
}

type draftRequest struct {
	URL             *string  `json:"url"`
	Description     *string  `json:"description"`
	Events          []string `json:"events"`
	Enabled         *bool    `json:"enabled"`
	CurrentPassword string   `json:"currentPassword"`
}

func (d draftRequest) draft() Draft {
	return Draft{URL: d.URL, Description: d.Description, Events: d.Events, Enabled: d.Enabled}
}

// Routes adds the addresses. whileOn wraps each, so that they close while integrations are switched off.
func (h Handler) Routes(r chi.Router, whileOn func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	const hooks = "/teams/{teamId}/webhooks"
	const hook = hooks + "/{webhookId}"
	read := r.With(h.Guard.RequireTeam(Read), whileOn)
	write := r.With(h.Guard.RequireTeam(Update), whileOn)
	read.Get(hooks, handle(h.list))
	write.Post(hooks, handle(h.create))
	write.Patch(hook, handle(h.update))
	write.Delete(hook, handle(h.remove))
	write.Post(hook+"/secret", handle(h.secret))
	write.Post(hook+"/test", handle(h.test))
	read.Get(hook+"/deliveries", handle(h.deliveries))
	write.Post(hook+"/deliveries/{deliveryId}/redeliver", handle(h.again))
}

// ids reads the team admitted and the webhook named.
func ids(r *http.Request) (team, hook uuid.UUID, err error) {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return team, hook, httpx.Unauthorized()
	}
	hook, err = uuid.Parse(chi.URLParam(r, "webhookId"))
	if err != nil {
		return team, hook, httpx.NotFound()
	}
	return access.TeamID, hook, nil
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) error {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	found, err := h.Service.List(r.Context(), access.TeamID)
	if err != nil {
		return err
	}
	out := listResponse{Items: make([]webhookResponse, len(found)), Events: []string{}}
	for i, hook := range found {
		out.Items[i] = webhookResponse{
			ID: hook.ID, URL: hook.URL, Description: hook.Description, Events: hook.Events, Enabled: hook.Enabled,
			Stopped: hook.Stopped, KeptBy: hook.KeptByName, CreatedAt: hook.CreatedAt, UpdatedAt: hook.UpdatedAt,
		}
		// An address can hold a receiver's password: those who may not set webhooks up see where it leads, no more.
		if !access.Permissions.Has(Update) {
			out.Items[i].URL = shortened(hook.URL)
		}
	}
	if access.Permissions.Has(Update) {
		out.Events = slices.Collect(func(yield func(string) bool) {
			for _, event := range h.Service.events() {
				if access.Permissions.Has(event.Needs) && !yield(event.Name) {
					return
				}
			}
		})
		if out.Events == nil {
			out.Events = []string{}
		}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) error {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	var input draftRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	// What a team does is about to be sent somewhere.
	if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
		return err
	}
	secret, err := h.Service.Create(r.Context(), access.TeamID, input.draft())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"secret": secret})
	return nil
}

func (h Handler) update(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	var input draftRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	// Anything that changes where or what is sent asks who is there; switching it on or off does not.
	if input.URL != nil || input.Events != nil {
		if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
			return err
		}
	}
	if err := h.Service.Update(r.Context(), team, hook, input.draft()); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) remove(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	if err := h.Service.Delete(r.Context(), team, hook); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) secret(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	var input struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
		return err
	}
	secret, err := h.Service.NewSecret(r.Context(), team, hook)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"secret": secret})
	return nil
}

func (h Handler) test(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	if err := h.Service.Test(r.Context(), team, hook); err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (h Handler) deliveries(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	params, err := httpx.ParseList(r, "-createdAt")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Deliveries(r.Context(), team, hook, params.PageSize, params.Offset())
	if err != nil {
		return err
	}
	// What was sent is shown only to those who could have it sent: it can say more than they may read.
	access, _ := rbac.TeamFrom(r.Context())
	items := make([]deliveryResponse, len(found))
	for i, d := range found {
		items[i] = deliveryResponse{
			ID: d.ID, Event: d.Event, Status: d.Status, Attempts: d.Attempts, ResponseStatus: d.ResponseStatus, LastError: d.LastError,
			Payload: json.RawMessage(`null`), CreatedAt: d.CreatedAt, SentAt: d.SentAt,
		}
		if event, known := h.Service.eventNamed(d.Event); !known || access.Permissions.Has(event.Needs) {
			items[i].Payload = d.Payload
		}
		if d.Status == Pending {
			items[i].NextAttemptAt = &found[i].NextAttemptAt
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) again(w http.ResponseWriter, r *http.Request) error {
	team, hook, err := ids(r)
	if err != nil {
		return err
	}
	delivery, err := uuid.Parse(chi.URLParam(r, "deliveryId"))
	if err != nil {
		return httpx.NotFound()
	}
	if err := h.Service.Again(r.Context(), team, hook, delivery); err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// shortened is an address without what follows its host.
func shortened(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/…"
}
