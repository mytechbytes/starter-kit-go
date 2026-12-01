package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/files"
	"starterkit/internal/platform/database"
)

// Repository stores file records in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Insert implements files.Repository.
func (r *Repository) Insert(ctx context.Context, f files.File) error {
	return r.queries(ctx).InsertFile(ctx, InsertFileParams{
		ID: f.ID, OwnerUserID: f.OwnerID, TeamID: f.TeamID, Kind: string(f.Kind), StorageKey: f.Key, ContentType: f.ContentType, SizeBytes: f.Size,
	})
}

// Get implements files.Repository.
func (r *Repository) Get(ctx context.Context, id uuid.UUID) (files.File, error) {
	row, err := r.queries(ctx).GetFile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return files.File{}, files.ErrNotFound
	}
	if err != nil {
		return files.File{}, err
	}
	return files.File{
		ID: row.ID, OwnerID: row.OwnerUserID, TeamID: row.TeamID, Kind: files.Kind(row.Kind), Key: row.StorageKey,
		ContentType: row.ContentType, Size: row.SizeBytes, CreatedAt: row.CreatedAt,
	}, nil
}

// Delete implements files.Repository.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) (string, error) {
	key, err := r.queries(ctx).DeleteFile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", files.ErrNotFound
	}
	return key, err
}

// Stored implements files.Repository.
func (r *Repository) Stored(ctx context.Context, after string, limit int) ([]files.Stored, error) {
	rows, err := r.queries(ctx).ListStoredFiles(ctx, ListStoredFilesParams{After: after, MaxRows: int32(limit)})
	out := make([]files.Stored, len(rows))
	for i, row := range rows {
		out[i] = files.Stored{Key: row.StorageKey, Size: row.SizeBytes}
	}
	return out, err
}

// TeamBytes implements files.Repository.
func (r *Repository) TeamBytes(ctx context.Context, teamID uuid.UUID, except *uuid.UUID) (int64, error) {
	var total int64
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT COALESCE(sum(size_bytes), 0)::bigint FROM files
		WHERE team_id = $1 AND ($2::uuid IS NULL OR id <> $2)`, teamID, except).Scan(&total)
	return total, err
}
