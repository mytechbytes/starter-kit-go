package app_test

// What tests of other parts ask of billing, where they find it. Nothing here names the module's code, so that these
// stay when it is taken out.

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const billingAdmin = "/api/v1/admin/billing"

type invoiceView struct {
	ID               uuid.UUID
	Number           *string
	TeamID           uuid.UUID
	Status           string
	Overdue          bool
	Currency         string
	SubtotalMinor    int64
	TaxMinor         int64
	TotalMinor       int64
	PaidMinor        int64
	RefundedMinor    int64
	PendingMinor     int64
	OutstandingMinor int64
	DueOn            *string
	BilledTo         struct{ Name, Contact, Email string }
	BilledFrom       struct{ Name, Address string }
	Items            []struct {
		Description string
		AmountMinor int64
	}
	Payments []paymentView
}

type paymentView struct {
	ID            uuid.UUID
	InvoiceID     uuid.UUID
	Kind          string
	Status        string
	AmountMinor   int64
	RefundedMinor int64
	Reference     string
	Notes         string
	CancelReason  string
	RecordedBy    string
}

func today() string                 { return time.Now().UTC().Format(time.DateOnly) }
func invoiceAt(id uuid.UUID) string { return billingAdmin + "/invoices/" + id.String() }
func paymentAt(id uuid.UUID) string { return billingAdmin + "/payments/" + id.String() }

// billedAndPaid bills Acme and records part of it as paid, where there is billing. It returns the ids of the two
// records, made up where there is none, and an expression of the database that says what billing keeps.
func (a acme) billedAndPaid(t *testing.T, admin *browser) (invoice, payment uuid.UUID, kept string) {
	t.Helper()
	if !has("billing") {
		return uuid.New(), uuid.New(), `''`
	}
	billed := a.billed(t, admin, a.team)
	return billed.ID, admin.pay(billed.ID, cash(100)).ID, `concat_ws('|',
		(SELECT string_agg(concat(id, status), ',' ORDER BY id) FROM subscriptions),
		(SELECT string_agg(concat(id, status, paid_minor), ',' ORDER BY id) FROM invoices),
		(SELECT string_agg(concat(id, status), ',' ORDER BY id) FROM payments), (SELECT count(*) FROM plans))`
}

// plan makes a plan on offer.
func (b *browser) plan(code string, price int64, interval string) uuid.UUID {
	b.t.Helper()
	var p struct{ ID uuid.UUID }
	b.want(201, b.post(billingAdmin+"/plans", object{
		"code": code, "name": strings.ToUpper(code[:1]) + code[1:], "priceMinor": price, "currency": "USD", "interval": interval,
		"active": true,
	})).into(b.t, &p)
	return p.ID
}

func (b *browser) invoice(id uuid.UUID) invoiceView {
	b.t.Helper()
	var v invoiceView
	b.want(200, b.get(invoiceAt(id))).into(b.t, &v)
	return v
}

// billed puts a team on a plan of USD 49.00 a month and returns the invoice that asks for it. A plan the team was on
// is ended first, as replacing it would credit what is left of its period against this one.
func (a acme) billed(t *testing.T, admin *browser, team uuid.UUID) invoiceView {
	t.Helper()
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled', cancelled_at = now() WHERE team_id = $1 AND status = 'active'`, team)
	plan := admin.plan("p-"+uuid.NewString()[:8], 4900, "month")
	admin.want(201, admin.post(billingAdmin+"/subscriptions", object{"teamId": team, "planId": plan}))
	return admin.invoice(a.id(t, `SELECT id FROM invoices WHERE team_id = $1 ORDER BY created_at DESC LIMIT 1`, team))
}

func cash(amount int64) object {
	return object{"amountMinor": amount, "currency": "USD", "paidOn": today(), "status": "paid", "idempotencyKey": uuid.New()}
}

func (b *browser) pay(invoice uuid.UUID, body object) paymentView {
	b.t.Helper()
	var p paymentView
	b.want(201, b.post(invoiceAt(invoice)+"/payments", body)).into(b.t, &p)
	return p
}

func (b *browser) giveBack(payment uuid.UUID, amount int64) paymentView {
	b.t.Helper()
	var p paymentView
	b.want(201, b.post(paymentAt(payment)+"/refund", object{"amountMinor": amount, "paidOn": today(), "idempotencyKey": uuid.New()})).into(b.t, &p)
	return p
}

func standing(t *testing.T, v invoiceView, status string, paid, refunded, outstanding int64) {
	t.Helper()
	if v.Status != status || v.PaidMinor != paid || v.RefundedMinor != refunded || v.OutstandingMinor != outstanding {
		t.Errorf("invoice: %s paid %d refunded %d owed %d; want %s %d %d %d", v.Status, v.PaidMinor, v.RefundedMinor,
			v.OutstandingMinor, status, paid, refunded, outstanding)
	}
}

func draft(team uuid.UUID, amount int64) object {
	return object{"teamId": team, "currency": "USD", "items": []object{{"description": "Setup", "quantity": 2, "unitAmountMinor": amount}}}
}
