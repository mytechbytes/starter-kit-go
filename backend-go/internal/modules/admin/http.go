package admin

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
)

// TeamAdministration is what the handler asks teams to do.
type TeamAdministration interface {
	AdminSetArchived(ctx context.Context, teamID uuid.UUID, archived bool) error
	AdminDelete(context.Context, uuid.UUID) error
	AdminTransfer(ctx context.Context, teamID, memberID uuid.UUID) error
	AdminAddMember(ctx context.Context, teamID uuid.UUID, email string, roleID uuid.UUID) error
	AdminRemoveMember(ctx context.Context, teamID, memberID uuid.UUID) error
	AdminRestore(context.Context, uuid.UUID) error
}

// Handler answers the administration addresses.
type Handler struct {
	People    *People
	Roles     *rbac.RoleAdmin
	Teams     TeamAdministration
	TeamRoles TeamRoleLister
	Auditor   Auditor
	Settings  *Configuration
	Dashboard *Dashboard
	Reader    Reader
	// Cookies keep a view of someone else's account in the browser.
	Cookies   security.Cookies
	Responder httpx.Responder
	Guard     rbac.Guard
	// Describe puts a recorded action into words; "" for one that has none.
	Describe func(action string) string
	// Groups are the headings the permissions of modules are listed under.
	Groups map[string]string
	// Categories are the kinds of record in the audit log that modules add.
	Categories []string
}

// Routes adds every address. They go behind authentication; each says what it asks of the caller.
func (h Handler) Routes(r chi.Router) {
	handle := h.Responder.Handle
	may := func(permissions ...rbac.Permission) chi.Router {
		guarded := make([]func(http.Handler) http.Handler, len(permissions))
		for i, p := range permissions {
			guarded[i] = h.Guard.Require(p)
		}
		return r.With(guarded...)
	}
	const (
		people = "/admin/users"
		person = people + "/{userId}"
		roles  = "/admin/roles"
		role   = roles + "/{roleId}"
		teams  = "/admin/teams"
		team   = teams + "/{teamId}"
	)
	may(ReadUsers).Get(people, handle(h.listPeople))
	may(CreateUsers).Post(people, handle(h.addPerson))
	may(ReadUsers).Get(person, handle(h.showPerson))
	may(UpdateUsers).Patch(person, handle(h.updatePerson))
	may(DeleteUsers).Delete(person, handle(h.act(Delete)))
	for _, action := range []Action{Activate, Suspend, Deactivate, Invite, ResetPassword, Confirmation, SignOut} {
		may(action.Needs()).Post(person+"/"+string(action), handle(h.act(action)))
	}
	may(RecoverUsers).Post(person+"/two-step-off", handle(h.turnOffSecondStep))
	may(RecoverUsers).Post(person+"/recovery", handle(h.recover))
	may(ImpersonateUsers).Post(person+"/view", handle(h.view))
	// The action is in the body, so who may is asked once it has been read.
	may(ReadUsers).Post(people+"/bulk", handle(h.bulk))
	may(ReadUsers).Get(person+"/teams", handle(h.personTeams))
	may(ReadUsers).Get(person+"/sessions", handle(h.personSessions))
	may(ReadUsers).Get(person+"/activity", handle(h.personActivity))

	const gone = "/admin/deleted-users"
	may(ReadUsers).Get(gone, handle(h.listDeleted))
	may(DeleteUsers).Post(gone+"/{userId}/restore", handle(h.restore))
	may(DeleteUsers).Post(gone+"/{userId}/erase", handle(h.erase))

	const goneTeams = "/admin/deleted-teams"
	may(ReadTeams).Get(goneTeams, handle(h.listDeletedTeams))
	may(RestoreTeams).Post(goneTeams+"/{teamId}/restore", handle(h.restoreTeam))

	may(rbac.ReadRoles).Get(roles, handle(h.listRoles))
	may(rbac.CreateRoles).Post(roles, handle(h.createRole))
	may(rbac.ReadRoles).Get(role, handle(h.showRole))
	may(rbac.UpdateRoles).Patch(role, handle(h.renameRole))
	may(rbac.DeleteRoles).Delete(role, handle(h.deleteRole))
	may(rbac.UpdateRoles).Put(role+"/permissions", handle(h.setPermissions))
	may(rbac.ReadRoles, ReadUsers).Get(role+"/members", handle(h.roleMembers))
	may(rbac.ReadPermissions).Get("/admin/permissions", handle(h.permissions))

	may(ReadTeams).Get(teams, handle(h.listTeams))
	may(ReadTeams).Get(team, handle(h.showTeam))
	may(ReadTeams).Get(team+"/members", handle(h.teamMembers))
	may("platform:teams.team.update").Post(team+"/archive", handle(h.archive(true)))
	may("platform:teams.team.update").Post(team+"/restore", handle(h.archive(false)))
	may("platform:teams.team.update").Post(team+"/owner", handle(h.transfer))
	may("platform:teams.team.delete").Delete(team, handle(h.deleteTeam))

	may(ReadTeams).Get(team+"/roles", handle(h.teamRoles))
	may("platform:teams.team.update").Post(team+"/members", handle(h.addMember))
	may("platform:teams.team.update").Delete(team+"/members/{memberId}", handle(h.removeMember))

	may(ReadDeliveries).Get("/admin/deliveries", handle(h.deliveries))
	may(ReadAudit).Get("/admin/audit", handle(h.audit))
	may(ReadAudit).Get("/admin/audit/export", handle(h.exportAudit))
	may(ReadSettings).Get("/admin/settings", handle(h.settings))
	may(UpdateSettings).Put("/admin/settings", handle(h.saveSettings))
	may(ReadDashboard).Get("/admin/dashboard", handle(h.dashboard))
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, httpx.NotFound()
	}
	return id, nil
}

