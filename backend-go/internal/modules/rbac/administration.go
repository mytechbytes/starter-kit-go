package rbac

// The roles of the installation as administrators manage them: platform roles, and the team roles every team shares.
// A team's own roles are the team's business (teamroles.go).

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

// What guards the administration of roles.
const (
	CreateRoles     Permission = "platform:authorization.role.create"
	ReadRoles       Permission = "platform:authorization.role.read"
	UpdateRoles     Permission = "platform:authorization.role.update"
	DeleteRoles     Permission = "platform:authorization.role.delete"
	ReadPermissions Permission = "platform:authorization.permission.read"
)

// Definition is a role of the installation.
type Definition struct {
	ID          uuid.UUID
	Name        string
	Description string
	// Scope is Platform for a role users hold, Team for one every team shares.
	Scope Scope
	// IsSystem marks a role that came with the installation: it keeps its name and cannot be deleted. IsLocked marks one
	// whose permissions cannot change either, so that someone can always manage access.
	IsSystem, IsLocked bool
	// Holders is how many users, or for a team role memberships, have it.
	Holders     int
	Permissions []Permission
}

// DefinitionStore keeps the installation's roles.
type DefinitionStore interface {
	// SharedRoles returns the platform roles and the shared team roles, with their permissions.
	SharedRoles(context.Context) ([]Definition, error)
	// Labelled returns every permission with what it means.
	Labelled(context.Context) ([]CatalogueEntry, error)
	// HoldAccess makes changes to roles and to who holds them wait for each other until the transaction ends.
	HoldAccess(context.Context) error
	// InsertRole and RenameRole return ErrRoleNameTaken.
	InsertRole(context.Context, Definition) error
	RenameRole(context.Context, Definition) error
	ReplacePermissions(context.Context, Definition) error
	// AnnounceRole notes that a role's holders are to be told its permissions were changed by editor.
	AnnounceRole(ctx context.Context, roleID, editor uuid.UUID) error
	// RoleHeld reports whether a user, a member or an open invitation has the role.
	RoleHeld(context.Context, uuid.UUID) (bool, error)
	// DeleteRole also drops what removed members and deleted users held of it.
	DeleteRole(context.Context, uuid.UUID) error
}

// RoleDefaults names the roles the installation's settings point at.
type RoleDefaults interface {
	ReferencedRoles(context.Context) ([]uuid.UUID, error)
	// DefaultPlatformRole is the role everyone who joins gets.
	DefaultPlatformRole(context.Context) (uuid.UUID, error)
}

// RoleAdmin holds the rules for the installation's roles. Whatever the route allowed, each change asks again, inside
// its transaction, what the caller holds: nobody puts into a platform role, or takes out of one, what they lack.
type RoleAdmin struct {
	TX         database.Transactor
	Store      DefinitionStore
	Authorizer *Authorizer
	Defaults   RoleDefaults
	Auditor    Auditor
}

// List returns the installation's roles.
func (s *RoleAdmin) List(ctx context.Context) ([]Definition, error) { return s.Store.SharedRoles(ctx) }

// Find returns one of the installation's roles. A team's own role is not one.
func (s *RoleAdmin) Find(ctx context.Context, id uuid.UUID) (Definition, error) {
	roles, err := s.Store.SharedRoles(ctx)
	if err != nil {
		return Definition{}, err
	}
	i := slices.IndexFunc(roles, func(r Definition) bool { return r.ID == id })
	if i < 0 {
		return Definition{}, httpx.NotFound()
	}
	return roles[i], nil
}

// Catalogue returns every permission with what it means.
func (s *RoleAdmin) Catalogue(ctx context.Context) ([]CatalogueEntry, error) {
	return s.Store.Labelled(ctx)
}

type editor struct {
	id   uuid.UUID
	held Set
	// role is the platform role the caller holds.
	role uuid.UUID
}

