package rbac

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards team roles.
const (
	CreateTeamRole Permission = "team:authorization.role.create"
	ReadTeamRoles  Permission = "team:authorization.role.read"
	UpdateTeamRole Permission = "team:authorization.role.update"
	DeleteTeamRole Permission = "team:authorization.role.delete"
)

const (
	viewTeam    Permission = "team:teams.team.read"
	viewMembers Permission = "team:members.member.read"
	// ownership passes with the team itself and is never part of a role someone makes.
	ownership Permission = "team:teams.ownership.update"
)

// MaxTeamRoles is how many roles of its own a team may have.
const MaxTeamRoles = 50

var (
	// ErrRoleNotFound means the team has no such role: not a shared one and not one of its own.
	ErrRoleNotFound  = errors.New("no such role in this team")
	ErrRoleNameTaken = errors.New("a role of this name exists")
)

// TeamRole is a role as one team may use it.
type TeamRole struct {
	ID uuid.UUID
	// TeamID is empty for a role every team shares.
	TeamID      *uuid.UUID
	Name        string
	Description string
	// IsSystem marks a role that came with the installation. IsLocked marks the owner's, which only ownership gives.
	IsSystem, IsLocked bool
	// Members is how many in the team hold it.
	Members     int
	Permissions []Permission
}

// Shared reports whether every team has this role, so that none of them may change it.
func (r TeamRole) Shared() bool { return r.TeamID == nil }

// Covers reports whether every one of the permissions is held. Nobody gives, changes or takes away more than this.
func (s Set) Covers(permissions []Permission) bool {
	for _, p := range permissions {
		if !s.Has(p) {
			return false
		}
	}
	return true
}

// CatalogueEntry is a permission a team role may hold, with what it means.
type CatalogueEntry struct {
	Permission Permission
	Label      string
}

// TeamRoleStore keeps team roles.
type TeamRoleStore interface {
	// TeamRoleDefinitions returns the shared team roles and the team's own, with their permissions.
	TeamRoleDefinitions(ctx context.Context, teamID uuid.UUID) ([]TeamRole, error)
	TeamCatalogue(context.Context) ([]CatalogueEntry, error)
	// InsertTeamRole and UpdateTeamRole return ErrRoleNameTaken if the team has a role of the name.
	InsertTeamRole(context.Context, TeamRole) error
	UpdateTeamRole(context.Context, TeamRole) error
	// DeleteTeamRole also drops what removed members held of it.
	DeleteTeamRole(ctx context.Context, teamID, roleID uuid.UUID) error
}

// FindTeamRole returns a role the team may use, or ErrRoleNotFound. A platform role, and another team's, are not found.
func (a *Authorizer) FindTeamRole(ctx context.Context, teamID, roleID uuid.UUID) (TeamRole, error) {
	roles, err := a.repository.TeamRoleDefinitions(ctx, teamID)
	if err != nil {
		return TeamRole{}, err
	}
	for _, role := range roles {
		if role.ID == roleID {
			return role, nil
		}
	}
	return TeamRole{}, ErrRoleNotFound
}

// TeamHolder is what changing roles needs of teams.
type TeamHolder interface {
	// Hold keeps the team's members and invitations from changing until the transaction ends.
	Hold(ctx context.Context, teamID uuid.UUID) error
	// RoleInUse reports whether a member or an open invitation has the role.
	RoleInUse(ctx context.Context, teamID, roleID uuid.UUID) (bool, error)
	// PermissionsChanged tells those who hold a role that what it may do was edited.
	PermissionsChanged(ctx context.Context, teamID uuid.UUID, role TeamRole) error
}