// words reads the search of a list.
func words(r *http.Request) string {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(text) > 100 {
		text = string([]rune(text)[:100])
	}
	return text
}

// choice reads a filter, which may be left out or be one of those allowed.
func choice(r *http.Request, name string, allowed ...string) (string, error) {
	value := r.URL.Query().Get(name)
	if value == "" || slices.Contains(allowed, value) {
		return value, nil
	}
	return "", httpx.InvalidField(name, "Choose one of: "+strings.Join(allowed, ", ")+".")
}

func idFilter(r *http.Request, name string) (*uuid.UUID, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, httpx.InvalidField(name, "Choose from the list.")
	}
	return &id, nil
}

func paging(r *http.Request, sorts ...string) (database.Paging, httpx.ListParams, error) {
	params, err := httpx.ParseList(r, sorts...)
	if err != nil {
		return database.Paging{}, params, err
	}
	return database.Paging{Sort: params.Sort, Descending: params.Descending, Limit: params.PageSize, Offset: params.Offset()}, params, nil
}

func mapped[T, U any](items []T, each func(T) U) []U {
	out := make([]U, len(items))
	for i, item := range items {
		out[i] = each(item)
	}
	return out
}

// People.

var statuses = []string{"pending", "invited", "active", "suspended", "deactivated"}

func personResponse(p Person) users.Response {
	role := rbac.Role{Name: p.RoleName}
	if p.RoleID != nil {
		role.ID = *p.RoleID
	}
	return users.NewResponse(p.Account, role)
}

func (h Handler) listPeople(w http.ResponseWriter, r *http.Request) error {
	page, params, err := paging(r, "name", "email", "roleName", "status", "lastActiveAt", "createdAt")
	if err != nil {
		return err
	}
	query := PeopleQuery{Paging: page, Search: words(r)}
	if query.Status, err = choice(r, "status", statuses...); err != nil {
		return err
	}
	if query.RoleID, err = idFilter(r, "role"); err != nil {
		return err
	}
	found, total, err := h.Reader.People(r.Context(), query)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, personResponse), total, params))
	return nil
}

// PersonResponse is everything an administrator sees of one account.
type PersonResponse struct {
	User      users.Response `json:"user"`
	FirstName string         `json:"firstName"`
	LastName  string         `json:"lastName"`
	Company   *string        `json:"company"`
	Timezone  string         `json:"timezone"`
	Language  string         `json:"language"`
	Country   *string        `json:"country"`
	// Manageable is whether the one asking may change this account.
	Manageable bool `json:"manageable"`
	// Viewable is whether the one asking may view the application as this person.
	Viewable     bool                 `json:"viewable"`
	TwoStep      bool                 `json:"twoStep"`
	Providers    []auth.Connection    `json:"providers"`
	Consents     []auth.Consent       `json:"consents"`
	Registration RegistrationResponse `json:"registration"`
}

