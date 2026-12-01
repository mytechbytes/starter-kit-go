package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
)

// Repository stores deliveries in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Insert implements notifications.Repository.
func (r *Repository) Insert(ctx context.Context, d notifications.Delivery) error {
	return r.queries(ctx).InsertDelivery(ctx, InsertDeliveryParams{
		ID: d.ID, UserID: d.UserID, Channel: string(d.Channel), Destination: d.Destination, EventType: string(d.Event),
		ContentEncrypted: d.Content, ExpiresAt: d.ExpiresAt, NotificationID: d.NotificationID,
	})
}

// Claim implements notifications.Repository.
func (r *Repository) Claim(ctx context.Context, id uuid.UUID) (notifications.Delivery, bool, error) {
	row, err := r.queries(ctx).ClaimDelivery(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notifications.Delivery{}, false, nil
	}
	if err != nil {
		return notifications.Delivery{}, false, err
	}
	return notifications.Delivery{
		ID: row.ID, Channel: notifications.Channel(row.Channel), Destination: row.Destination, Event: notifications.Event(row.EventType),
		Content: row.ContentEncrypted, Attempts: int(row.Attempts), ExpiresAt: row.ExpiresAt,
	}, true, nil
}

// Finish implements notifications.Repository.
func (r *Repository) Finish(ctx context.Context, id uuid.UUID, status notifications.Status, problem string) error {
	return r.queries(ctx).FinishDelivery(ctx, FinishDeliveryParams{ID: id, Status: string(status), LastError: optional(problem)})
}

// Retry implements notifications.Repository.
func (r *Repository) Retry(ctx context.Context, id uuid.UUID, at time.Time, problem string) error {
	return r.queries(ctx).RetryDelivery(ctx, RetryDeliveryParams{ID: id, NextAttemptAt: at, LastError: optional(problem)})
}

// Due implements notifications.Repository.
func (r *Repository) Due(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return r.queries(ctx).DueDeliveries(ctx, int32(limit))
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Erase implements notifications.Repository.
func (r *Repository) Erase(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).DeleteDeliveriesOfUser(ctx, userID)
}

// Prune implements notifications.Repository.
func (r *Repository) Prune(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneDeliveries(ctx, before)
}

// SealedContents implements notifications.Repository.
func (r *Repository) SealedContents(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error) {
	rows, err := r.queries(ctx).ListSealedDeliveries(ctx, ListSealedDeliveriesParams{After: after, MaxRows: int32(limit)})
	out := make([]secrets.Stored, len(rows))
	for i, row := range rows {
		// Bound to the message, as notifications.Outbox seals it.
		id := row.ID
		out[i] = secrets.Stored{ID: id, Context: id[:], Value: row.ContentEncrypted}
	}
	return out, err
}

// ReplaceContent implements notifications.Repository.
func (r *Repository) ReplaceContent(ctx context.Context, old secrets.Stored, value []byte) (bool, error) {
	n, err := r.queries(ctx).ReplaceDeliveryContent(ctx, ReplaceDeliveryContentParams{ID: old.ID, Old: old.Value, Value: value})
	return n > 0, err
}
