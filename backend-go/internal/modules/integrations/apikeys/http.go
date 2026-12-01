package apikeys

import (
	"context"
	"net/http"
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

// Handler answers the addresses of a team's keys.
type Handler struct {
	Service   *Service
	Proof     Proof
	Responder httpx.Responder
	Guard     rbac.Guard
}

type keyResponse struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Prefix        string     `json:"prefix"`
	Permissions   []string   `json:"permissions"`
	RatePerMinute int        `json:"ratePerMinute"`
	Status        Status     `json:"status"`
	CreatedBy     string     `json:"createdBy"`
	CreatedAt     time.Time  `json:"createdAt"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	LastUsedAt    *time.Time `json:"lastUsedAt"`
	RevokedAt     *time.Time `json:"revokedAt"`
}

type listResponse struct {
	Items []keyResponse `json:"items"`
	// Permissions are all that a key may be given, with what they mean.
	Permissions []permissionResponse `json:"permissions"`
}

type permissionResponse struct {
	Permission rbac.Permission `json:"permission"`
	Label      string          `json:"label"`
	// Grantable is whether the one asking could give it to a new key.
	Grantable bool `json:"grantable"`
}

// Routes adds the addresses. whileOn wraps each, so that they close while integrations are switched off.
func (h Handler) Routes(r chi.Router, whileOn func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	const keys = "/teams/{teamId}/api-keys"
	read := r.With(h.Guard.RequireTeam(Read), whileOn)
	read.Get(keys, handle(h.list))
	r.With(h.Guard.RequireTeam(Update), whileOn).Post(keys, handle(h.create))
	// Asked again by the rules, which allow it while the team is archived too.
	read.Delete(keys+"/{keyId}", handle(h.revoke))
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
	catalogue, err := h.Service.Catalogue.TeamCatalogue(r.Context())
	if err != nil {
		return err
	}
	out := listResponse{Items: make([]keyResponse, len(found)), Permissions: []permissionResponse{}}
	for i, k := range found {
		out.Items[i] = keyResponse{
			ID: k.ID, Name: k.Name, Prefix: k.Prefix, Permissions: k.Permissions, RatePerMinute: k.RatePerMinute, Status: k.Status,
			CreatedBy: k.CreatedByName, CreatedAt: k.CreatedAt, ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt,
		}
	}
	may := access.Permissions.Has(Update)
	for _, entry := range catalogue {
		if slices.Contains(Grantable(h.Service.Offered), entry.Permission) {
			out.Permissions = append(out.Permissions, permissionResponse{
				Permission: entry.Permission, Label: entry.Label, Grantable: may && access.Permissions.Has(entry.Permission),
			})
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
	var input struct {
		Name            string   `json:"name"`
		Permissions     []string `json:"permissions"`
		ExpiresInDays   int      `json:"expiresInDays"`
		RatePerMinute   int      `json:"ratePerMinute"`
		CurrentPassword string   `json:"currentPassword"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	// A key works for as long as it was made to, whoever is at the keyboard afterwards.
	if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
		return err
	}
	secret, err := h.Service.Create(r.Context(), access.TeamID, New{
		Name: input.Name, Permissions: input.Permissions, ExpiresInDays: input.ExpiresInDays, RatePerMinute: input.RatePerMinute,
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"secret": secret})
	return nil
}

func (h Handler) revoke(w http.ResponseWriter, r *http.Request) error {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	id, err := uuid.Parse(chi.URLParam(r, "keyId"))
	if err != nil {
		return httpx.NotFound()
	}
	if err := h.Service.Revoke(r.Context(), access.TeamID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