// RegistrationResponse is how an account came to be.
type RegistrationResponse struct {
	// AddedBy is empty for someone who joined by themself.
	AddedBy             string     `json:"addedBy"`
	InvitedAt           *time.Time `json:"invitedAt"`
	InvitationExpiresAt *time.Time `json:"invitationExpiresAt"`
	AcceptedAt          *time.Time `json:"acceptedAt"`
	FirstMethod         string     `json:"firstMethod"`
	FirstSignInAt       *time.Time `json:"firstSignInAt"`
	EmailVerifiedAt     *time.Time `json:"emailVerifiedAt"`
	PhoneVerifiedAt     *time.Time `json:"phoneVerifiedAt"`
}

func (h Handler) person(ctx context.Context, id uuid.UUID) (PersonResponse, error) {
	var out PersonResponse
	account, err := h.People.Accounts.Get(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		return out, httpx.NotFound()
	}
	if err != nil {
		return out, err
	}
	role, _, err := h.People.Access.PlatformRole(ctx, id)
	if err != nil {
		return out, err
	}
	profile, err := h.People.Accounts.Profile(ctx, id)
	if err != nil {
		return out, err
	}
	out = PersonResponse{
		User: users.NewResponse(account, role), FirstName: profile.FirstName, LastName: profile.LastName, Company: profile.Company,
		Timezone: profile.Timezone, Language: profile.Language, Country: profile.Country,
	}
	if out.Manageable, err = h.People.Manageable(ctx, id); err != nil {
		return out, err
	}
	if out.Viewable, err = h.People.Viewable(ctx, id); err != nil {
		return out, err
	}
	factor, err := h.People.SecondStep.Status(ctx, id)
	if err != nil {
		return out, err
	}
	out.TwoStep = factor.Enabled
	if out.Providers, err = h.People.Credentials.Connections(ctx, id); err != nil {
		return out, err
	}
	if out.Consents, err = h.People.Credentials.Consents(ctx, id); err != nil {
		return out, err
	}
	registration, err := h.Reader.Registration(ctx, id)
	if err != nil {
		return out, err
	}
	out.Registration = RegistrationResponse(registration)
	return out, nil
}

func (h Handler) answerPerson(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	person, err := h.person(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, person)
	return nil
}

type proofRequest struct {
	CurrentPassword string `json:"currentPassword"`
}

type recoveryRequest struct {
	Email           string `json:"email"`
	CurrentPassword string `json:"currentPassword"`
}

// view starts viewing the application as someone: from the answer on, this browser's requests are made as that view.
func (h Handler) view(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var input struct {
		Reason          string `json:"reason"`
		CurrentPassword string `json:"currentPassword"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	tokens, err := h.People.View(r.Context(), id, input.Reason, input.CurrentPassword)
	if err != nil {
		return err
	}
	h.Cookies.SetSupport(w, tokens)
	httpx.NoContent(w)
	return nil
}

func (h Handler) turnOffSecondStep(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var input proofRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.People.TurnOffSecondStep(r.Context(), id, input.CurrentPassword); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) recover(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var input recoveryRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.People.Recover(r.Context(), id, input.Email, input.CurrentPassword); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) showPerson(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	return h.answerPerson(w, r, http.StatusOK, id)
}

// optionalID reads an id that may be left empty.
func optionalID(field, value string) (uuid.UUID, error) {
	if value == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, httpx.InvalidField(field, "Choose from the list.")
	}
	return id, nil
}

func (h Handler) addPerson(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Name   string `json:"name"`
		Email  string `json:"email"`
		RoleID string `json:"roleId"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	roleID, err := optionalID("roleId", input.RoleID)
	if err != nil {
		return err
	}
	id, err := h.People.Add(r.Context(), NewPerson{Name: input.Name, Email: input.Email, RoleID: roleID})
	if err != nil {
		return err
	}
	return h.answerPerson(w, r, http.StatusCreated, id)
}

func (h Handler) updatePerson(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var input struct {
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Name      string `json:"name"`
		JobTitle  string `json:"jobTitle"`
		Company   string `json:"company"`
		Email     string `json:"email"`
		RoleID    string `json:"roleId"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	roleID, err := optionalID("roleId", input.RoleID)
	if err != nil {
		return err
	}
	proposed, err := h.People.Update(r.Context(), id, Changes{
		Edit: users.Edit{
			FirstName: input.FirstName, LastName: input.LastName, DisplayName: input.Name, Designation: input.JobTitle, Company: input.Company,
		},
		Email: input.Email, RoleID: roleID,
	})
	if err != nil {
		return err
	}
	person, err := h.person(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, struct {
		PersonResponse
		// EmailProposed says a link was sent to the new address; the account keeps its old one until it is followed.
		EmailProposed bool `json:"emailProposed"`
	}{person, proposed})
	return nil
}

// act carries out one action on the account in the path.
func (h Handler) act(action Action) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r, "userId")
		if err != nil {
			return err
		}
		if _, err := h.People.Do(r.Context(), action, []uuid.UUID{id}); err != nil {
			return err
		}
		httpx.NoContent(w)
		return nil
	}
}

func (h Handler) bulk(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Action Action      `json:"action"`
		IDs    []uuid.UUID `json:"ids"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if !slices.Contains(BulkActions, input.Action) {
		return httpx.InvalidField("action", "Choose what to do.")
	}
	changed, err := h.People.Do(r.Context(), input.Action, input.IDs)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"changed": changed})
	return nil
}

