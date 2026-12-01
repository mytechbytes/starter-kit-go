package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
)

// Repository reads roles from PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// PlatformPermissions implements rbac.Repository.
func (r *Repository) PlatformPermissions(ctx context.Context, userID uuid.UUID) ([]rbac.Permission, error) {
	rows, err := r.queries(ctx).ListPlatformPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]rbac.Permission, len(rows))
	for i, p := range rows {
		out[i] = rbac.NewPermission(rbac.Scope(p.Scope), p.Module, p.Resource, p.Action)
	}
	return out, nil
}

// TeamPermissions implements rbac.Repository.
func (r *Repository) TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]rbac.Permission, error) {
	rows, err := r.queries(ctx).ListTeamPermissions(ctx, ListTeamPermissionsParams{UserID: userID, TeamID: teamID})
	if err != nil {
		return nil, err
	}
	out := make([]rbac.Permission, len(rows))
	for i, p := range rows {
		out[i] = rbac.NewPermission(rbac.Scope(p.Scope), p.Module, p.Resource, p.Action)
	}
	return out, nil
}

// Catalogue returns every permission that exists.
func (r *Repository) Catalogue(ctx context.Context) ([]rbac.Permission, error) {
	rows, err := r.queries(ctx).ListAllPermissions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]rbac.Permission, len(rows))
	for i, p := range rows {
		out[i] = rbac.NewPermission(rbac.Scope(p.Scope), p.Module, p.Resource, p.Action)
	}
	return out, nil
}

// PlatformRole implements rbac.Repository.
func (r *Repository) PlatformRole(ctx context.Context, userID uuid.UUID) (rbac.Role, bool, error) {
	row, err := r.queries(ctx).GetPlatformRole(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return rbac.Role{}, false, nil
	}
	if err != nil {
		return rbac.Role{}, false, err
	}
	return rbac.Role{ID: row.ID, Name: row.Name}, true, nil
}

// IsActiveMember implements rbac.Repository.
func (r *Repository) IsActiveMember(ctx context.Context, userID, teamID uuid.UUID) (bool, error) {
	return r.queries(ctx).IsActiveMember(ctx, IsActiveMemberParams{UserID: userID, TeamID: teamID})
}

// TeamRoles implements rbac.Repository.
func (r *Repository) TeamRoles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]rbac.Role, error) {
	rows, err := r.queries(ctx).ListMemberRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]rbac.Role, len(rows))
	for _, row := range rows {
		out[row.TeamID] = rbac.Role{ID: row.RoleID, Name: row.Name}
	}
	return out, nil
}

// SetPlatformRole implements rbac.Repository.
func (r *Repository) SetPlatformRole(ctx context.Context, userID, roleID uuid.UUID, by *uuid.UUID) error {
	return r.queries(ctx).SetPlatformRole(ctx, SetPlatformRoleParams{UserID: userID, RoleID: roleID, AssignedBy: by})
}

// SetTeamRole implements rbac.Repository.
func (r *Repository) SetTeamRole(ctx context.Context, teamID, memberID, roleID uuid.UUID, by *uuid.UUID) error {
	return r.queries(ctx).SetTeamRole(ctx, SetTeamRoleParams{MemberID: memberID, TeamID: teamID, RoleID: roleID, AssignedBy: by})
}

// RoleByKey implements rbac.Repository.
func (r *Repository) RoleByKey(ctx context.Context, key string) (rbac.Role, error) {
	row, err := r.queries(ctx).FindRoleByKey(ctx, key)
	if err != nil {
		return rbac.Role{}, fmt.Errorf("role %q: %w", key, err)
	}
	return rbac.Role{ID: row.ID, Name: row.Name}, nil
}

// IsLastLockedHolder implements rbac.Repository.
func (r *Repository) IsLastLockedHolder(ctx context.Context, userID uuid.UUID) (bool, error) {
	if _, err := r.queries(ctx).LockLockedRoles(ctx); err != nil {
		return false, err
	}
	last, err := r.queries(ctx).IsLastLockedHolder(ctx, userID)
	if err != nil {
		return false, err
	}
	return last, nil
}