// Plans limits how many a team may have.
type Plans interface {
	// Room refuses one more of something to a team that has `have` of it and may have no more.
	Room(ctx context.Context, teamID uuid.UUID, what string, have int) error
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// TeamRoleService holds the rules for the roles teams make. Whatever the route allowed, each change asks again, inside
// its transaction, what the caller holds.
type TeamRoleService struct {
	TX         database.Transactor
	Store      TeamRoleStore
	Authorizer *Authorizer
	Teams      TeamHolder
	Plans      Plans
	Auditor    Auditor
}

// TeamRoleList is a team's roles and what a role may be made of.
type TeamRoleList struct {
	Roles     []TeamRole
	Catalogue []CatalogueEntry
	// Held is what the caller holds in the team, and OwnRole the role that gives it.
	Held    Set
	OwnRole uuid.UUID
}

// List returns the roles of a team.
func (s *TeamRoleService) List(ctx context.Context, teamID uuid.UUID) (TeamRoleList, error) {
	held, own, err := s.caller(ctx, teamID)
	if err != nil {
		return TeamRoleList{}, err
	}
	roles, err := s.Store.TeamRoleDefinitions(ctx, teamID)
	if err != nil {
		return TeamRoleList{}, err
	}
	catalogue, err := s.Store.TeamCatalogue(ctx)
	if err != nil {
		return TeamRoleList{}, err
	}
	return TeamRoleList{Roles: roles, Catalogue: catalogue, Held: held, OwnRole: own}, nil
}

// caller returns what the signed-in person holds in the team, and their role there.
func (s *TeamRoleService) caller(ctx context.Context, teamID uuid.UUID) (Set, uuid.UUID, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return nil, uuid.Nil, httpx.Unauthorized()
	}
	held, err := s.Authorizer.TeamPermissions(ctx, who.UserID, teamID)
	if errors.Is(err, ErrNotMember) {
		return nil, uuid.Nil, httpx.NotFound()
	}
	if err != nil {
		return nil, uuid.Nil, err
	}
	roles, err := s.Authorizer.TeamRoles(ctx, who.UserID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return NewSet(held), roles[teamID].ID, nil
}

// RoleInput is a role as someone describes it.
type RoleInput struct {
	Name        string
	Description string
	Permissions []Permission
}

// completed adds what the chosen permissions are no use without.
func completed(chosen []Permission) []Permission {
	set := NewSet(chosen)
	set[viewTeam] = struct{}{}
	for p := range NewSet(chosen) {
		switch {
		case strings.HasPrefix(string(p), "team:members."):
			set[viewMembers] = struct{}{}
			// Choosing someone's role means seeing the roles.
			if p == "team:members.member.invite" || p == "team:members.member.create" || p == "team:members.member.update" {
				set[ReadTeamRoles] = struct{}{}
			}
		case strings.HasPrefix(string(p), "team:authorization.role."):
			set[ReadTeamRoles] = struct{}{}
		}
	}
	out := make([]Permission, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// check validates input against the team's roles, leaving out the one being changed.
func (s *TeamRoleService) check(ctx context.Context, input *RoleInput, held Set, roles []TeamRole, changing uuid.UUID) error {
	catalogue, err := s.Store.TeamCatalogue(ctx)
	if err != nil {
		return err
	}
	known := make(Set, len(catalogue))
	for _, entry := range catalogue {
		known[entry.Permission] = struct{}{}
	}
	problems := map[string]string{}
	input.Name, input.Description = strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)
	if n := utf8.RuneCountInString(input.Name); n == 0 || n > 40 {
		problems["name"] = "Enter a name of at most 40 characters."
	}
	for _, role := range roles {
		if role.ID != changing && strings.EqualFold(role.Name, input.Name) {
			problems["name"] = "This team already has a role of this name."
		}
	}
	if utf8.RuneCountInString(input.Description) > 200 {
		problems["description"] = "Use at most 200 characters."
	}
	for _, p := range input.Permissions {
		switch {
		case !known.Has(p):
			problems["permissions"] = "There is no such permission."
		case p == ownership:
			problems["permissions"] = "Transferring ownership belongs to the owner alone."
		}
	}
	if len(problems) == 0 {
		input.Permissions = completed(input.Permissions)
		if !held.Covers(input.Permissions) {
			problems["permissions"] = "You can give only permissions you have yourself."
		}
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return nil
}

// change runs a change to the team's roles, with the team held still and the caller's right asked for afresh.
func (s *TeamRoleService) change(ctx context.Context, teamID uuid.UUID, needs Permission,
	work func(ctx context.Context, held Set, own uuid.UUID, roles []TeamRole) error) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Teams.Hold(ctx, teamID); err != nil {
			return err
		}
		held, own, err := s.caller(ctx, teamID)
		if err != nil {
			return err
		}
		if !held.Has(needs) {
			return httpx.Forbidden()
		}
		roles, err := s.Store.TeamRoleDefinitions(ctx, teamID)
		if err != nil {
			return err
		}
		return work(ctx, held, own, roles)
	})
}

