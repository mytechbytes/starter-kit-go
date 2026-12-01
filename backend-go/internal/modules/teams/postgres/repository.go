package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/teams"
	"starterkit/internal/platform/database"
)

// Repository stores teams in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// absent turns "no row" into teams.ErrNotFound.
func absent(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return teams.ErrNotFound
	}
	return err
}

// SlugExists implements teams.Repository.
func (r *Repository) SlugExists(ctx context.Context, slug string) (bool, error) {
	return r.queries(ctx).SlugExists(ctx, slug)
}

// InsertTeam implements teams.Repository.
func (r *Repository) InsertTeam(ctx context.Context, t teams.Team) error {
	err := r.queries(ctx).CreateTeam(ctx, CreateTeamParams{
		ID: t.ID, Name: t.Name, Slug: t.Slug, Description: t.Description, OwnerUserID: t.OwnerID, IsPersonal: t.IsPersonal,
	})
	switch {
	case database.IsUniqueViolation(err, "teams_slug_key"):
		return teams.ErrSlugTaken
	case database.IsUniqueViolation(err, "teams_one_personal_per_owner_key"):
		return teams.ErrPersonalTaken
	}
	return err
}

// FindByOwnerAndName implements teams.Repository.
func (r *Repository) FindByOwnerAndName(ctx context.Context, ownerID uuid.UUID, name string) (teams.Team, error) {
	row, err := r.queries(ctx).FindTeamByOwnerAndName(ctx, FindTeamByOwnerAndNameParams{OwnerUserID: ownerID, Name: name})
	if err != nil {
		return teams.Team{}, absent(err)
	}
	return teams.Team{ID: row.ID, Name: row.Name, Slug: row.Slug, Description: row.Description, OwnerID: row.OwnerUserID, IsPersonal: row.IsPersonal}, nil
}

func team(row GetTeamRow) (teams.Team, error) {
	t := teams.Team{
		ID: row.ID, Name: row.Name, Slug: row.Slug, Description: row.Description, OwnerID: row.OwnerUserID,
		IsPersonal: row.IsPersonal, LogoID: row.LogoFileID, ArchivedAt: row.ArchivedAt, CreatedAt: row.CreatedAt,
	}
	if err := json.Unmarshal(row.Settings, &t.Settings); err != nil {
		return teams.Team{}, fmt.Errorf("settings of team %s: %w", row.ID, err)
	}
	return t, nil
}

// Get implements teams.Repository.
func (r *Repository) Get(ctx context.Context, id uuid.UUID) (teams.Team, error) {
	row, err := r.queries(ctx).GetTeam(ctx, id)
	if err != nil {
		return teams.Team{}, absent(err)
	}
	return team(row)
}

// Lock implements teams.Repository.
func (r *Repository) Lock(ctx context.Context, id uuid.UUID) (teams.Team, error) {
	row, err := r.queries(ctx).LockTeam(ctx, id)
	if err != nil {
		return teams.Team{}, absent(err)
	}
	return team(GetTeamRow(row))
}

// Update implements teams.Repository.
func (r *Repository) Update(ctx context.Context, t teams.Team) error {
	settings, err := json.Marshal(t.Settings)
	if err != nil {
		return err
	}
	return r.queries(ctx).UpdateTeam(ctx, UpdateTeamParams{ID: t.ID, Name: t.Name, Description: t.Description, Settings: settings})
}

// SetArchived implements teams.Repository.
func (r *Repository) SetArchived(ctx context.Context, teamID uuid.UUID, archived bool) error {
	return r.queries(ctx).SetTeamArchived(ctx, SetTeamArchivedParams{ID: teamID, Archived: archived})
}

// SetOwner implements teams.Repository.
func (r *Repository) SetOwner(ctx context.Context, teamID, userID uuid.UUID) error {
	return r.queries(ctx).SetTeamOwner(ctx, SetTeamOwnerParams{ID: teamID, OwnerUserID: userID})
}

// SetLogo implements teams.Repository.
func (r *Repository) SetLogo(ctx context.Context, teamID uuid.UUID, file *uuid.UUID) error {
	return r.queries(ctx).SetTeamLogo(ctx, SetTeamLogoParams{ID: teamID, LogoFileID: file})
}

// Delete implements teams.Repository.
func (r *Repository) Delete(ctx context.Context, teamID uuid.UUID) error {
	return r.queries(ctx).DeleteTeam(ctx, teamID)
}

// LockDeleted implements teams.Repository.
func (r *Repository) LockDeleted(ctx context.Context, id uuid.UUID) (teams.Team, error) {
	row, err := r.queries(ctx).LockDeletedTeam(ctx, id)
	if err != nil {
		return teams.Team{}, absent(err)
	}
	return team(GetTeamRow(row))
}

// Undelete implements teams.Repository.
func (r *Repository) Undelete(ctx context.Context, teamID uuid.UUID, slug string) error {
	return r.queries(ctx).UndeleteTeam(ctx, UndeleteTeamParams{ID: teamID, Slug: slug})
}

