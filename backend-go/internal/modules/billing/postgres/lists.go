package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
	"starterkit/internal/platform/database"
)

func paging(q billing.ListQuery) database.Paging {
	return database.Paging{Sort: q.Sort, Descending: q.Descending, Limit: q.Limit, Offset: q.Offset}
}

const invoiceRows = `SELECT * FROM (
	SELECT i.id, i.number, i.team_id, t.name AS team_name, i.subscription_id, i.period_start, i.period_end, i.status,
	       i.currency, i.subtotal_minor, i.discount_minor, i.discount_label, i.tax_label, i.tax_rate_bps, i.tax_minor, i.total_minor, i.tax_lines, i.place_of_supply, i.tax_code, i.tax_note,
	       i.paid_minor,
	       i.refunded_minor, i.credited_minor, i.converted_minor,
	       (SELECT COALESCE(sum(p.amount_minor), 0) FROM payments p
	        WHERE p.invoice_id = i.id AND p.kind = 'payment' AND p.status = 'pending')::bigint AS pending_minor,
	       i.issued_at, i.due_on, i.billed_to, i.billed_from, i.notes, i.created_at
	FROM invoices i
	JOIN teams t ON t.id = i.team_id
) AS invoices`

func scanInvoice(row pgx.CollectableRow) (billing.Invoice, error) {
	var (
		i               billing.Invoice
		to, from, lines []byte
	)
	err := row.Scan(&i.ID, &i.Number, &i.TeamID, &i.TeamName, &i.SubscriptionID, &i.PeriodStart, &i.PeriodEnd, &i.Status,
		&i.Currency, &i.SubtotalMinor, &i.DiscountMinor, &i.DiscountLabel, &i.TaxLabel, &i.TaxRateBps, &i.TaxMinor, &i.TotalMinor, &lines, &i.PlaceOfSupply, &i.TaxCode, &i.TaxNote, &i.PaidMinor,
		&i.RefundedMinor, &i.CreditedMinor, &i.ConvertedMinor, &i.PendingMinor, &i.IssuedAt, &i.DueOn, &to, &from, &i.Notes, &i.CreatedAt)
	if err != nil {
		return i, err
	}
	if err := json.Unmarshal(lines, &i.TaxLines); err != nil {
		return i, err
	}
	if err := json.Unmarshal(to, &i.BilledTo); err != nil {
		return i, err
	}
	return i, json.Unmarshal(from, &i.BilledFrom)
}

// Invoice implements billing.Repository.
func (r *Repository) Invoice(ctx context.Context, id uuid.UUID) (billing.Invoice, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, invoiceRows+" WHERE id = $1", id)
	if err != nil {
		return billing.Invoice{}, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, scanInvoice)
	return out, absent(err)
}

// Invoices implements billing.Repository.
func (r *Repository) Invoices(ctx context.Context, q billing.ListQuery) ([]billing.Invoice, int, error) {
	w := &database.Where{}
	if q.TeamID != nil {
		w.Add("team_id = " + w.Value(*q.TeamID))
	}
	if q.IssuedOnly {
		w.Add("number IS NOT NULL")
	}
	switch q.Status {
	case "":
	case "overdue":
		w.Add("status IN ('pending', 'partially_paid') AND due_on < " + w.Value(q.Today))
	default:
		w.Add("status = " + w.Value(q.Status))
	}
	w.Search(q.Search, "COALESCE(number, '')", "team_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), invoiceRows, w, map[string]string{
		"": "created_at", "createdAt": "created_at", "number": "number", "dueOn": "due_on", "total": "total_minor",
		"team": "lower(team_name)",
	}, paging(q), scanInvoice)
}

// Payments implements billing.Repository.
func (r *Repository) Payments(ctx context.Context, q billing.ListQuery) ([]billing.Payment, int, error) {
	w := &database.Where{}
	query := `SELECT * FROM (
		SELECT p.id, p.invoice_id, COALESCE(i.number, '') AS invoice_number, p.team_id, t.name AS team_name, p.kind,
		       p.refunds_payment_id, p.provider, p.status, p.amount_minor, p.currency, p.reference, p.paid_on, p.notes,
		       p.cancel_reason, COALESCE(a.display_name, '') AS recorded_by,
		       (SELECT COALESCE(sum(f.amount_minor), 0) FROM payments f
		        WHERE f.refunds_payment_id = p.id AND f.status = 'paid')::bigint AS refunded_minor,
		       p.created_at
		FROM payments p
		JOIN invoices i ON i.id = p.invoice_id
		JOIN teams t ON t.id = p.team_id
		LEFT JOIN user_profiles a ON a.user_id = p.recorded_by
	) AS payments`
	if q.PaymentID != nil {
		w.Add("id = " + w.Value(*q.PaymentID))
	}
	if q.TeamID != nil {
		w.Add("team_id = " + w.Value(*q.TeamID))
	}
	if q.InvoiceID != nil {
		w.Add("invoice_id = " + w.Value(*q.InvoiceID))
	}
	if q.Status != "" {
		w.Add("status = " + w.Value(q.Status))
	}
	if q.Kind != "" {
		w.Add("kind = " + w.Value(q.Kind))
	}
	w.Search(q.Search, "reference", "invoice_number", "team_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), query, w, map[string]string{
		"": "created_at", "createdAt": "created_at", "paidOn": "paid_on", "amount": "amount_minor", "team": "lower(team_name)",
	}, paging(q), func(row pgx.CollectableRow) (billing.Payment, error) {
		var p billing.Payment
		err := row.Scan(&p.ID, &p.InvoiceID, &p.InvoiceNumber, &p.TeamID, &p.TeamName, &p.Kind, &p.RefundsPaymentID,
			&p.Provider, &p.Status, &p.AmountMinor, &p.Currency, &p.Reference, &p.PaidOn, &p.Notes, &p.CancelReason,
			&p.RecordedBy, &p.RefundedMinor, &p.CreatedAt)
		return p, err
	})
}

