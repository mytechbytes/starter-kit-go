// Package postgres keeps the checklists put away, and looks at teams for them.
package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/onboarding"
	"starterkit/internal/platform/database"
)

// Repository implements onboarding.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) truth(ctx context.Context, query string, args ...any) (bool, error) {
	var is bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&is)
	return is, err
}

// Dismissed implements onboarding.Repository.
func (r *Repository) Dismissed(ctx context.Context, userID uuid.UUID, teamID *uuid.UUID) (bool, error) {
	return r.truth(ctx, `SELECT EXISTS (
		SELECT 1 FROM onboarding_dismissals WHERE user_id = $1 AND team_id IS NOT DISTINCT FROM $2)`, userID, teamID)
}

// Dismissals implements onboarding.Repository.
func (r *Repository) Dismissals(ctx context.Context, userID uuid.UUID) ([]onboarding.Dismissal, error) {
	rows, err := r.db.Conn(ctx).Query(ctx,
		`SELECT team_id, dismissed_at FROM onboarding_dismissals WHERE user_id = $1 ORDER BY dismissed_at, team_id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (onboarding.Dismissal, error) {
		var d onboarding.Dismissal
		return d, row.Scan(&d.TeamID, &d.At)
	})
}

// Dismiss implements onboarding.Repository.
func (r *Repository) Dismiss(ctx context.Context, userID uuid.UUID, teamID *uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx,
		`INSERT INTO onboarding_dismissals (user_id, team_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, teamID)
	return err
}

// InSharedTeam implements onboarding.Repository.
func (r *Repository) InSharedTeam(ctx context.Context, userID uuid.UUID) (bool, error) {
	return r.truth(ctx, `SELECT EXISTS (
		SELECT 1 FROM team_members m
		JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL AND NOT t.is_personal
		WHERE m.user_id = $1 AND m.status = 'active')`, userID)
}

// Team implements onboarding.Repository.
func (r *Repository) Team(ctx context.Context, teamID uuid.UUID) (onboarding.TeamFacts, error) {
	var f onboarding.TeamFacts
	err := r.db.Conn(ctx).QueryRow(ctx, `
		SELECT t.is_personal, t.archived_at IS NOT NULL, COALESCE(btrim(t.description), '') <> '', t.logo_file_id IS NOT NULL,
		       EXISTS (SELECT 1 FROM team_members m WHERE m.team_id = t.id AND m.status <> 'removed'
		               AND m.user_id IS DISTINCT FROM t.owner_user_id),
		       EXISTS (SELECT 1 FROM team_invitations i WHERE i.team_id = t.id)
		FROM teams t
		WHERE t.id = $1 AND t.deleted_at IS NULL`, teamID).
		Scan(&f.Personal, &f.Archived, &f.Described, &f.HasLogo, &f.HasOthers, &f.HasInvitation)
	return f, err
}
