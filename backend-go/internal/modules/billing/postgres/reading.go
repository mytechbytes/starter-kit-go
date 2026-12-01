package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
	"starterkit/internal/platform/database"
)

// Reading looks at billing's records from outside it: the dashboard's figures and search.
type Reading struct{ DB *database.DB }

// Totals sums the payments in each currency, the one used most first.
func (r Reading) Totals(ctx context.Context) ([]billing.Totals, error) {
	rows, err := r.DB.Conn(ctx).Query(ctx, `
		SELECT currency,
		       COALESCE(sum(CASE WHEN status IN ('paid', 'refunded') THEN CASE kind WHEN 'payment' THEN amount_minor ELSE -amount_minor END END), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'payment' AND status = 'pending'), 0)::bigint,
		       COALESCE(sum(amount_minor) FILTER (WHERE kind = 'refund' AND status = 'paid'), 0)::bigint
		FROM payments
		GROUP BY currency
		ORDER BY count(*) DESC, currency`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (billing.Totals, error) {
		var t billing.Totals
		return t, row.Scan(&t.Currency, &t.ReceivedMinor, &t.AwaitedMinor, &t.RefundedMinor)
	})
}

const foundRows = `SELECT * FROM (
	SELECT i.id, i.number, i.team_id, t.name AS team_name, i.status, i.total_minor, i.currency
	FROM invoices i
	JOIN teams t ON t.id = i.team_id
) AS invoices`

func (r Reading) find(ctx context.Context, words string, w *database.Where, most int) ([]billing.FoundInvoice, error) {
	return database.Find(ctx, r.DB, foundRows, w, words, "COALESCE(number, '')", most,
		func(row pgx.CollectableRow) (billing.FoundInvoice, error) {
			var i billing.FoundInvoice
			return i, row.Scan(&i.ID, &i.Number, &i.TeamID, &i.TeamName, &i.Status, &i.TotalMinor, &i.Currency)
		}, "COALESCE(number, '')", "team_name")
}

// Invoices finds invoices by number or team, drafts among them.
func (r Reading) Invoices(ctx context.Context, words string, most int) ([]billing.FoundInvoice, error) {
	return r.find(ctx, words, &database.Where{}, most)
}

// IssuedAmong finds the issued invoices of the teams: a team sees an invoice once it is issued. No teams, no invoices.
func (r Reading) IssuedAmong(ctx context.Context, words string, teams []uuid.UUID, most int) ([]billing.FoundInvoice, error) {
	w := &database.Where{}
	w.Add("team_id = ANY(" + w.Value(teams) + ")")
	w.Add("number IS NOT NULL")
	return r.find(ctx, words, w, most)
}