// existing returns the id in the path of an account that exists.
func (h Handler) existing(r *http.Request) (uuid.UUID, error) {
	id, err := pathID(r, "userId")
	if err != nil {
		return id, err
	}
	if _, err := h.People.Accounts.Get(r.Context(), id); errors.Is(err, users.ErrNotFound) {
		return id, httpx.NotFound()
	} else if err != nil {
		return id, err
	}
	return id, nil
}

type membershipResponse struct {
	MemberID   uuid.UUID  `json:"memberId"`
	TeamID     uuid.UUID  `json:"teamId"`
	TeamName   string     `json:"teamName"`
	RoleName   string     `json:"roleName"`
	Status     string     `json:"status"`
	IsOwner    bool       `json:"isOwner"`
	IsPersonal bool       `json:"isPersonal"`
	JoinedAt   *time.Time `json:"joinedAt"`
	ArchivedAt *time.Time `json:"archivedAt"`
}

func (h Handler) personTeams(w http.ResponseWriter, r *http.Request) error {
	id, err := h.existing(r)
	if err != nil {
		return err
	}
	found, err := h.Reader.Memberships(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": mapped(found, func(m Membership) membershipResponse { return membershipResponse(m) })})
	return nil
}

func (h Handler) personSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := h.existing(r)
	if err != nil {
		return err
	}
	sessions, err := h.People.Sessions.Sessions(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": security.Views(sessions, uuid.Nil)})
	return nil
}

// describe puts an action into words, falling back on its name.
func (h Handler) describe(action string) string {
	if words := h.Describe(action); words != "" {
		return words
	}
	return strings.NewReplacer(".", ": ", "_", " ").Replace(action)
}

type activityResponse struct {
	ID          uuid.UUID `json:"id"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	// Actor is who did it; empty for what the program did itself.
	Actor      string    `json:"actor"`
	TargetName string    `json:"targetName"`
	At         time.Time `json:"at"`
}

func (h Handler) activityResponse(e Entry) activityResponse {
	return activityResponse{ID: e.ID, Action: e.Action, Description: h.describe(e.Action), Actor: e.ActorName, TargetName: e.TargetName, At: e.At}
}

func (h Handler) personActivity(w http.ResponseWriter, r *http.Request) error {
	id, err := h.existing(r)
	if err != nil {
		return err
	}
	page, params, err := paging(r, "-at")
	if err != nil {
		return err
	}
	found, total, err := h.Reader.Entries(r.Context(), AuditQuery{Paging: page, UserID: &id})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, h.activityResponse), total, params))
	return nil
}

// Roles and permissions.

// RoleResponse is a role of the installation.
type RoleResponse struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Scope       rbac.Scope        `json:"scope"`
	System      bool              `json:"system"`
	Locked      bool              `json:"locked"`
	Permissions []rbac.Permission `json:"permissions"`
	UserCount   int               `json:"userCount"`
}

func roleResponse(d rbac.Definition) RoleResponse {
	if d.Permissions == nil {
		d.Permissions = []rbac.Permission{}
	}
	return RoleResponse{
		ID: d.ID, Name: d.Name, Description: d.Description, Scope: d.Scope, System: d.IsSystem, Locked: d.IsLocked,
		Permissions: d.Permissions, UserCount: d.Holders,
	}
}

// listRoles pages the roles in memory: an installation has few.
func (h Handler) listRoles(w http.ResponseWriter, r *http.Request) error {
	params, err := httpx.ParseList(r, "name", "userCount")
	if err != nil {
		return err
	}
	scope, err := choice(r, "scope", string(rbac.Platform), string(rbac.Team))
	if err != nil {
		return err
	}
	all, err := h.Roles.List(r.Context())
	if err != nil {
		return err
	}
	search := strings.ToLower(words(r))
	matching := slices.DeleteFunc(all, func(d rbac.Definition) bool {
		return (scope != "" && string(d.Scope) != scope) ||
			!strings.Contains(strings.ToLower(d.Name+" "+d.Description), search)
	})
	slices.SortStableFunc(matching, func(a, b rbac.Definition) int {
		order := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		if params.Sort == "userCount" {
			order = a.Holders - b.Holders
		}
		if params.Descending {
			return -order
		}
		return order
	})
	from := min(params.Offset(), len(matching))
	to := min(from+params.PageSize, len(matching))
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(matching[from:to], roleResponse), len(matching), params))
	return nil
}

func (h Handler) answerRole(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	role, err := h.Roles.Find(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, roleResponse(role))
	return nil
}

func (h Handler) showRole(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "roleId")
	if err != nil {
		return err
	}
	return h.answerRole(w, r, http.StatusOK, id)
}

func (h Handler) createRole(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Scope       rbac.Scope        `json:"scope"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Permissions []rbac.Permission `json:"permissions"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	id, err := h.Roles.Create(r.Context(), rbac.RoleDraft{
		Scope: input.Scope, Name: input.Name, Description: input.Description, Permissions: input.Permissions,
	})
	if err != nil {
		return err
	}
	return h.answerRole(w, r, http.StatusCreated, id)
}

func (h Handler) renameRole(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "roleId")
	if err != nil {
		return err
	}
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Roles.Rename(r.Context(), id, input.Name, input.Description); err != nil {
		return err
	}
	return h.answerRole(w, r, http.StatusOK, id)
}

func (h Handler) setPermissions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "roleId")
	if err != nil {
		return err
	}
	var input struct {
		Permissions []rbac.Permission `json:"permissions"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if input.Permissions == nil {
		return httpx.InvalidField("permissions", "Send the permissions the role is to hold.")
	}
	if err := h.Roles.SetPermissions(r.Context(), id, input.Permissions); err != nil {
		return err
	}
	return h.answerRole(w, r, http.StatusOK, id)
}

func (h Handler) deleteRole(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "roleId")
	if err != nil {
		return err
	}
	if err := h.Roles.Delete(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type holderResponse struct {
	UserID   uuid.UUID  `json:"userId"`
	Name     string     `json:"name"`
	Email    *string    `json:"email"`
	Status   string     `json:"status"`
	TeamID   *uuid.UUID `json:"teamId"`
	TeamName string     `json:"teamName"`
	MemberID *uuid.UUID `json:"memberId"`
}

func (h Handler) holders(w http.ResponseWriter, r *http.Request, team bool, query HolderQuery) error {
	page, params, err := paging(r, "name", "team")
	if err != nil {
		return err
	}
	query.Paging, query.Search = page, words(r)
	found, total, err := h.Reader.Holders(r.Context(), team, query)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, func(x Holder) holderResponse { return holderResponse(x) }), total, params))
	return nil
}