// Create makes a role of the team's own.
func (s *TeamRoleService) Create(ctx context.Context, teamID uuid.UUID, input RoleInput) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.change(ctx, teamID, CreateTeamRole, func(ctx context.Context, held Set, _ uuid.UUID, roles []TeamRole) error {
		own := 0
		for _, role := range roles {
			if !role.Shared() {
				own++
			}
		}
		if own >= MaxTeamRoles {
			return httpx.Conflict("This team has as many roles as it can. Delete one first.")
		}
		if err := s.Plans.Room(ctx, teamID, "roles", own); err != nil {
			return err
		}
		if err := s.check(ctx, &input, held, roles, uuid.Nil); err != nil {
			return err
		}
		role := TeamRole{ID: id, TeamID: &teamID, Name: input.Name, Description: input.Description, Permissions: input.Permissions}
		if err := s.Store.InsertTeamRole(ctx, role); err != nil {
			return roleProblem(err)
		}
		return s.record(ctx, "team.role_created", teamID, role)
	})
	return id, err
}

// changeable returns the role if the caller may change or delete it.
func changeable(roles []TeamRole, roleID, own uuid.UUID, held Set) (TeamRole, error) {
	i := slices.IndexFunc(roles, func(r TeamRole) bool { return r.ID == roleID })
	if i < 0 {
		return TeamRole{}, httpx.NotFound()
	}
	role := roles[i]
	refuse := func(message string) (TeamRole, error) {
		return TeamRole{}, httpx.New(403, httpx.CodeForbidden, message)
	}
	switch {
	case role.Shared():
		return refuse("Every team shares this role, so a team cannot change it.")
	case role.ID == own:
		return refuse("You cannot change the role you hold.")
	case !held.Covers(role.Permissions):
		return refuse("This role can do more than you can, so you cannot change it.")
	}
	return role, nil
}

// Update changes a role of the team's own. Its holders have the new permissions at their next request.
func (s *TeamRoleService) Update(ctx context.Context, teamID, roleID uuid.UUID, input RoleInput) error {
	return s.change(ctx, teamID, UpdateTeamRole, func(ctx context.Context, held Set, own uuid.UUID, roles []TeamRole) error {
		role, err := changeable(roles, roleID, own, held)
		if err != nil {
			return err
		}
		if err := s.check(ctx, &input, held, roles, roleID); err != nil {
			return err
		}
		before := NewSet(role.Permissions)
		altered := len(before) != len(input.Permissions) || !before.Covers(input.Permissions)
		role.Name, role.Description, role.Permissions = input.Name, input.Description, input.Permissions
		if err := s.Store.UpdateTeamRole(ctx, role); err != nil {
			return roleProblem(err)
		}
		if err := s.record(ctx, "team.role_updated", teamID, role); err != nil {
			return err
		}
		if !altered {
			return nil
		}
		return s.Teams.PermissionsChanged(ctx, teamID, role)
	})
}

// Delete removes a role of the team's own that nobody has.
func (s *TeamRoleService) Delete(ctx context.Context, teamID, roleID uuid.UUID) error {
	return s.change(ctx, teamID, DeleteTeamRole, func(ctx context.Context, held Set, own uuid.UUID, roles []TeamRole) error {
		role, err := changeable(roles, roleID, own, held)
		if err != nil {
			return err
		}
		used, err := s.Teams.RoleInUse(ctx, teamID, roleID)
		if err != nil {
			return err
		}
		if used {
			return httpx.Conflict("Members or invitations still have this role. Give them another first.")
		}
		if err := s.Store.DeleteTeamRole(ctx, teamID, roleID); err != nil {
			return err
		}
		return s.record(ctx, "team.role_deleted", teamID, role)
	})
}

func roleProblem(err error) error {
	if errors.Is(err, ErrRoleNameTaken) {
		return httpx.InvalidField("name", "This team already has a role of this name.")
	}
	return err
}

func (s *TeamRoleService) record(ctx context.Context, action string, teamID uuid.UUID, role TeamRole) error {
	return s.Auditor.Record(ctx, audit.Entry{
		Category: audit.Team, Action: action, TargetType: "role", TargetID: &role.ID, TeamID: &teamID,
		Metadata: map[string]any{"name": role.Name, "permissions": role.Permissions},
	})
}