// MembersWithoutRole implements teams.Repository.
func (r *Repository) MembersWithoutRole(ctx context.Context, teamID uuid.UUID) ([]uuid.UUID, error) {
	return r.queries(ctx).MembersWithoutRole(ctx, teamID)
}

// InsertMember implements teams.Repository.
func (r *Repository) InsertMember(ctx context.Context, id, teamID, userID uuid.UUID, addedBy *uuid.UUID) error {
	err := r.queries(ctx).CreateMember(ctx, CreateMemberParams{ID: id, TeamID: teamID, UserID: userID, AddedBy: addedBy})
	if database.IsUniqueViolation(err, "team_members_team_user_key") {
		return teams.ErrAlreadyMember
	}
	return err
}

func member(row GetMemberRow) teams.Member {
	return teams.Member{
		ID: row.ID, TeamID: row.TeamID, UserID: row.UserID, Status: teams.MemberStatus(row.Status), JoinedAt: row.JoinedAt,
		RoleID: row.RoleID,
	}
}

// Member implements teams.Repository.
func (r *Repository) Member(ctx context.Context, teamID, memberID uuid.UUID) (teams.Member, error) {
	row, err := r.queries(ctx).GetMember(ctx, GetMemberParams{ID: memberID, TeamID: teamID})
	if err != nil {
		return teams.Member{}, absent(err)
	}
	return member(row), nil
}

// MemberOfUser implements teams.Repository.
func (r *Repository) MemberOfUser(ctx context.Context, teamID, userID uuid.UUID) (teams.Member, error) {
	row, err := r.queries(ctx).GetMemberOfUser(ctx, GetMemberOfUserParams{TeamID: teamID, UserID: userID})
	if err != nil {
		return teams.Member{}, absent(err)
	}
	return member(GetMemberRow(row)), nil
}

// SetMemberStatus implements teams.Repository.
func (r *Repository) SetMemberStatus(ctx context.Context, memberID uuid.UUID, status teams.MemberStatus) error {
	return r.queries(ctx).SetMemberStatus(ctx, SetMemberStatusParams{ID: memberID, Status: string(status)})
}

// Rejoin implements teams.Repository.
func (r *Repository) Rejoin(ctx context.Context, memberID uuid.UUID, addedBy *uuid.UUID) error {
	return r.queries(ctx).RejoinMember(ctx, RejoinMemberParams{ID: memberID, AddedBy: addedBy})
}

// ListActiveMemberships implements teams.Repository.
func (r *Repository) ListActiveMemberships(ctx context.Context, userID uuid.UUID) ([]teams.Membership, error) {
	rows, err := r.queries(ctx).ListActiveMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]teams.Membership, len(rows))
	for i, row := range rows {
		out[i] = teams.Membership{
			MemberID: row.MemberID, TeamID: row.TeamID, Name: row.Name, Slug: row.Slug, IsPersonal: row.IsPersonal,
			LogoID: row.LogoFileID, ArchivedAt: row.ArchivedAt, JoinedAt: row.JoinedAt,
		}
	}
	return out, nil
}

// MembershipExists implements teams.Repository.
func (r *Repository) MembershipExists(ctx context.Context, teamID, userID uuid.UUID) (bool, error) {
	return r.queries(ctx).MembershipExists(ctx, MembershipExistsParams{TeamID: teamID, UserID: userID})
}

// LockOwned implements teams.Repository.
func (r *Repository) LockOwned(ctx context.Context, userID uuid.UUID) ([]teams.Team, error) {
	rows, err := r.queries(ctx).LockOwnedTeams(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]teams.Team, len(rows))
	for i, row := range rows {
		out[i] = teams.Team{ID: row.ID, Name: row.Name, OwnerID: userID, LogoID: row.LogoFileID}
	}
	return out, nil
}

// HasOtherMembers implements teams.Repository.
func (r *Repository) HasOtherMembers(ctx context.Context, teamID, userID uuid.UUID) (bool, error) {
	return r.queries(ctx).HasOtherMembers(ctx, HasOtherMembersParams{TeamID: teamID, UserID: userID})
}

// RemoveMemberships implements teams.Repository.
func (r *Repository) RemoveMemberships(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).RemoveMemberships(ctx, userID)
}

// ShareTeam implements teams.Repository.
func (r *Repository) ShareTeam(ctx context.Context, first, second uuid.UUID) (bool, error) {
	return r.queries(ctx).ShareTeam(ctx, ShareTeamParams{First: first, Second: second})
}

func invitation(row GetInvitationRow) teams.Invitation {
	return teams.Invitation{
		ID: row.ID, TeamID: row.TeamID, Email: row.Email, RoleID: row.RoleID, Status: teams.InvitationStatus(row.Status),
		InvitedBy: row.InvitedBy, ExpiresAt: row.ExpiresAt, SentCount: int(row.SentCount), LastSentAt: row.LastSentAt,
		CreatedAt: row.CreatedAt,
	}
}