func (h Handler) roleMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "roleId")
	if err != nil {
		return err
	}
	role, err := h.Roles.Find(r.Context(), id)
	if err != nil {
		return err
	}
	return h.holders(w, r, role.Scope == rbac.Team, HolderQuery{RoleID: &id})
}

type permissionResponse struct {
	Key      rbac.Permission `json:"key"`
	Scope    rbac.Scope      `json:"scope"`
	Module   string          `json:"module"`
	Resource string          `json:"resource"`
	Action   string          `json:"action"`
	Label    string          `json:"label"`
	// Group is the heading a screen lists it under.
	Group string `json:"group"`
}

var groups = map[string]string{
	"audit": "Audit log", "authorization": "Roles", "dashboard": "Dashboard", "members": "Members",
	"notifications": "Messages", "profile": "Own profile", "security": "Own security", "settings": "Settings", "teams": "Teams",
	"users": "Users",
}

func (h Handler) permissions(w http.ResponseWriter, r *http.Request) error {
	catalogue, err := h.Roles.Catalogue(r.Context())
	if err != nil {
		return err
	}
	items := mapped(catalogue, func(c rbac.CatalogueEntry) permissionResponse {
		_, rest, _ := strings.Cut(string(c.Permission), ":")
		parts := strings.SplitN(rest, ".", 3)
		for len(parts) < 3 {
			parts = append(parts, "")
		}
		group := groups[parts[0]]
		if group == "" {
			group = h.Groups[parts[0]]
		}
		if group == "" {
			group = parts[0]
		}
		return permissionResponse{
			Key: c.Permission, Scope: c.Permission.Scope(), Module: parts[0], Resource: parts[1], Action: parts[2], Label: c.Label, Group: group,
		}
	})
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// Teams.

type teamResponse struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	OwnerID     uuid.UUID  `json:"ownerId"`
	OwnerName   string     `json:"ownerName"`
	OwnerEmail  string     `json:"ownerEmail"`
	Members     int        `json:"memberCount"`
	IsPersonal  bool       `json:"isPersonal"`
	PlanName    string     `json:"planName"`
	ArchivedAt  *time.Time `json:"archivedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (h Handler) listTeams(w http.ResponseWriter, r *http.Request) error {
	page, params, err := paging(r, "name", "members", "createdAt")
	if err != nil {
		return err
	}
	query := TeamQuery{Paging: page, Search: words(r)}
	if query.Status, err = choice(r, "status", "active", "archived"); err != nil {
		return err
	}
	found, total, err := h.Reader.Teams(r.Context(), query)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, func(t Team) teamResponse { return teamResponse(t) }), total, params))
	return nil
}

func (h Handler) findTeam(ctx context.Context, id uuid.UUID) (Team, error) {
	found, _, err := h.Reader.Teams(ctx, TeamQuery{ID: &id, Paging: database.Paging{Limit: 1}})
	if err != nil {
		return Team{}, err
	}
	if len(found) == 0 {
		return Team{}, httpx.NotFound()
	}
	return found[0], nil
}

func (h Handler) answerTeam(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	team, err := h.findTeam(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, teamResponse(team))
	return nil
}

func (h Handler) showTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	return h.answerTeam(w, r, id)
}

func (h Handler) teamMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	if _, err := h.findTeam(r.Context(), id); err != nil {
		return err
	}
	return h.holders(w, r, true, HolderQuery{TeamID: &id})
}

func (h Handler) archive(archived bool) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r, "teamId")
		if err != nil {
			return err
		}
		if err := h.Teams.AdminSetArchived(r.Context(), id, archived); err != nil {
			return err
		}
		return h.answerTeam(w, r, id)
	}
}

func (h Handler) transfer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	var input struct {
		MemberID uuid.UUID `json:"memberId"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Teams.AdminTransfer(r.Context(), id, input.MemberID); err != nil {
		return err
	}
	return h.answerTeam(w, r, id)
}