// TeamRoleDefinitions implements rbac.Repository and rbac.TeamRoleStore.
func (r *Repository) TeamRoleDefinitions(ctx context.Context, teamID uuid.UUID) ([]rbac.TeamRole, error) {
	rows, err := r.queries(ctx).ListTeamRoleDefinitions(ctx, teamID)
	if err != nil {
		return nil, err
	}
	granted, err := r.queries(ctx).ListTeamRolePermissions(ctx, teamID)
	if err != nil {
		return nil, err
	}
	permissions := make(map[uuid.UUID][]rbac.Permission, len(rows))
	for _, p := range granted {
		permissions[p.RoleID] = append(permissions[p.RoleID], rbac.NewPermission(rbac.Scope(p.Scope), p.Module, p.Resource, p.Action))
	}
	out := make([]rbac.TeamRole, len(rows))
	for i, row := range rows {
		out[i] = rbac.TeamRole{
			ID: row.ID, TeamID: row.TeamID, Name: row.Name, Description: row.Description, IsSystem: row.IsSystem,
			IsLocked: row.IsLocked, Members: int(row.Members), Permissions: permissions[row.ID],
		}
	}
	return out, nil
}

// TeamCatalogue implements rbac.TeamRoleStore.
func (r *Repository) TeamCatalogue(ctx context.Context) ([]rbac.CatalogueEntry, error) {
	rows, err := r.queries(ctx).ListTeamCatalogue(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]rbac.CatalogueEntry, len(rows))
	for i, row := range rows {
		out[i] = rbac.CatalogueEntry{Permission: rbac.NewPermission(rbac.Scope(row.Scope), row.Module, row.Resource, row.Action), Label: row.Label}
	}
	return out, nil
}

// InsertTeamRole implements rbac.TeamRoleStore.
func (r *Repository) InsertTeamRole(ctx context.Context, role rbac.TeamRole) error {
	err := r.queries(ctx).InsertTeamRole(ctx, InsertTeamRoleParams{
		ID: role.ID, Name: role.Name, Description: role.Description, TeamID: *role.TeamID,
	})
	if database.IsUniqueViolation(err, "roles_name_key") {
		return rbac.ErrRoleNameTaken
	}
	if err != nil {
		return err
	}
	return r.grant(ctx, role)
}

// UpdateTeamRole implements rbac.TeamRoleStore.
func (r *Repository) UpdateTeamRole(ctx context.Context, role rbac.TeamRole) error {
	err := r.queries(ctx).UpdateTeamRole(ctx, UpdateTeamRoleParams{
		ID: role.ID, Name: role.Name, Description: role.Description, TeamID: *role.TeamID,
	})
	if database.IsUniqueViolation(err, "roles_name_key") {
		return rbac.ErrRoleNameTaken
	}
	if err != nil {
		return err
	}
	if err := r.queries(ctx).ClearRolePermissions(ctx, role.ID); err != nil {
		return err
	}
	return r.grant(ctx, role)
}

func (r *Repository) grant(ctx context.Context, role rbac.TeamRole) error {
	for _, p := range role.Permissions {
		scope, rest, _ := strings.Cut(string(p), ":")
		parts := strings.Split(rest, ".")
		if scope != string(rbac.Team) || len(parts) != 3 {
			return fmt.Errorf("a team role cannot hold %q", p)
		}
		granted, err := r.queries(ctx).GrantTeamPermission(ctx, GrantTeamPermissionParams{
			RoleID: role.ID, Module: parts[0], Resource: parts[1], Action: parts[2],
		})
		if err != nil {
			return err
		}
		if granted != 1 {
			return fmt.Errorf("there is no permission %q", p)
		}
	}
	return nil
}

// DeleteTeamRole implements rbac.TeamRoleStore.
func (r *Repository) DeleteTeamRole(ctx context.Context, teamID, roleID uuid.UUID) error {
	if err := r.queries(ctx).ForgetRemovedHolders(ctx, ForgetRemovedHoldersParams{TeamID: teamID, RoleID: roleID}); err != nil {
		return err
	}
	return r.queries(ctx).DeleteTeamRole(ctx, DeleteTeamRoleParams{ID: roleID, TeamID: teamID})
}