// change runs a change to the installation's roles, one at a time, with the caller's right asked for afresh.
func (s *RoleAdmin) change(ctx context.Context, needs Permission, work func(context.Context, editor) error) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.HoldAccess(ctx); err != nil {
			return err
		}
		held, err := s.Authorizer.PlatformPermissions(ctx, who.UserID)
		if err != nil {
			return err
		}
		e := editor{id: who.UserID, held: NewSet(held)}
		if !e.held.Has(needs) {
			return httpx.Forbidden()
		}
		own, _, err := s.Authorizer.PlatformRole(ctx, who.UserID)
		if err != nil {
			return err
		}
		e.role = own.ID
		return work(ctx, e)
	})
}

func refused(message string) error { return httpx.New(403, httpx.CodeForbidden, message) }

// within refuses to touch a platform role that can do more than the caller.
func (e editor) within(role Definition) error {
	if role.Scope == Platform && !e.held.Reaches(role.Permissions) {
		return refused("This role can do more than you can, so you cannot change it.")
	}
	return nil
}

func checkWords(name, description *string, problems map[string]string) {
	*name, *description = strings.TrimSpace(*name), strings.TrimSpace(*description)
	if n := utf8.RuneCountInString(*name); n == 0 || n > 40 {
		problems["name"] = "Enter a name of at most 40 characters."
	}
	if utf8.RuneCountInString(*description) > 200 {
		problems["description"] = "Use at most 200 characters."
	}
}

// chosen checks the permissions asked for against the role's scope and returns those it will hold.
func (s *RoleAdmin) chosen(ctx context.Context, e editor, scope Scope, wanted []Permission) ([]Permission, error) {
	catalogue, err := s.Store.Labelled(ctx)
	if err != nil {
		return nil, err
	}
	known := make(Set, len(catalogue))
	for _, entry := range catalogue {
		known[entry.Permission] = struct{}{}
	}
	for _, p := range wanted {
		switch {
		case !known.Has(p):
			return nil, httpx.InvalidField("permissions", "There is no such permission.")
		case (scope == Team) != (p.Scope() == Team):
			return nil, httpx.InvalidField("permissions", "A "+string(scope)+" role cannot hold "+string(p)+".")
		case p == ownership:
			return nil, httpx.InvalidField("permissions", "Transferring ownership belongs to the owner alone.")
		}
	}
	if scope == Team {
		if len(wanted) == 0 {
			return completed(nil), nil
		}
		return completed(wanted), nil
	}
	out := slices.Clone(wanted)
	slices.Sort(out)
	out = slices.Compact(out)
	if !e.held.Reaches(out) {
		return nil, httpx.InvalidField("permissions", "You can give only permissions you have yourself.")
	}
	return out, nil
}

// RoleDraft is a new role as someone describes it.
type RoleDraft struct {
	Scope       Scope
	Name        string
	Description string
	Permissions []Permission
}

func nameTaken(err error) error {
	if errors.Is(err, ErrRoleNameTaken) {
		return httpx.InvalidField("name", "A role of this name exists.")
	}
	return err
}

// Create makes a role of the installation.
func (s *RoleAdmin) Create(ctx context.Context, draft RoleDraft) (uuid.UUID, error) {
	problems := map[string]string{}
	checkWords(&draft.Name, &draft.Description, problems)
	if draft.Scope != Platform && draft.Scope != Team {
		problems["scope"] = "Choose platform or team."
	}
	if len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.change(ctx, CreateRoles, func(ctx context.Context, e editor) error {
		permissions, err := s.chosen(ctx, e, draft.Scope, draft.Permissions)
		if err != nil {
			return err
		}
		role := Definition{ID: id, Name: draft.Name, Description: draft.Description, Scope: draft.Scope, Permissions: permissions}
		if err := s.Store.InsertRole(ctx, role); err != nil {
			return nameTaken(err)
		}
		return s.record(ctx, "role.created", role)
	})
	return id, err
}