func (h Handler) deleteTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	if err := h.Teams.AdminDelete(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// The audit log.

type entryResponse struct {
	activityResponse
	Category   string          `json:"category"`
	ActorID    *uuid.UUID      `json:"actorId"`
	TargetType string          `json:"targetType"`
	TargetID   *uuid.UUID      `json:"targetId"`
	TeamID     *uuid.UUID      `json:"teamId"`
	TeamName   string          `json:"teamName"`
	IP         string          `json:"ip"`
	Device     string          `json:"device"`
	Metadata   json.RawMessage `json:"metadata"`
}

func (h Handler) entryResponse(e Entry) entryResponse {
	device := ""
	if e.UserAgent != "" {
		device = security.Describe(e.UserAgent).Label()
	}
	metadata := json.RawMessage(e.Metadata)
	if len(metadata) == 0 {
		metadata = json.RawMessage("{}")
	}
	return entryResponse{
		activityResponse: h.activityResponse(e), Category: e.Category, ActorID: e.ActorID, TargetType: e.TargetType,
		TargetID: e.TargetID, TeamID: e.TeamID, TeamName: e.TeamName, IP: e.IP, Device: device, Metadata: metadata,
	}
}

// day reads a date filter such as "2026-11-28", in UTC.
func day(r *http.Request, name string) (time.Time, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return t, httpx.InvalidField(name, "Enter a date.")
	}
	return t, nil
}

