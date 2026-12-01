package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
)

const methodRows = `SELECT id, team_id, provider, status, link_id, url, customer_id, token_id, label, max_amount_minor,
       currency, payer_name, payer_email, contact, proof_payment_id, proof_returned, note, expires_at, started_by,
       checked_at, check_at, created_at
FROM payment_methods`

func scanMethod(row pgx.CollectableRow) (billing.Method, error) {
	var m billing.Method
	return m, row.Scan(&m.ID, &m.TeamID, &m.Provider, &m.Status, &m.LinkID, &m.URL, &m.CustomerID, &m.CardID, &m.Label,
		&m.MaxMinor, &m.Currency, &m.PayerName, &m.PayerEmail, &m.Contact, &m.ProofID, &m.ProofReturned, &m.Note, &m.ExpiresAt,
		&m.StartedBy, &m.CheckedAt, &m.CheckAt, &m.CreatedAt)
}

// Method implements billing.Repository.
func (r *Repository) Method(ctx context.Context, id uuid.UUID) (billing.Method, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, methodRows+" WHERE id = $1", id)
	if err != nil {
		return billing.Method{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, scanMethod)
	return m, absent(err)
}

// Methods implements billing.Repository: those of a team that have not been removed, the newest first.
func (r *Repository) Methods(ctx context.Context, teamID uuid.UUID) ([]billing.Method, error) {
	rows, err := r.db.Conn(ctx).Query(ctx,
		methodRows+" WHERE team_id = $1 AND status <> 'removed' ORDER BY created_at DESC, id DESC", teamID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMethod)
}

// InsertMethod implements billing.Repository.
func (r *Repository) InsertMethod(ctx context.Context, m billing.Method) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `INSERT INTO payment_methods (id, team_id, provider, status, max_amount_minor,
		currency, payer_name, payer_email, contact, expires_at, started_by, check_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		m.ID, m.TeamID, m.Provider, m.Status, m.MaxMinor, m.Currency, m.PayerName, m.PayerEmail, m.Contact, m.ExpiresAt,
		m.StartedBy, m.CheckAt, m.CreatedAt)
	return err
}

// SaveMethod implements billing.Repository.
func (r *Repository) SaveMethod(ctx context.Context, m billing.Method) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `UPDATE payment_methods SET status = $2, link_id = $3, url = $4, customer_id = $5,
		token_id = $6, label = $7, proof_payment_id = $8, proof_returned = $9, note = $10, checked_at = $11, check_at = $12
		WHERE id = $1`,
		m.ID, m.Status, m.LinkID, m.URL, m.CustomerID, m.CardID, m.Label, m.ProofID, m.ProofReturned, m.Note, m.CheckedAt,
		m.CheckAt)
	return err
}

// MethodBy implements billing.Repository: by the provider's name for its page, or else for its card.
func (r *Repository) MethodBy(ctx context.Context, provider, linkID, cardID string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT id FROM payment_methods
		WHERE provider = $1 AND (($2 <> '' AND link_id = $2) OR ($3 <> '' AND token_id = $3))
		ORDER BY created_at DESC LIMIT 1`, provider, linkID, cardID).Scan(&id)
	return id, absent(err)
}

// DueMethods implements billing.Repository.
func (r *Repository) DueMethods(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx,
		`SELECT id FROM payment_methods WHERE check_at <= $1 ORDER BY check_at, id LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// WithdrawCharges implements billing.Repository: those of a team whose money has not been asked for.
func (r *Repository) WithdrawCharges(ctx context.Context, teamID uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `UPDATE checkouts SET status = 'cancelled', note = 'no longer to be charged'
		WHERE team_id = $1 AND kind = 'charge' AND status IN ('creating', 'open') AND asked_payment_id = ''`, teamID)
	return err
}