// Rename changes a role's name and description. A built-in role keeps its name.
func (s *RoleAdmin) Rename(ctx context.Context, id uuid.UUID, name, description string) error {
	problems := map[string]string{}
	checkWords(&name, &description, problems)
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return s.change(ctx, UpdateRoles, func(ctx context.Context, e editor) error {
		role, err := s.Find(ctx, id)
		if err != nil {
			return err
		}
		if err := e.within(role); err != nil {
			return err
		}
		if role.IsSystem && name != role.Name {
			return httpx.InvalidField("name", "A built-in role keeps its name.")
		}
		role.Name, role.Description = name, description
		if err := s.Store.RenameRole(ctx, role); err != nil {
			return nameTaken(err)
		}
		return s.record(ctx, "role.updated", role)
	})
}

// SetPermissions replaces what a role may do. Those who hold it have the new permissions at their next request.
func (s *RoleAdmin) SetPermissions(ctx context.Context, id uuid.UUID, wanted []Permission) error {
	return s.change(ctx, UpdateRoles, func(ctx context.Context, e editor) error {
		role, err := s.Find(ctx, id)
		if err != nil {
			return err
		}
		switch {
		case role.IsLocked:
			return refused("The permissions of this role are fixed.")
		case role.ID == e.role:
			return refused("You cannot change the role you hold.")
		}
		if err := e.within(role); err != nil {
			return err
		}
		before := role.Permissions
		if role.Permissions, err = s.chosen(ctx, e, role.Scope, wanted); err != nil {
			return err
		}
		joining, err := s.Defaults.DefaultPlatformRole(ctx)
		if err != nil {
			return err
		}
		if role.ID == joining && slices.ContainsFunc(role.Permissions, func(p Permission) bool { return p.Scope() == Platform }) {
			return httpx.InvalidField("permissions", "Everyone who joins gets this role, so it cannot hold any platform permission.")
		}
		if err := s.Store.ReplacePermissions(ctx, role); err != nil {
			return err
		}
		now, was := NewSet(role.Permissions), NewSet(before)
		var added, removed []Permission
		for _, p := range role.Permissions {
			if !was.Has(p) {
				added = append(added, p)
			}
		}
		for _, p := range before {
			if !now.Has(p) {
				removed = append(removed, p)
			}
		}
		if len(added)+len(removed) > 0 {
			if err := s.Store.AnnounceRole(ctx, role.ID, e.id); err != nil {
				return err
			}
		}
		return s.Auditor.Record(ctx, audit.Entry{
			Category: audit.Admin, Action: "role.permissions_changed", TargetType: "role", TargetID: &role.ID,
			Metadata: map[string]any{"name": role.Name, "added": added, "removed": removed},
		})
	})
}

// Delete removes a role that came with nothing, is held by nobody and is chosen in no setting.
func (s *RoleAdmin) Delete(ctx context.Context, id uuid.UUID) error {
	return s.change(ctx, DeleteRoles, func(ctx context.Context, e editor) error {
		role, err := s.Find(ctx, id)
		if err != nil {
			return err
		}
		if role.IsSystem {
			return refused("A built-in role cannot be deleted.")
		}
		if err := e.within(role); err != nil {
			return err
		}
		chosen, err := s.Defaults.ReferencedRoles(ctx)
		if err != nil {
			return err
		}
		if slices.Contains(chosen, id) {
			return httpx.Conflict("The platform settings give this role to people. Choose another there first.")
		}
		held, err := s.Store.RoleHeld(ctx, id)
		if err != nil {
			return err
		}
		if held {
			return httpx.Conflict("People still have this role. Give them another first.")
		}
		if err := s.Store.DeleteRole(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, "role.deleted", role)
	})
}

func (s *RoleAdmin) record(ctx context.Context, action string, role Definition) error {
	return s.Auditor.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: action, TargetType: "role", TargetID: &role.ID,
		Metadata: map[string]any{"name": role.Name, "scope": role.Scope, "permissions": role.Permissions},
	})
}