// InsertInvitation implements teams.Repository.
func (r *Repository) InsertInvitation(ctx context.Context, i teams.Invitation, tokenHash []byte) error {
	err := r.queries(ctx).InsertInvitation(ctx, InsertInvitationParams{
		ID: i.ID, TeamID: i.TeamID, Email: i.Email, RoleID: *i.RoleID, TokenHash: tokenHash, InvitedBy: *i.InvitedBy,
		ExpiresAt: i.ExpiresAt,
	})
	if database.IsUniqueViolation(err, "team_invitations_open_key") {
		return teams.ErrInvited
	}
	return err
}

// Invitation implements teams.Repository.
func (r *Repository) Invitation(ctx context.Context, teamID, invitationID uuid.UUID) (teams.Invitation, error) {
	row, err := r.queries(ctx).GetInvitation(ctx, GetInvitationParams{ID: invitationID, TeamID: teamID})
	if err != nil {
		return teams.Invitation{}, absent(err)
	}
	return invitation(row), nil
}

// PendingInvitation implements teams.Repository.
func (r *Repository) PendingInvitation(ctx context.Context, teamID uuid.UUID, email string) (teams.Invitation, error) {
	row, err := r.queries(ctx).FindPendingInvitation(ctx, FindPendingInvitationParams{TeamID: teamID, Email: email})
	if err != nil {
		return teams.Invitation{}, absent(err)
	}
	return invitation(GetInvitationRow(row)), nil
}

// InvitationByToken implements teams.Repository.
func (r *Repository) InvitationByToken(ctx context.Context, tokenHash []byte) (teams.Invitation, error) {
	row, err := r.queries(ctx).FindInvitationByToken(ctx, tokenHash)
	if err != nil {
		return teams.Invitation{}, absent(err)
	}
	return invitation(GetInvitationRow(row)), nil
}

// Renew implements teams.Repository.
func (r *Repository) Renew(ctx context.Context, invitationID uuid.UUID, tokenHash []byte, by uuid.UUID, expires time.Time) error {
	return r.queries(ctx).RenewInvitation(ctx, RenewInvitationParams{ID: invitationID, TokenHash: tokenHash, InvitedBy: by, ExpiresAt: expires})
}

// Answer implements teams.Repository.
func (r *Repository) Answer(ctx context.Context, invitationID uuid.UUID, status teams.InvitationStatus) (bool, error) {
	n, err := r.queries(ctx).AnswerInvitation(ctx, AnswerInvitationParams{ID: invitationID, Status: string(status)})
	return n == 1, err
}

// CancelInvitations implements teams.Repository.
func (r *Repository) CancelInvitations(ctx context.Context, teamID uuid.UUID) error {
	return r.queries(ctx).CancelInvitationsOfTeam(ctx, teamID)
}

// CancelInvitationsBy implements teams.Repository.
func (r *Repository) CancelInvitationsBy(ctx context.Context, teamID, inviterID uuid.UUID) error {
	return r.queries(ctx).CancelInvitationsSentBy(ctx, CancelInvitationsSentByParams{TeamID: teamID, Inviter: inviterID})
}

// ForgetPerson implements teams.Repository.
func (r *Repository) ForgetPerson(ctx context.Context, userID uuid.UUID) error {
	if err := r.queries(ctx).CancelAllInvitationsSentBy(ctx, userID); err != nil {
		return err
	}
	return r.queries(ctx).DeleteInvitationsTo(ctx, userID)
}

// RoleInUse implements teams.Repository.
func (r *Repository) RoleInUse(ctx context.Context, teamID, roleID uuid.UUID) (bool, error) {
	return r.queries(ctx).RoleInUse(ctx, RoleInUseParams{TeamID: teamID, RoleID: roleID})
}

// RoleHolders implements teams.Repository.
func (r *Repository) RoleHolders(ctx context.Context, teamID, roleID uuid.UUID) ([]uuid.UUID, error) {
	return r.queries(ctx).RoleHolders(ctx, RoleHoldersParams{TeamID: teamID, RoleID: roleID})
}

// InvitationsTo implements teams.Repository.
func (r *Repository) InvitationsTo(ctx context.Context, email string) ([]teams.Invitation, error) {
	rows, err := r.queries(ctx).ListInvitationsTo(ctx, email)
	if err != nil {
		return nil, err
	}
	out := make([]teams.Invitation, len(rows))
	for i, row := range rows {
		out[i] = invitation(GetInvitationRow(row))
	}
	return out, nil
}

// AnyInvitation implements teams.Repository.
func (r *Repository) AnyInvitation(ctx context.Context, invitationID uuid.UUID) (teams.Invitation, error) {
	row, err := r.queries(ctx).GetAnyInvitation(ctx, invitationID)
	if err != nil {
		return teams.Invitation{}, absent(err)
	}
	return invitation(GetInvitationRow(row)), nil
}

// PruneInvitations implements teams.Repository.
func (r *Repository) PruneInvitations(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneInvitations(ctx, before)
}

// Seats implements teams.Repository.
func (r *Repository) Seats(ctx context.Context, teamID uuid.UUID, except string) (int, int, error) {
	row, err := r.queries(ctx).CountSeats(ctx, CountSeatsParams{TeamID: teamID, ExceptEmail: except})
	return int(row.Members), int(row.Invited), err
}
