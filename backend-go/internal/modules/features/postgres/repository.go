// Package postgres stores feature flags in PostgreSQL.
package postgres

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/features"
	"starterkit/internal/platform/database"
)

// Repository implements features.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Lock implements features.Repository.
func (r *Repository) Lock(ctx context.Context) error { return r.queries(ctx).LockFlags(ctx) }

// List implements features.Repository.
func (r *Repository) List(ctx context.Context) ([]features.Entry, error) {
	rows, err := r.queries(ctx).ListFlags(ctx)
	out := make([]features.Entry, len(rows))
	for i, row := range rows {
		out[i] = features.Entry{
			Key: row.Key, Name: row.Name, Description: row.Description, Enabled: row.Enabled, UpdatedBy: row.UpdatedBy,
			UpdatedByName: row.UpdatedByName, UpdatedAt: row.UpdatedAt,
			Audience: features.Audience{Targeted: row.Targeted, Plans: row.PlanIds, Teams: row.TeamIds, Percent: int(row.Percent)},
		}
	}
	return out, err
}

// Insert implements features.Repository.
func (r *Repository) Insert(ctx context.Context, e features.Entry) error {
	err := r.queries(ctx).InsertFlag(ctx, InsertFlagParams{
		Key: e.Key, Name: e.Name, Description: e.Description, Enabled: e.Enabled, UpdatedBy: e.UpdatedBy,
	})
	if database.IsUniqueViolation(err, "feature_flags_pkey") {
		return features.ErrExists
	}
	return err
}

// Save implements features.Repository.
func (r *Repository) Save(ctx context.Context, e features.Entry) error {
	return r.queries(ctx).SaveFlag(ctx, SaveFlagParams{
		Key: e.Key, Name: e.Name, Description: e.Description, Enabled: e.Enabled, UpdatedBy: e.UpdatedBy,
		Targeted: e.Targeted, PlanIds: some(e.Plans), TeamIds: some(e.Teams), Percent: int16(e.Percent),
	})
}

// some is a list that is empty rather than absent, as the table wants it.
func some(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

// Teams implements features.Repository: the first by name.
func (r *Repository) Teams(ctx context.Context, words string) ([]features.Choice, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(words) + "%"
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT id, name FROM teams
		WHERE deleted_at IS NULL AND NOT is_personal AND name ILIKE $1 ORDER BY lower(name), id LIMIT 50`, pattern)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (features.Choice, error) {
		var c features.Choice
		return c, row.Scan(&c.ID, &c.Name)
	})
}

// Delete implements features.Repository.
func (r *Repository) Delete(ctx context.Context, key string) (bool, error) {
	n, err := r.queries(ctx).DeleteFlag(ctx, key)
	return n > 0, err
}
