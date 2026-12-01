package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Requests implements billing.Repository.
func (r *Repository) Requests(ctx context.Context, teamID uuid.UUID, month time.Time) (int64, error) {
	return r.sum(ctx, `SELECT COALESCE(sum(requests), 0)::bigint FROM team_api_requests WHERE team_id = $1 AND month = $2`,
		teamID, month)
}

// AddRequest implements billing.Repository. The count and the check are one statement, so that requests arriving
// together cannot pass the limit between them.
func (r *Repository) AddRequest(ctx context.Context, teamID uuid.UUID, month time.Time, most *int) (bool, error) {
	if most != nil && *most <= 0 {
		return false, nil
	}
	var requests int64
	err := r.db.Conn(ctx).QueryRow(ctx, `
		INSERT INTO team_api_requests (team_id, month, requests) VALUES ($1, $2, 1)
		ON CONFLICT (team_id, month) DO UPDATE SET requests = team_api_requests.requests + 1
		WHERE $3::bigint IS NULL OR team_api_requests.requests < $3::bigint
		RETURNING requests`, teamID, month, most).Scan(&requests)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
