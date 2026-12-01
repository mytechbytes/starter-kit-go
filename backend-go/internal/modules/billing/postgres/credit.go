package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
)

// PeriodInvoice implements billing.Repository: the issued invoice of a subscription's period that still asks.
func (r *Repository) PeriodInvoice(ctx context.Context, subscriptionID uuid.UUID, start time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT id FROM invoices
		WHERE subscription_id = $1 AND period_start = $2 AND number IS NOT NULL AND status <> 'cancelled'`,
		subscriptionID, start).Scan(&id)
	return id, absent(err)
}

func (r *Repository) sum(ctx context.Context, query string, args ...any) (int64, error) {
	var total int64
	return total, r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&total)
}

// AwaitedRefunds implements billing.Repository: money of an invoice on its way back.
func (r *Repository) AwaitedRefunds(ctx context.Context, invoiceID uuid.UUID) (int64, error) {
	return r.sum(ctx, `SELECT COALESCE(sum(amount_minor), 0)::bigint FROM payments
		WHERE invoice_id = $1 AND kind = 'refund' AND status = 'pending'`, invoiceID)
}

// NotedAgainst implements billing.Repository.
func (r *Repository) NotedAgainst(ctx context.Context, invoiceID uuid.UUID) (int64, error) {
	return r.sum(ctx, `SELECT COALESCE(sum(total_minor), 0)::bigint FROM credit_notes WHERE invoice_id = $1`, invoiceID)
}

// NextCreditNoteNumber implements billing.Repository.
func (r *Repository) NextCreditNoteNumber(ctx context.Context, year int) (int, error) {
	var n int
	return n, r.db.Conn(ctx).QueryRow(ctx, `INSERT INTO credit_note_sequences (year, last_number) VALUES ($1, 1)
		ON CONFLICT (year) DO UPDATE SET last_number = credit_note_sequences.last_number + 1
		RETURNING last_number`, year).Scan(&n)
}

// InsertCreditNote implements billing.Repository.
func (r *Repository) InsertCreditNote(ctx context.Context, n billing.CreditNote, by *uuid.UUID) error {
	to, err := json.Marshal(n.BilledTo)
	if err != nil {
		return err
	}
	from, err := json.Marshal(n.BilledFrom)
	if err != nil {
		return err
	}
	lines, err := taxLines(n.TaxLines)
	if err != nil {
		return err
	}
	_, err = r.db.Conn(ctx).Exec(ctx, `INSERT INTO credit_notes (id, number, team_id, invoice_id, currency, subtotal_minor,
		tax_label, tax_rate_bps, tax_minor, total_minor, forgiven_minor, balance_minor, reason, issued_at, billed_to,
		billed_from, created_by, tax_lines, place_of_supply, tax_code)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
		n.ID, n.Number, n.TeamID, n.InvoiceID, n.Currency, n.SubtotalMinor, n.TaxLabel, n.TaxRateBps, n.TaxMinor, n.TotalMinor,
		n.ForgivenMinor, n.BalanceMinor, n.Reason, n.IssuedAt, to, from, by, lines, n.PlaceOfSupply, n.TaxCode)
	return err
}

const noteRows = `SELECT n.id, n.number, n.team_id, n.invoice_id, COALESCE(i.number, ''), n.currency, n.subtotal_minor,
       n.tax_label, n.tax_rate_bps, n.tax_minor, n.total_minor, n.forgiven_minor, n.balance_minor,
       (SELECT COALESCE(sum(a.amount_minor), 0) FROM credit_applications a
        WHERE a.credit_note_id = n.id AND a.released_at IS NULL)::bigint AS used_minor,
       n.reason, n.issued_at, n.billed_to, n.billed_from, n.tax_lines, n.place_of_supply, n.tax_code
FROM credit_notes n
JOIN invoices i ON i.id = n.invoice_id`

