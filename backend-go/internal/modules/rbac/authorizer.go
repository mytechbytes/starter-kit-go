package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"starterkit/internal/shared/principal"
)

// ErrNotMember means the caller has no active membership of the team, or the team does not exist. The two are not told
// apart, so that outsiders cannot discover teams.
var ErrNotMember = errors.New("not a member of this team")

// Role is a named set of permissions.
type Role struct {
	ID   uuid.UUID
	Name string
}

// Repository reads and assigns roles. Reads grant nothing to an account that is not active.
type Repository interface {
	PlatformPermissions(ctx context.Context, userID uuid.UUID) ([]Permission, error)
	// PlatformRole returns false if the user has none.
	PlatformRole(ctx context.Context, userID uuid.UUID) (Role, bool, error)
	IsActiveMember(ctx context.Context, userID, teamID uuid.UUID) (bool, error)
	TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]Permission, error)
	// TeamRoles maps each team of the user to their role in it.
	TeamRoles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]Role, error)
	SetPlatformRole(ctx context.Context, userID, roleID uuid.UUID, by *uuid.UUID) error
	SetTeamRole(ctx context.Context, teamID, memberID, roleID uuid.UUID, by *uuid.UUID) error
	// RoleByKey finds a built-in role.
	RoleByKey(ctx context.Context, key string) (Role, error)
	// IsLastLockedHolder locks the locked platform roles until the transaction ends, then reports whether the user
	// holds one and no other active user does.
	IsLastLockedHolder(context.Context, uuid.UUID) (bool, error)
	// TeamRoleDefinitions returns the shared team roles and the team's own, with their permissions.
	TeamRoleDefinitions(ctx context.Context, teamID uuid.UUID) ([]TeamRole, error)
	// RolePermissions returns what a role holds, whoever has it.
	RolePermissions(ctx context.Context, roleID uuid.UUID) ([]Permission, error)
	// TeamHolders returns the active members of a team who hold a permission there.
	TeamHolders(ctx context.Context, teamID uuid.UUID, permission Permission) ([]uuid.UUID, error)
	// TeamsHolding returns the teams in which a user holds a permission.
	TeamsHolding(ctx context.Context, userID uuid.UUID, permission Permission) ([]uuid.UUID, error)
}

// Authorizer answers questions about access. It keeps no copy, so a change of role applies at the next request.
type Authorizer struct {
	repository Repository
}

// NewAuthorizer returns an Authorizer.
func NewAuthorizer(repository Repository) *Authorizer { return &Authorizer{repository: repository} }

// keyOf returns the API key the request is made with, if the question is about the person it acts as.
func keyOf(ctx context.Context, userID uuid.UUID) *principal.Key {
	if who, ok := principal.From(ctx); ok && who.UserID == userID {
		return who.Key
	}
	return nil
}

// PlatformPermissions returns the platform and own permissions a user holds. A request made with an API key holds
// none: a key is for one team.
func (a *Authorizer) PlatformPermissions(ctx context.Context, userID uuid.UUID) ([]Permission, error) {
	if keyOf(ctx, userID) != nil {
		return nil, nil
	}
	return a.repository.PlatformPermissions(ctx, userID)
}

// Allowed reports whether a user holds a platform or own permission. A team permission is never answered here: it
// means nothing without saying which team.
func (a *Authorizer) Allowed(ctx context.Context, userID uuid.UUID, permission Permission) (bool, error) {
	if permission.Scope() == Team {
		return false, fmt.Errorf("%s needs a team", permission)
	}
	held, err := a.PlatformPermissions(ctx, userID)
	if err != nil {
		return false, err
	}
	return NewSet(held).Has(permission), nil
}

// TeamPermissions returns what a user may do in one team, or ErrNotMember. Platform permissions add nothing here:
// administrators act on teams through administration addresses.
func (a *Authorizer) TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]Permission, error) {
	key := keyOf(ctx, userID)
	// To a key, every other team is as unknown as to a stranger.
	if key != nil && key.TeamID != teamID {
		return nil, ErrNotMember
	}
	member, err := a.repository.IsActiveMember(ctx, userID, teamID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrNotMember
	}
	held, err := a.repository.TeamPermissions(ctx, userID, teamID)
	if err != nil || key == nil {
		return held, err
	}
	return slices.DeleteFunc(held, func(p Permission) bool { return !slices.Contains(key.Permissions, string(p)) }), nil
}

// PlatformRole returns the user's platform role, if any.
func (a *Authorizer) PlatformRole(ctx context.Context, userID uuid.UUID) (Role, bool, error) {
	return a.repository.PlatformRole(ctx, userID)
}

// TeamRoles maps each team of the user to their role in it.
func (a *Authorizer) TeamRoles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]Role, error) {
	return a.repository.TeamRoles(ctx, userID)
}

// AssignPlatformRole replaces a user's platform role. It checks no permission and writes no audit entry: it is for
// callers that do both, such as registration and administration.
func (a *Authorizer) AssignPlatformRole(ctx context.Context, userID, roleID uuid.UUID, by *uuid.UUID) error {
	return a.repository.SetPlatformRole(ctx, userID, roleID, by)
}

// AssignTeamRole replaces a member's role in a team, on the same terms as AssignPlatformRole. The database refuses a
// platform role, or another team's role.
func (a *Authorizer) AssignTeamRole(ctx context.Context, teamID, memberID, roleID uuid.UUID, by *uuid.UUID) error {
	return a.repository.SetTeamRole(ctx, teamID, memberID, roleID, by)
}

// RoleByKey finds a built-in role, for setting up an installation. Access is never decided by it.
func (a *Authorizer) RoleByKey(ctx context.Context, key string) (Role, error) {
	return a.repository.RoleByKey(ctx, key)
}

// IsLastAdministrator reports whether removing this user would leave nobody able to manage access: they hold a locked
// platform role and no other active user does. Call it in the transaction that removes them.
func (a *Authorizer) IsLastAdministrator(ctx context.Context, userID uuid.UUID) (bool, error) {
	return a.repository.IsLastLockedHolder(ctx, userID)
}

// TeamHolders returns the active members of a team who hold a permission there: those something concerns.
func (a *Authorizer) TeamHolders(ctx context.Context, teamID uuid.UUID, permission Permission) ([]uuid.UUID, error) {
	return a.repository.TeamHolders(ctx, teamID, permission)
}

// RolePermissions returns what a role holds, whether or not those who have it can use it now.
func (a *Authorizer) RolePermissions(ctx context.Context, roleID uuid.UUID) ([]Permission, error) {
	return a.repository.RolePermissions(ctx, roleID)
}

// HeldBy returns what a user's platform role holds, whether or not the account can use it now: what someone is
// trusted with, and so what it takes to act on their account.
func (a *Authorizer) HeldBy(ctx context.Context, userID uuid.UUID) ([]Permission, error) {
	role, found, err := a.repository.PlatformRole(ctx, userID)
	if err != nil || !found {
		return nil, err
	}
	return a.repository.RolePermissions(ctx, role.ID)
}

// TeamsHolding returns the teams in which a user may do something, by the rules of TeamPermissions.
func (a *Authorizer) TeamsHolding(ctx context.Context, userID uuid.UUID, permission Permission) ([]uuid.UUID, error) {
	key := keyOf(ctx, userID)
	if key != nil && !slices.Contains(key.Permissions, string(permission)) {
		return nil, nil
	}
	teams, err := a.repository.TeamsHolding(ctx, userID, permission)
	if err != nil || key == nil {
		return teams, err
	}
	return slices.DeleteFunc(teams, func(id uuid.UUID) bool { return id != key.TeamID }), nil
}