// TeamHolders implements rbac.Repository.
func (r *Repository) TeamHolders(ctx context.Context, teamID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error) {
	_, rest, _ := strings.Cut(string(permission), ":")
	parts := strings.Split(rest, ".")
	if permission.Scope() != rbac.Team || len(parts) != 3 {
		return nil, fmt.Errorf("%q is not a team permission", permission)
	}
	return r.queries(ctx).ListTeamHolders(ctx, ListTeamHoldersParams{TeamID: teamID, Module: parts[0], Resource: parts[1], Action: parts[2]})
}

// TeamsHolding implements rbac.Repository.
func (r *Repository) TeamsHolding(ctx context.Context, userID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error) {
	_, rest, _ := strings.Cut(string(permission), ":")
	parts := strings.Split(rest, ".")
	if permission.Scope() != rbac.Team || len(parts) != 3 {
		return nil, fmt.Errorf("%q is not a team permission", permission)
	}
	return r.queries(ctx).ListTeamsHolding(ctx, ListTeamsHoldingParams{UserID: userID, Module: parts[0], Resource: parts[1], Action: parts[2]})
}

// RolePermissions implements rbac.Repository.
func (r *Repository) RolePermissions(ctx context.Context, roleID uuid.UUID) ([]rbac.Permission, error) {
	rows, err := r.queries(ctx).ListRolePermissions(ctx, roleID)
	if err != nil {
		return nil, err
	}
	out := make([]rbac.Permission, len(rows))
	for i, row := range rows {
		out[i] = rbac.NewPermission(rbac.Scope(row.Scope), row.Module, row.Resource, row.Action)
	}
	return out, nil
}

// SharedRoles implements rbac.DefinitionStore.
func (r *Repository) SharedRoles(ctx context.Context) ([]rbac.Definition, error) {
	rows, err := r.queries(ctx).ListSharedRoles(ctx)
	if err != nil {
		return nil, err
	}
	granted, err := r.queries(ctx).ListSharedRolePermissions(ctx)
	if err != nil {
		return nil, err
	}
	held := map[uuid.UUID][]rbac.Permission{}
	for _, g := range granted {
		held[g.RoleID] = append(held[g.RoleID], rbac.NewPermission(rbac.Scope(g.Scope), g.Module, g.Resource, g.Action))
	}
	out := make([]rbac.Definition, len(rows))
	for i, row := range rows {
		out[i] = rbac.Definition{
			ID: row.ID, Name: row.Name, Description: row.Description, Scope: rbac.Scope(row.Scope), IsSystem: row.IsSystem,
			IsLocked: row.IsLocked, Holders: int(row.Holders), Permissions: held[row.ID],
		}
	}
	return out, nil
}

// Labelled implements rbac.DefinitionStore.
func (r *Repository) Labelled(ctx context.Context) ([]rbac.CatalogueEntry, error) {
	rows, err := r.queries(ctx).ListCatalogue(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]rbac.CatalogueEntry, len(rows))
	for i, row := range rows {
		out[i] = rbac.CatalogueEntry{Permission: rbac.NewPermission(rbac.Scope(row.Scope), row.Module, row.Resource, row.Action), Label: row.Label}
	}
	return out, nil
}

// HoldAccess implements rbac.DefinitionStore: the lock that keeps the last administrator also keeps roles.
func (r *Repository) HoldAccess(ctx context.Context) error {
	_, err := r.queries(ctx).LockLockedRoles(ctx)
	return err
}

// InsertRole implements rbac.DefinitionStore.
func (r *Repository) InsertRole(ctx context.Context, role rbac.Definition) error {
	err := r.queries(ctx).InsertSharedRole(ctx, InsertSharedRoleParams{
		ID: role.ID, Name: role.Name, Description: role.Description, Scope: string(role.Scope),
	})
	if database.IsUniqueViolation(err, "roles_name_key") {
		return rbac.ErrRoleNameTaken
	}
	if err != nil {
		return err
	}
	return r.grantAll(ctx, role)
}

// RenameRole implements rbac.DefinitionStore.
func (r *Repository) RenameRole(ctx context.Context, role rbac.Definition) error {
	err := r.queries(ctx).RenameSharedRole(ctx, RenameSharedRoleParams{ID: role.ID, Name: role.Name, Description: role.Description})
	if database.IsUniqueViolation(err, "roles_name_key") {
		return rbac.ErrRoleNameTaken
	}
	return err
}

