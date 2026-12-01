// Package postgres stores announcements in PostgreSQL.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/announcements"
	"starterkit/internal/platform/database"
)

// Repository implements announcements.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

func texts(id uuid.UUID, raw []byte) (map[string]announcements.Text, error) {
	var out map[string]announcements.Text
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("texts of announcement %s: %w", id, err)
	}
	return out, nil
}

// Page implements announcements.Repository.
func (r *Repository) Page(ctx context.Context, limit, offset int) ([]announcements.Announcement, int, error) {
	q := r.queries(ctx)
	total, err := q.CountAnnouncements(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListAnnouncements(ctx, ListAnnouncementsParams{MaxRows: int32(limit), Skip: int32(offset)})
	if err != nil {
		return nil, 0, err
	}
	out := make([]announcements.Announcement, len(rows))
	for i, row := range rows {
		said, err := texts(row.ID, row.Texts)
		if err != nil {
			return nil, 0, err
		}
		out[i] = announcements.Announcement{
			ID: row.ID, Level: announcements.Level(row.Level), RoleID: row.RoleID, RoleName: row.RoleName, StartsAt: row.StartsAt,
			EndsAt: row.EndsAt, Texts: said, CreatedBy: row.CreatedBy, CreatedByName: row.CreatedByName, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, int(total), nil
}

// Get implements announcements.Repository.
func (r *Repository) Get(ctx context.Context, id uuid.UUID) (announcements.Announcement, error) {
	row, err := r.queries(ctx).GetAnnouncement(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return announcements.Announcement{}, announcements.ErrNotFound
	}
	if err != nil {
		return announcements.Announcement{}, err
	}
	said, err := texts(row.ID, row.Texts)
	return announcements.Announcement{
		ID: row.ID, Level: announcements.Level(row.Level), RoleID: row.RoleID, StartsAt: row.StartsAt, EndsAt: row.EndsAt,
		Texts: said, CreatedBy: row.CreatedBy, UpdatedAt: row.UpdatedAt,
	}, err
}

// Insert implements announcements.Repository.
func (r *Repository) Insert(ctx context.Context, a announcements.Announcement) error {
	raw, err := json.Marshal(a.Texts)
	if err != nil {
		return err
	}
	return r.queries(ctx).InsertAnnouncement(ctx, InsertAnnouncementParams{
		ID: a.ID, Level: string(a.Level), RoleID: a.RoleID, StartsAt: a.StartsAt, EndsAt: a.EndsAt, Texts: raw, CreatedBy: a.CreatedBy,
	})
}

// Save implements announcements.Repository.
func (r *Repository) Save(ctx context.Context, a announcements.Announcement) error {
	raw, err := json.Marshal(a.Texts)
	if err != nil {
		return err
	}
	n, err := r.queries(ctx).SaveAnnouncement(ctx, SaveAnnouncementParams{
		ID: a.ID, Level: string(a.Level), RoleID: a.RoleID, StartsAt: a.StartsAt, EndsAt: a.EndsAt, Texts: raw,
	})
	if err == nil && n == 0 {
		return announcements.ErrNotFound
	}
	return err
}

// Delete implements announcements.Repository.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).DeleteAnnouncement(ctx, id)
	return n > 0, err
}

// Current implements announcements.Repository.
func (r *Repository) Current(ctx context.Context, userID uuid.UUID, roleID *uuid.UUID, limit int) ([]announcements.Announcement, error) {
	rows, err := r.queries(ctx).CurrentAnnouncements(ctx, CurrentAnnouncementsParams{UserID: userID, RoleID: roleID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]announcements.Announcement, len(rows))
	for i, row := range rows {
		said, err := texts(row.ID, row.Texts)
		if err != nil {
			return nil, err
		}
		out[i] = announcements.Announcement{ID: row.ID, Level: announcements.Level(row.Level), StartsAt: row.StartsAt, Texts: said}
	}
	return out, nil
}

// Dismiss implements announcements.Repository.
func (r *Repository) Dismiss(ctx context.Context, id, userID uuid.UUID) error {
	return r.queries(ctx).DismissAnnouncement(ctx, DismissAnnouncementParams{AnnouncementID: id, UserID: userID})
}