func (h Handler) audit(w http.ResponseWriter, r *http.Request) error {
	_, params, err := paging(r, "-at")
	if err != nil {
		return err
	}
	query, err := h.auditQuery(r)
	if err != nil {
		return err
	}
	found, total, err := h.Reader.Entries(r.Context(), query)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, h.entryResponse), total, params))
	return nil
}

// auditQuery reads which entries of the audit log a request is about.
func (h Handler) auditQuery(r *http.Request) (AuditQuery, error) {
	page, _, err := paging(r, "-at")
	if err != nil {
		return AuditQuery{}, err
	}
	query := AuditQuery{Paging: page, Search: words(r)}
	categories := append([]string{"security", "account", "team", "admin"}, h.Categories...)
	if query.Category, err = choice(r, "category", categories...); err != nil {
		return query, err
	}
	for name, into := range map[string]**uuid.UUID{"actorId": &query.ActorID, "userId": &query.UserID, "teamId": &query.TeamID} {
		if *into, err = idFilter(r, name); err != nil {
			return query, err
		}
	}
	if query.From, err = day(r, "from"); err != nil {
		return query, err
	}
	to, err := day(r, "to")
	if err != nil {
		return query, err
	}
	if !to.IsZero() {
		query.Before = to.AddDate(0, 0, 1) // the whole of that day
	}
	return query, nil
}

// Settings.

func (h Handler) settings(w http.ResponseWriter, r *http.Request) error {
	settings, err := h.Settings.Read(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, settings)
	return nil
}

func (h Handler) saveSettings(w http.ResponseWriter, r *http.Request) error {
	var input Platform
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	saved, err := h.Settings.Save(r.Context(), input)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, saved)
	return nil
}

// The dashboard.

type teamSizeResponse struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Members int       `json:"members"`
}

type overviewResponse struct {
	Totals struct {
		Users       int `json:"users"`
		ActiveUsers int `json:"activeUsers"`
		Teams       int `json:"teams"`
		Invitations int `json:"invitations"`
	} `json:"totals"`
	Users         growthResponse `json:"users"`
	Teams         growthResponse `json:"teams"`
	Registrations []Comparison   `json:"registrations"`
	SignIns       struct {
		Total  int        `json:"total"`
		Change float64    `json:"change"`
		Days   []DayCount `json:"days"`
	} `json:"signIns"`
	// These are null for someone who may not see them.
	RecentUsers  []users.Response   `json:"recentUsers"`
	Activity     []activityResponse `json:"activity"`
	LargestTeams []teamSizeResponse `json:"largestTeams"`
	Health       []HealthItem       `json:"health"`
}

type growthResponse struct {
	Trend  []int   `json:"trend"`
	Change float64 `json:"change"`
}

// unless maps a list, keeping the difference between none to show and not allowed to see.
func unless[T, U any](items []T, each func(T) U) []U {
	if items == nil {
		return nil
	}
	return mapped(items, each)
}

func (h Handler) dashboard(w http.ResponseWriter, r *http.Request) error {
	period := r.URL.Query().Get("range")
	if period == "" {
		period = "30d"
	}
	days, ok := Periods[period]
	if !ok {
		return httpx.InvalidField("range", "Choose 7d, 30d or 90d.")
	}
	o, err := h.Dashboard.Overview(r.Context(), days)
	if err != nil {
		return err
	}
	var out overviewResponse
	out.Totals.Users, out.Totals.ActiveUsers, out.Totals.Teams, out.Totals.Invitations =
		o.Counts.Users, o.Counts.Active, o.Counts.Teams, o.Counts.Invitations
	out.Users, out.Teams = growthResponse(o.Users), growthResponse(o.Teams)
	out.Registrations = o.Registrations
	out.SignIns.Total, out.SignIns.Change, out.SignIns.Days = o.SignIns.Total, o.SignIns.Change, o.SignIns.Days
	out.RecentUsers = unless(o.Recent, personResponse)
	out.Activity = unless(o.Activity, h.activityResponse)
	out.LargestTeams = unless(o.Largest, func(t TeamSize) teamSizeResponse { return teamSizeResponse(t) })
	out.Health = o.Health
	if out.Health == nil {
		out.Health = []HealthItem{}
	}
	whole, err := with(out, o.Figures)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, whole)
	return nil
}

// with puts further members into what an object says.
func with(object any, more map[string]any) (map[string]any, error) {
	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &members); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(members)+len(more))
	for name, value := range members {
		out[name] = value
	}
	maps.Copy(out, more)
	return out, nil
}