// ReplacePermissions implements rbac.DefinitionStore.
func (r *Repository) ReplacePermissions(ctx context.Context, role rbac.Definition) error {
	if err := r.queries(ctx).ClearRolePermissions(ctx, role.ID); err != nil {
		return err
	}
	return r.grantAll(ctx, role)
}

func (r *Repository) grantAll(ctx context.Context, role rbac.Definition) error {
	for _, p := range role.Permissions {
		_, rest, _ := strings.Cut(string(p), ":")
		parts := strings.Split(rest, ".")
		if len(parts) != 3 {
			return fmt.Errorf("%q is not a permission", p)
		}
		if err := r.queries(ctx).GrantPermission(ctx, GrantPermissionParams{
			RoleID: role.ID, RoleScope: string(role.Scope), Scope: string(p.Scope()), Module: parts[0], Resource: parts[1], Action: parts[2],
		}); err != nil {
			return err
		}
	}
	return nil
}

// AnnounceRole implements rbac.DefinitionStore.
func (r *Repository) AnnounceRole(ctx context.Context, roleID, editor uuid.UUID) error {
	return r.queries(ctx).AnnounceRole(ctx, AnnounceRoleParams{RoleID: roleID, EditorID: &editor})
}

// ClaimAnnouncement returns the oldest role still to be announced, held until the transaction ends.
func (r *Repository) ClaimAnnouncement(ctx context.Context) (rbac.Announcement, bool, error) {
	row, err := r.queries(ctx).ClaimAnnouncement(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return rbac.Announcement{}, false, nil
	}
	if err != nil {
		return rbac.Announcement{}, false, err
	}
	return rbac.Announcement{RoleID: row.RoleID, Name: row.Name, Scope: rbac.Scope(row.Scope), Editor: row.EditorID, After: row.AfterID}, true, nil
}

// RoleHolders returns the next holders to tell, only those who can use what they hold.
func (r *Repository) RoleHolders(ctx context.Context, a rbac.Announcement, limit int) ([]rbac.Holder, error) {
	var holders []rbac.Holder
	if a.Scope == rbac.Platform {
		ids, err := r.queries(ctx).ListPlatformHolders(ctx, ListPlatformHoldersParams{RoleID: a.RoleID, AfterID: a.After, PageSize: int32(limit)})
		for _, id := range ids {
			holders = append(holders, rbac.Holder{Cursor: id, UserID: id})
		}
		return holders, err
	}
	rows, err := r.queries(ctx).ListSharedRoleHolders(ctx, ListSharedRoleHoldersParams{RoleID: a.RoleID, AfterID: a.After, PageSize: int32(limit)})
	for _, row := range rows {
		holders = append(holders, rbac.Holder{Cursor: row.MemberID, UserID: row.UserID, TeamID: &row.TeamID, TeamName: row.TeamName})
	}
	return holders, err
}

// Told notes where telling a role's holders has got to.
func (r *Repository) Told(ctx context.Context, roleID, after uuid.UUID) error {
	return r.queries(ctx).AdvanceAnnouncement(ctx, AdvanceAnnouncementParams{RoleID: roleID, AfterID: after})
}

// Announced forgets a role whose holders have all been told.
func (r *Repository) Announced(ctx context.Context, roleID uuid.UUID) error {
	return r.queries(ctx).DeleteAnnouncement(ctx, roleID)
}

// RoleHeld implements rbac.DefinitionStore.
func (r *Repository) RoleHeld(ctx context.Context, roleID uuid.UUID) (bool, error) {
	return r.queries(ctx).IsRoleHeld(ctx, roleID)
}

// DeleteRole implements rbac.DefinitionStore.
func (r *Repository) DeleteRole(ctx context.Context, roleID uuid.UUID) error {
	if err := r.queries(ctx).ForgetUserHolders(ctx, roleID); err != nil {
		return err
	}
	if err := r.queries(ctx).ForgetMemberHolders(ctx, roleID); err != nil {
		return err
	}
	return r.queries(ctx).DeleteSharedRole(ctx, roleID)
}