func scanNote(row pgx.CollectableRow) (billing.CreditNote, error) {
	var (
		n               billing.CreditNote
		to, from, lines []byte
	)
	if err := row.Scan(&n.ID, &n.Number, &n.TeamID, &n.InvoiceID, &n.InvoiceNumber, &n.Currency, &n.SubtotalMinor, &n.TaxLabel,
		&n.TaxRateBps, &n.TaxMinor, &n.TotalMinor, &n.ForgivenMinor, &n.BalanceMinor, &n.UsedMinor, &n.Reason, &n.IssuedAt,
		&to, &from, &lines, &n.PlaceOfSupply, &n.TaxCode); err != nil {
		return n, err
	}
	if err := json.Unmarshal(lines, &n.TaxLines); err != nil {
		return n, err
	}
	if err := json.Unmarshal(to, &n.BilledTo); err != nil {
		return n, err
	}
	return n, json.Unmarshal(from, &n.BilledFrom)
}

func (r *Repository) notes(ctx context.Context, rest string, args ...any) ([]billing.CreditNote, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, noteRows+rest, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanNote)
}

// CreditNote implements billing.Repository.
func (r *Repository) CreditNote(ctx context.Context, id uuid.UUID) (billing.CreditNote, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, noteRows+" WHERE n.id = $1", id)
	if err != nil {
		return billing.CreditNote{}, err
	}
	n, err := pgx.CollectExactlyOneRow(rows, scanNote)
	return n, absent(err)
}

// CreditNotes implements billing.Repository.
func (r *Repository) CreditNotes(ctx context.Context, invoiceID uuid.UUID) ([]billing.CreditNote, error) {
	return r.notes(ctx, " WHERE n.invoice_id = $1 ORDER BY n.number", invoiceID)
}

// NotesWithCredit implements billing.Repository: oldest first. The team is held by whoever asks, so no other can use
// the same credit meanwhile.
func (r *Repository) NotesWithCredit(ctx context.Context, teamID uuid.UUID, currency string) ([]billing.CreditNote, error) {
	return r.notes(ctx, ` WHERE n.team_id = $1 AND n.currency = $2 AND n.balance_minor > (
		SELECT COALESCE(sum(a.amount_minor), 0) FROM credit_applications a WHERE a.credit_note_id = n.id AND a.released_at IS NULL)
		ORDER BY n.created_at, n.number`, teamID, currency)
}

// Credits implements billing.Repository.
func (r *Repository) Credits(ctx context.Context, teamID uuid.UUID) ([]billing.Credit, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT currency, sum(left_over)::bigint FROM (
			SELECT n.currency, n.balance_minor - COALESCE((SELECT sum(a.amount_minor) FROM credit_applications a
				WHERE a.credit_note_id = n.id AND a.released_at IS NULL), 0) AS left_over
			FROM credit_notes n WHERE n.team_id = $1
		) AS credit
		GROUP BY currency HAVING sum(left_over) > 0 ORDER BY currency`, teamID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (billing.Credit, error) {
		var c billing.Credit
		return c, row.Scan(&c.Currency, &c.AmountMinor)
	})
}

// InsertApplication implements billing.Repository.
func (r *Repository) InsertApplication(ctx context.Context, a billing.Application) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `INSERT INTO credit_applications (id, credit_note_id, invoice_id, team_id, amount_minor)
		VALUES ($1, $2, $3, $4, $5)`, a.ID, a.CreditNoteID, a.InvoiceID, a.TeamID, a.AmountMinor)
	return err
}

// Applications implements billing.Repository: those that count.
func (r *Repository) Applications(ctx context.Context, invoiceID uuid.UUID) ([]billing.Application, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `SELECT a.id, a.credit_note_id, n.number, a.invoice_id, a.team_id, a.amount_minor
		FROM credit_applications a JOIN credit_notes n ON n.id = a.credit_note_id
		WHERE a.invoice_id = $1 AND a.released_at IS NULL ORDER BY a.created_at, a.id`, invoiceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (billing.Application, error) {
		var a billing.Application
		return a, row.Scan(&a.ID, &a.CreditNoteID, &a.CreditNoteNumber, &a.InvoiceID, &a.TeamID, &a.AmountMinor)
	})
}

// ReleaseCredit implements billing.Repository.
func (r *Repository) ReleaseCredit(ctx context.Context, invoiceID uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx,
		`UPDATE credit_applications SET released_at = now() WHERE invoice_id = $1 AND released_at IS NULL`, invoiceID)
	return err
}

// taxLines writes the parts of a tax as they are kept: an empty list where there are none.
func taxLines(lines []billing.TaxLine) ([]byte, error) {
	if lines == nil {
		lines = []billing.TaxLine{}
	}
	return json.Marshal(lines)
}
