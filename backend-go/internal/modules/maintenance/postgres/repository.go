// Package postgres stores the maintenance switch in PostgreSQL.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/maintenance"
	"starterkit/internal/platform/database"
)

// Repository implements maintenance.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Lock implements maintenance.Repository.
func (r *Repository) Lock(ctx context.Context) error { return r.queries(ctx).LockMaintenance(ctx) }

// Get implements maintenance.Repository.
func (r *Repository) Get(ctx context.Context) (maintenance.State, error) {
	row, err := r.queries(ctx).GetMaintenance(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return maintenance.State{}, nil
	}
	if err != nil {
		return maintenance.State{}, err
	}
	state := maintenance.State{
		Enabled: row.Enabled, ExpectedEnd: row.ExpectedEnd, StartedAt: row.StartedAt, UpdatedAt: &row.UpdatedAt,
		UpdatedBy: row.UpdatedBy, UpdatedByName: row.UpdatedByName,
	}
	if err := json.Unmarshal(row.Messages, &state.Messages); err != nil {
		return maintenance.State{}, fmt.Errorf("maintenance notice: %w", err)
	}
	return state, nil
}

// Save implements maintenance.Repository.
func (r *Repository) Save(ctx context.Context, s maintenance.State) error {
	messages := s.Messages
	if messages == nil {
		messages = map[string]string{}
	}
	raw, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	return r.queries(ctx).SaveMaintenance(ctx, SaveMaintenanceParams{
		Enabled: s.Enabled, Messages: raw, ExpectedEnd: s.ExpectedEnd, StartedAt: s.StartedAt, UpdatedBy: s.UpdatedBy,
	})
}
