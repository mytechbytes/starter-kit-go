// Package postgres stores webhooks in PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/integrations/webhooks"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
)

// Repository implements webhooks.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

func absent(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return webhooks.ErrNotFound
	}
	return err
}

func webhook(w Webhook) webhooks.Webhook {
	return webhooks.Webhook{
		ID: w.ID, TeamID: w.TeamID, URL: w.Url, Description: w.Description, Events: w.Events, Secret: w.Secret,
		Enabled: w.Enabled, KeptBy: w.KeptBy, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}

// List implements webhooks.Repository.
func (r *Repository) List(ctx context.Context, teamID uuid.UUID) ([]webhooks.Webhook, error) {
	rows, err := r.queries(ctx).ListWebhooks(ctx, teamID)
	out := make([]webhooks.Webhook, len(rows))
	for i, row := range rows {
		out[i] = webhooks.Webhook{
			ID: row.ID, TeamID: row.TeamID, URL: row.Url, Description: row.Description, Events: row.Events, Secret: row.Secret,
			Enabled: row.Enabled, KeptBy: row.KeptBy, KeptByName: row.KeptByName, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, err
}

// Get implements webhooks.Repository.
func (r *Repository) Get(ctx context.Context, teamID, id uuid.UUID) (webhooks.Webhook, error) {
	row, err := r.queries(ctx).LockWebhook(ctx, LockWebhookParams{ID: id, TeamID: teamID})
	return webhook(Webhook(row)), absent(err)
}

// ByID implements webhooks.Repository.
func (r *Repository) ByID(ctx context.Context, id uuid.UUID) (webhooks.Webhook, error) {
	row, err := r.queries(ctx).GetWebhook(ctx, id)
	return webhook(Webhook(row)), absent(err)
}

// Insert implements webhooks.Repository.
func (r *Repository) Insert(ctx context.Context, w webhooks.Webhook) error {
	return r.queries(ctx).InsertWebhook(ctx, InsertWebhookParams{
		ID: w.ID, TeamID: w.TeamID, Url: w.URL, Description: w.Description, Events: w.Events, Secret: w.Secret,
		Enabled: w.Enabled, KeptBy: w.KeptBy,
	})
}

// Save implements webhooks.Repository.
func (r *Repository) Save(ctx context.Context, w webhooks.Webhook) error {
	return r.queries(ctx).SaveWebhook(ctx, SaveWebhookParams{
		ID: w.ID, Url: w.URL, Description: w.Description, Events: w.Events, Secret: w.Secret, Enabled: w.Enabled, KeptBy: w.KeptBy,
	})
}

// Delete implements webhooks.Repository.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).DeleteWebhook(ctx, id)
}

// Subscribed implements webhooks.Repository.
func (r *Repository) Subscribed(ctx context.Context, teamID uuid.UUID, event string) ([]uuid.UUID, error) {
	return r.queries(ctx).SubscribedWebhooks(ctx, SubscribedWebhooksParams{TeamID: teamID, Event: event})
}

// InsertDelivery implements webhooks.Repository.
func (r *Repository) InsertDelivery(ctx context.Context, d webhooks.Delivery) error {
	return r.queries(ctx).InsertWebhookDelivery(ctx, InsertWebhookDeliveryParams{
		ID: d.ID, WebhookID: d.WebhookID, Event: d.Event, Payload: d.Payload,
	})
}

func delivery(d WebhookDelivery) webhooks.Delivery {
	out := webhooks.Delivery{
		ID: d.ID, WebhookID: d.WebhookID, Event: d.Event, Payload: d.Payload, Status: webhooks.Status(d.Status),
		Attempts: int(d.Attempts), NextAttemptAt: d.NextAttemptAt, CreatedAt: d.CreatedAt, SentAt: d.SentAt,
	}
	if d.ResponseStatus != nil {
		status := int(*d.ResponseStatus)
		out.ResponseStatus = &status
	}
	if d.LastError != nil {
		out.LastError = *d.LastError
	}
	return out
}

func deliveries(rows []WebhookDelivery) []webhooks.Delivery {
	out := make([]webhooks.Delivery, len(rows))
	for i, row := range rows {
		out[i] = delivery(row)
	}
	return out
}

// Deliveries implements webhooks.Repository.
func (r *Repository) Deliveries(ctx context.Context, webhookID uuid.UUID, limit, offset int) ([]webhooks.Delivery, int, error) {
	q := r.queries(ctx)
	total, err := q.CountWebhookDeliveries(ctx, webhookID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListWebhookDeliveries(ctx, ListWebhookDeliveriesParams{WebhookID: webhookID, MaxRows: int32(limit), Skip: int32(offset)})
	return deliveries(rows), int(total), err
}

// Delivery implements webhooks.Repository.
func (r *Repository) Delivery(ctx context.Context, webhookID, id uuid.UUID) (webhooks.Delivery, error) {
	row, err := r.queries(ctx).GetWebhookDelivery(ctx, GetWebhookDeliveryParams{ID: id, WebhookID: webhookID})
	return delivery(row), absent(err)
}

// Claim implements webhooks.Repository.
func (r *Repository) Claim(ctx context.Context, limit int, lease time.Duration) ([]webhooks.Delivery, error) {
	rows, err := r.queries(ctx).ClaimWebhookDeliveries(ctx, ClaimWebhookDeliveriesParams{LeaseSeconds: int32(lease.Seconds()), MaxRows: int32(limit)})
	return deliveries(rows), err
}

func response(status *int) *int32 {
	if status == nil {
		return nil
	}
	out := int32(*status)
	return &out
}

func said(problem string) *string {
	if problem == "" {
		return nil
	}
	return &problem
}

// Finish implements webhooks.Repository.
func (r *Repository) Finish(ctx context.Context, id uuid.UUID, status webhooks.Status, answered *int, problem string) error {
	return r.queries(ctx).FinishWebhookDelivery(ctx, FinishWebhookDeliveryParams{
		ID: id, Status: string(status), ResponseStatus: response(answered), LastError: said(problem),
	})
}

// Retry implements webhooks.Repository.
func (r *Repository) Retry(ctx context.Context, id uuid.UUID, at time.Time, answered *int, problem string) error {
	return r.queries(ctx).RetryWebhookDelivery(ctx, RetryWebhookDeliveryParams{
		ID: id, NextAttemptAt: at, ResponseStatus: response(answered), LastError: said(problem),
	})
}

// Prune implements webhooks.Repository.
func (r *Repository) Prune(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneWebhookDeliveries(ctx, before)
}

// SealedSecrets implements webhooks.Repository.
func (r *Repository) SealedSecrets(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error) {
	rows, err := r.queries(ctx).ListSealedWebhookSecrets(ctx, ListSealedWebhookSecretsParams{After: after, MaxRows: int32(limit)})
	out := make([]secrets.Stored, len(rows))
	for i, row := range rows {
		// Bound to the webhook, as webhooks.Service seals it.
		id := row.ID
		out[i] = secrets.Stored{ID: id, Context: id[:], Value: row.Secret}
	}
	return out, err
}

// ReplaceSecret implements webhooks.Repository.
func (r *Repository) ReplaceSecret(ctx context.Context, old secrets.Stored, value []byte) (bool, error) {
	n, err := r.queries(ctx).ReplaceWebhookSecret(ctx, ReplaceWebhookSecretParams{ID: old.ID, Old: old.Value, Value: value})
	return n > 0, err
}
