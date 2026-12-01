package rbac

import (
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// TeamRoleResponse is a role as a team sees it, with what the caller may do with it.
type TeamRoleResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	// IsShared marks a role every team has. IsLocked marks the owner's, which only ownership gives.
	IsShared    bool         `json:"isShared"`
	IsLocked    bool         `json:"isLocked"`
	Permissions []Permission `json:"permissions"`
	MemberCount int          `json:"memberCount"`
	Assignable  bool         `json:"assignable"`
	Editable    bool         `json:"editable"`
	Deletable   bool         `json:"deletable"`
}

// TeamPermissionResponse is a permission a team role may hold.
type TeamPermissionResponse struct {
	Permission Permission `json:"permission"`
	Module     string     `json:"module"`
	Resource   string     `json:"resource"`
	Action     string     `json:"action"`
	Label      string     `json:"label"`
	// Grantable says the caller may put it in a role.
	Grantable bool `json:"grantable"`
}

// TeamRolesResponse is the body of GET /teams/{teamId}/roles.
type TeamRolesResponse struct {
	Items       []TeamRoleResponse       `json:"items"`
	Permissions []TeamPermissionResponse `json:"permissions"`
}

// TeamRoleHandler answers the addresses of a team's roles.
type TeamRoleHandler struct {
	Service   *TeamRoleService
	Responder httpx.Responder
	Guard     Guard
}

// Routes adds the addresses under /teams/{teamId}/roles. They go behind authentication.
func (h TeamRoleHandler) Routes(r chi.Router) {
	handle := h.Responder.Handle
	const roles = "/teams/{teamId}/roles"
	r.With(h.Guard.RequireTeam(ReadTeamRoles)).Get(roles, handle(h.list))
	r.With(h.Guard.RequireTeam(CreateTeamRole)).Post(roles, handle(h.create))
	r.With(h.Guard.RequireTeam(UpdateTeamRole)).Patch(roles+"/{roleId}", handle(h.update))
	r.With(h.Guard.RequireTeam(DeleteTeamRole)).Delete(roles+"/{roleId}", handle(h.delete))
}

func roleResponse(role TeamRole, held Set, own uuid.UUID) TeamRoleResponse {
	covered := held.Covers(role.Permissions)
	changeable := !role.Shared() && role.ID != own && covered
	permissions := role.Permissions
	if permissions == nil {
		permissions = []Permission{}
	}
	return TeamRoleResponse{
		ID: role.ID, Name: role.Name, Description: role.Description, IsShared: role.Shared(), IsLocked: role.IsLocked,
		Permissions: permissions, MemberCount: role.Members, Assignable: !role.IsLocked && covered,
		Editable: changeable && held.Has(UpdateTeamRole), Deletable: changeable && held.Has(DeleteTeamRole),
	}
}

func (h TeamRoleHandler) listed(r *http.Request, teamID uuid.UUID) (TeamRolesResponse, error) {
	list, err := h.Service.List(r.Context(), teamID)
	if err != nil {
		return TeamRolesResponse{}, err
	}
	out := TeamRolesResponse{Items: []TeamRoleResponse{}, Permissions: []TeamPermissionResponse{}}
	for _, role := range list.Roles {
		out.Items = append(out.Items, roleResponse(role, list.Held, list.OwnRole))
	}
	for _, entry := range list.Catalogue {
		_, rest, _ := strings.Cut(string(entry.Permission), ":")
		parts := strings.SplitN(rest, ".", 3)
		out.Permissions = append(out.Permissions, TeamPermissionResponse{
			Permission: entry.Permission, Module: parts[0], Resource: parts[1], Action: parts[2], Label: entry.Label,
			Grantable: entry.Permission != ownership && list.Held.Has(entry.Permission),
		})
	}
	return out, nil
}

func (h TeamRoleHandler) list(w http.ResponseWriter, r *http.Request) error {
	access, ok := TeamFrom(r.Context())
	if !ok {
		return httpx.NotFound()
	}
	out, err := h.listed(r, access.TeamID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type teamRoleRequest struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Permissions []Permission `json:"permissions"`
}

func (h TeamRoleHandler) answer(w http.ResponseWriter, r *http.Request, status int, teamID, roleID uuid.UUID) error {
	out, err := h.listed(r, teamID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(out.Items, func(role TeamRoleResponse) bool { return role.ID == roleID })
	if i < 0 {
		return httpx.NotFound()
	}
	httpx.JSON(w, status, out.Items[i])
	return nil
}

func (h TeamRoleHandler) create(w http.ResponseWriter, r *http.Request) error {
	access, ok := TeamFrom(r.Context())
	if !ok {
		return httpx.NotFound()
	}
	var input teamRoleRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	id, err := h.Service.Create(r.Context(), access.TeamID, RoleInput(input))
	if err != nil {
		return err
	}
	return h.answer(w, r, http.StatusCreated, access.TeamID, id)
}

// target reads the role the path names.
func target(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	access, ok := TeamFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "roleId"))
	if !ok || err != nil {
		return uuid.Nil, uuid.Nil, httpx.NotFound()
	}
	return access.TeamID, id, nil
}

func (h TeamRoleHandler) update(w http.ResponseWriter, r *http.Request) error {
	teamID, roleID, err := target(r)
	if err != nil {
		return err
	}
	var input teamRoleRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Update(r.Context(), teamID, roleID, RoleInput(input)); err != nil {
		return err
	}
	return h.answer(w, r, http.StatusOK, teamID, roleID)
}

func (h TeamRoleHandler) delete(w http.ResponseWriter, r *http.Request) error {
	teamID, roleID, err := target(r)
	if err != nil {
		return err
	}
	if err := h.Service.Delete(r.Context(), teamID, roleID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
