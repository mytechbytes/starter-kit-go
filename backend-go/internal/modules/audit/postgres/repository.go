package postgres

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
)

// Repository stores audit records in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

// queries runs in the transaction carried by ctx, if there is one.
func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Insert implements audit.Repository.
func (r *Repository) Insert(ctx context.Context, record audit.Record) error {
	metadata := []byte("{}")
	if len(record.Metadata) > 0 {
		encoded, err := json.Marshal(record.Metadata)
		if err != nil {
			return err
		}
		metadata = encoded
	}
	params := InsertEntryParams{
		ID:          record.ID,
		ActorUserID: record.ActorID,
		TeamID:      record.TeamID,
		Category:    string(record.Category),
		Action:      record.Action,
		TargetType:  record.TargetType,
		TargetID:    record.TargetID,
		Metadata:    metadata,
	}
	if record.Request.IP.IsValid() {
		params.Ip = &record.Request.IP
	}
	if record.Request.UserAgent != "" {
		params.UserAgent = &record.Request.UserAgent
	}
	return r.queries(ctx).InsertEntry(ctx, params)
}

// ListByActor implements audit.Repository.
func (r *Repository) ListByActor(ctx context.Context, actorID uuid.UUID, limit int) ([]audit.Item, error) {
	rows, err := r.queries(ctx).ListByActor(ctx, ListByActorParams{ActorID: actorID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]audit.Item, len(rows))
	for i, row := range rows {
		out[i] = audit.Item{ID: row.ID, Action: row.Action, At: row.CreatedAt}
	}
	return out, nil
}

// SecurityEvents implements audit.Repository.
func (r *Repository) SecurityEvents(ctx context.Context, userID uuid.UUID, ascending bool, limit, offset int) ([]audit.Event, int, error) {
	rows, err := r.queries(ctx).ListSecurityEvents(ctx, ListSecurityEventsParams{UserID: userID, Ascending: ascending, MaxRows: int32(limit), Skip: int32(offset)})
	if err != nil {
		return nil, 0, err
	}
	total, err := r.queries(ctx).CountSecurityEvents(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]audit.Event, len(rows))
	for i, row := range rows {
		out[i] = audit.Event{ID: row.ID, Action: row.Action, At: row.CreatedAt}
		if row.Ip != nil {
			out[i].IP = row.Ip.String()
		}
		if row.UserAgent != nil {
			out[i].UserAgent = *row.UserAgent
		}
	}
	return out, int(total), nil
}