// Subscriptions implements billing.Repository.
func (r *Repository) Subscriptions(ctx context.Context, q billing.ListQuery) ([]billing.SubscriptionRow, int, error) {
	w := &database.Where{}
	query := `SELECT * FROM (
		SELECT s.id, s.team_id, s.plan_id, p.name AS plan_name, s.status, s.price_minor, s.currency, s.interval,
		       s.started_on, s.period_start, s.period_end, s.cancelled_at, t.name AS team_name, s.created_at,
		       s.trial_ends_on, s.coupon_code, COALESCE(s.discount_bps, 0) AS discount_bps,
		       COALESCE(s.discount_minor, 0) AS discount_minor, s.discount_left
		FROM subscriptions s
		JOIN plans p ON p.id = s.plan_id
		JOIN teams t ON t.id = s.team_id
	) AS subscriptions`
	if q.TeamID != nil {
		w.Add("team_id = " + w.Value(*q.TeamID))
	}
	if q.Status != "" {
		w.Add("status = " + w.Value(q.Status))
	}
	w.Search(q.Search, "team_name", "plan_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), query, w, map[string]string{
		"": "created_at", "createdAt": "created_at", "team": "lower(team_name)", "periodEnd": "period_end",
	}, paging(q), func(row pgx.CollectableRow) (billing.SubscriptionRow, error) {
		var s billing.SubscriptionRow
		var created time.Time
		err := row.Scan(&s.ID, &s.TeamID, &s.PlanID, &s.PlanName, &s.Status, &s.PriceMinor, &s.Currency, &s.Interval,
			&s.StartedOn, &s.PeriodStart, &s.PeriodEnd, &s.CancelledAt, &s.TeamName, &created, &s.TrialEndsOn, &s.CouponCode,
			&s.DiscountBps, &s.DiscountMinor, &s.DiscountLeft)
		return s, err
	})
}

// Customers implements billing.Repository.
func (r *Repository) Customers(ctx context.Context, q billing.ListQuery) ([]billing.Customer, int, error) {
	w := &database.Where{}
	query := `SELECT * FROM (
		SELECT t.id, t.name, COALESCE(o.display_name, '') AS owner_name, COALESCE(p.name, '') AS plan_name,
		       s.id AS subscription_id
		FROM teams t
		LEFT JOIN user_profiles o ON o.user_id = t.owner_user_id
		LEFT JOIN subscriptions s ON s.team_id = t.id AND s.status = 'active'
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE t.deleted_at IS NULL AND t.archived_at IS NULL
	) AS customers`
	w.Search(q.Search, "name", "owner_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), query, w, map[string]string{"": "lower(name)", "name": "lower(name)"}, paging(q),
		func(row pgx.CollectableRow) (billing.Customer, error) {
			var c billing.Customer
			err := row.Scan(&c.ID, &c.Name, &c.OwnerName, &c.PlanName, &c.SubscriptionID)
			return c, err
		})
}

// Balances implements billing.Repository.
func (r *Repository) Balances(ctx context.Context, teamID *uuid.UUID, today, since time.Time) ([]billing.Balance, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT currency, sum(outstanding)::bigint, sum(overdue)::bigint, sum(received)::bigint
		FROM (
			SELECT currency, total_minor - paid_minor - credited_minor AS outstanding,
			       CASE WHEN due_on < $2 THEN total_minor - paid_minor - credited_minor ELSE 0 END AS overdue, 0::bigint AS received
			FROM invoices
			WHERE status IN ('pending', 'partially_paid') AND ($1::uuid IS NULL OR team_id = $1)
			UNION ALL
			SELECT currency, 0, 0, CASE WHEN kind = 'payment' THEN amount_minor ELSE -amount_minor END
			FROM payments
			WHERE status IN ('paid', 'refunded') AND paid_on >= $3 AND ($1::uuid IS NULL OR team_id = $1)
		) AS money
		GROUP BY currency
		ORDER BY currency`, teamID, today, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (billing.Balance, error) {
		var b billing.Balance
		err := row.Scan(&b.Currency, &b.OutstandingMinor, &b.OverdueMinor, &b.ReceivedMinor)
		return b, err
	})
}
