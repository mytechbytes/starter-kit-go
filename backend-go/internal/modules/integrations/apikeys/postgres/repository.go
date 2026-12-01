// Package postgres stores API keys in PostgreSQL.
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/integrations/apikeys"
	"starterkit/internal/platform/database"
)

// Repository implements apikeys.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Insert implements apikeys.Repository.
func (r *Repository) Insert(ctx context.Context, k apikeys.Key, hash []byte) error {
	return r.queries(ctx).InsertKey(ctx, InsertKeyParams{
		ID: k.ID, TeamID: k.TeamID, Name: k.Name, Prefix: k.Prefix, SecretHash: hash, Permissions: k.Permissions,
		RatePerMinute: int32(k.RatePerMinute), CreatedBy: k.CreatedBy, CreatedAt: k.CreatedAt, ExpiresAt: k.ExpiresAt,
	})
}

// ByHash implements apikeys.Repository.
func (r *Repository) ByHash(ctx context.Context, hash []byte) (apikeys.Key, error) {
	row, err := r.queries(ctx).GetKeyByHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return apikeys.Key{}, apikeys.ErrNotFound
	}
	return apikeys.Key{
		ID: row.ID, TeamID: row.TeamID, Name: row.Name, Permissions: row.Permissions, RatePerMinute: int(row.RatePerMinute),
		CreatedBy: row.CreatedBy, ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
	}, err
}

// List implements apikeys.Repository.
func (r *Repository) List(ctx context.Context, teamID uuid.UUID, limit int) ([]apikeys.Key, error) {
	rows, err := r.queries(ctx).ListKeys(ctx, ListKeysParams{TeamID: teamID, MaxRows: int32(limit)})
	out := make([]apikeys.Key, len(rows))
	for i, row := range rows {
		out[i] = apikeys.Key{
			ID: row.ID, TeamID: row.TeamID, Name: row.Name, Prefix: row.Prefix, Permissions: row.Permissions,
			RatePerMinute: int(row.RatePerMinute), CreatedBy: row.CreatedBy, CreatedByName: row.CreatedByName,
			CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt, LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt,
		}
	}
	return out, err
}

// Live implements apikeys.Repository.
func (r *Repository) Live(ctx context.Context, teamID uuid.UUID) (int, error) {
	n, err := r.queries(ctx).CountLiveKeys(ctx, teamID)
	return int(n), err
}

// Revoke implements apikeys.Repository.
func (r *Repository) Revoke(ctx context.Context, teamID, id, by uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).RevokeKey(ctx, RevokeKeyParams{ID: id, TeamID: teamID, RevokedBy: by})
	return n > 0, err
}

// Touch implements apikeys.Repository.
func (r *Repository) Touch(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).TouchKey(ctx, id)
}
