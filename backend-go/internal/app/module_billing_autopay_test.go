package app_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type autopayView struct {
	Available       bool
	Active, Waiting *struct {
		Status, Label, URL, Note string
		MaxAmountMinor           int64
	}
}

// charging is an installation whose Razorpay account may charge saved cards.
func charging(t *testing.T) online { t.Helper(); return withAccount(t, true) }

func autopayAt(team uuid.UUID, rest ...string) string {
	return at(team, "/billing/autopay"+strings.Join(rest, ""))
}

func (b *browser) autopay(team uuid.UUID) autopayView {
	b.t.Helper()
	var v autopayView
	b.want(200, b.get(autopayAt(team))).into(b.t, &v)
	return v
}

func (o online) worker(t *testing.T) {
	t.Helper()
	o.exec(t, `UPDATE payment_methods SET check_at = now() - interval '1 second', checked_at = NULL WHERE check_at IS NOT NULL`)
	o.exec(t, `UPDATE checkouts SET check_at = now() - interval '1 second', checked_at = NULL`)
	if err := billingOf(t, o.world).Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// savedCard sets up automatic payment for a team, as its owner does.
func (o online) savedCard(t *testing.T, owner *browser, most int64) *razorMandate {
	t.Helper()
	var made struct{ URL string }
	owner.want(201, owner.post(autopayAt(o.team), object{"contact": "+91 98000 00042", "maxAmountMinor": most})).into(t, &made)
	page := o.razor.saveCard(t)
	if !strings.HasSuffix(made.URL, page.ID) {
		t.Fatalf("sent to %q", made.URL)
	}
	o.worker(t) // confirms the card
	o.worker(t) // gives back what proved it
	return page
}

// monthly puts a team on a plan in rupees and returns the invoice that asks for it.
func (o online) monthly(t *testing.T, admin *browser, price int64) invoiceView {
	t.Helper()
	var plan struct{ ID uuid.UUID }
	admin.want(201, admin.post(billingAdmin+"/plans", object{
		"code": "inr-" + uuid.NewString()[:8], "name": "Rupees", "priceMinor": price, "currency": "INR", "interval": "month", "active": true,
	})).into(t, &plan)
	admin.want(201, admin.post(billingAdmin+"/subscriptions", object{"teamId": o.team, "planId": plan.ID}))
	return admin.invoice(o.id(t, `SELECT id FROM invoices WHERE team_id = $1 ORDER BY created_at DESC LIMIT 1`, o.team))
}

func (o online) charges(t *testing.T, invoice uuid.UUID) string {
	t.Helper()
	var all string
	if err := o.db.Pool.QueryRow(t.Context(), `SELECT COALESCE(string_agg(status || ' ' || attempt, ', ' ORDER BY attempt), '')
		FROM checkouts WHERE invoice_id = $1 AND kind = 'charge'`, invoice).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

func TestACardIsSavedAndCharged(t *testing.T) {
	needs(t, "billing")
	o := charging(t)
	admin, owner, member := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com"), o.signedInAs(t, "member@example.com")
	if v := owner.autopay(o.team); !v.Available || v.Active != nil || v.Waiting != nil {
		t.Fatalf("%+v", v)
	}
	member.want(403, member.post(autopayAt(o.team), object{"contact": "9800000042", "maxAmountMinor": 500000}))
	outsider := o.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.get(autopayAt(o.team)))
	refusedWith(t, owner.post(autopayAt(o.team), object{"contact": "me", "maxAmountMinor": 500000}), 422, "contact", "mobile")
	refusedWith(t, owner.post(autopayAt(o.team), object{"contact": "9800000042", "maxAmountMinor": 99}), 422, "maxAmountMinor", "INR 1.00")

	owner.want(201, owner.post(autopayAt(o.team), object{"contact": "9800000042", "maxAmountMinor": 500000}))
	if v := owner.autopay(o.team); v.Waiting == nil || v.Waiting.Status != "pending" || v.Waiting.URL == "" {
		t.Fatalf("%+v", v.Waiting)
	}
	// The page to save a card on is for those who may save one.
	o.exec(t, `UPDATE team_member_roles SET role_id = $1 WHERE member_id = $2`, o.teamAdminRole, o.member)
	o.worker(t)
	if v := owner.autopay(o.team); v.Active != nil {
		t.Fatal("a card nobody saved is in use")
	}
	page := o.razor.saveCard(t)
	asked := page.asked
	registration := asked["subscription_registration"].(map[string]any)
	if asked["type"] != "link" || asked["amount"] != float64(100) || registration["method"] != "card" ||
		registration["max_amount"] != float64(500000) || asked["email_notify"] != false || asked["customer"].(map[string]any)["contact"] != "9800000042" {
		t.Errorf("asked %v", asked)
	}
	o.sent(t)
	// Coming back from the page asks at once.
	owner.want(200, owner.post(autopayAt(o.team, "/check"), nil))
	o.exec(t, `UPDATE payment_methods SET checked_at = now() - interval '1 minute'`)
	owner.want(200, owner.post(autopayAt(o.team, "/check"), nil))
	v := owner.autopay(o.team)
	if v.Active == nil || v.Active.Label != "Visa •••• 1111" || v.Active.URL != "" || v.Waiting != nil {
		t.Fatalf("%+v %+v", v.Active, v.Waiting)
	}
	// The rupee that proved the card goes back, once.
	o.worker(t)
	o.worker(t)
	if len(o.razor.refunds) != 1 || o.razor.refunds[0].PaymentID != page.PaymentID || o.razor.refunds[0].Amount != 100 {
		t.Errorf("refunds: %+v", o.razor.refunds)
	}

	// A plan billed now is charged to it: asked once, counted when the money has come.
	invoice := o.monthly(t, admin, 49000)
	standing(t, invoice, "pending", 0, 0, 49000)
	// Nobody can open a page meanwhile.
	refusedWith(t, owner.post(payAt(o.team, invoice.ID), nil), 409, "", "saved card")
	o.worker(t)
	o.worker(t)
	if o.razor.debits != 1 {
		t.Fatalf("%d charges asked", o.razor.debits)
	}
	standing(t, admin.invoice(invoice.ID), "pending", 0, 0, 49000)
	o.razor.decide("captured")
	var order string
	if err := o.db.Pool.QueryRow(t.Context(), `SELECT link_id FROM checkouts WHERE invoice_id = $1`, invoice.ID).Scan(&order); err != nil {
		t.Fatal(err)
	}
	news := object{"payment": object{"entity": object{"id": "pay_ignored", "order_id": order, "amount": 1, "currency": "INR", "status": "captured"}}}
	if r := o.post(t, hookSecret, "payment.captured", news); r.status != 204 {
		t.Fatalf("callback: %d %s", r.status, r.raw)
	}
	o.post(t, hookSecret, "payment.captured", news)
	o.worker(t)
	// What the callback said of the amount was not believed: the provider was asked.
	standing(t, admin.invoice(invoice.ID), "paid", 49000, 0, 0)
	if got := o.charges(t, invoice.ID); got != "paid 1" || o.razor.debits != 1 {
		t.Errorf("%s, %d asked", got, o.razor.debits)
	}

	// A cut connection after asking charges nobody twice.
	o.razor.set(func() { o.razor.lose = true })
	second := o.monthly(t, admin, 20000)
	o.exec(t, `UPDATE checkouts SET check_at = now() WHERE invoice_id = $1`, second.ID)
	_ = billingOf(t, o.world).Reconcile(context.Background())
	o.razor.set(func() { o.razor.lose = false })
	before := o.razor.debits
	o.worker(t)
	o.worker(t)
	if o.razor.debits != before {
		t.Errorf("asked again: %d then %d", before, o.razor.debits)
	}

	// Removing it has the provider forget the card.
	owner.want(204, owner.remove(autopayAt(o.team), nil))
	if v := owner.autopay(o.team); v.Active != nil || len(o.razor.cards) != 0 {
		t.Errorf("%+v, cards %v", v.Active, o.razor.cards)
	}
	refusedWith(t, owner.remove(autopayAt(o.team), nil), 409, "", "no automatic payment")
}

func TestAChargeThatFailsIsTriedAgainAndThenLeft(t *testing.T) {
	needs(t, "billing")
	o := charging(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")
	o.savedCard(t, owner, 30000)

	// Above the limit nothing is asked, and the team is told.
	o.sent(t)
	large := o.monthly(t, admin, 40000)
	o.worker(t)
	if o.charges(t, large.ID) != "" || o.razor.debits != 0 {
		t.Errorf("above the limit: %s", o.charges(t, large.ID))
	}
	subjects := func() []string {
		out := []string{}
		for _, m := range o.sent(t) {
			out = append(out, m.Subject)
		}
		return out
	}
	if got := subjects(); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "above the automatic payment limit") }) {
		t.Errorf("told: %q", got)
	}

	o.razor.set(func() { o.razor.debitsAre = "failed" })
	invoice := o.monthly(t, admin, 10000)
	o.sent(t)
	for range 3 {
		o.worker(t) // asks
		o.worker(t) // learns it failed
	}
	if got := o.charges(t, invoice.ID); got != "failed 1, failed 2, failed 3" || o.razor.debits != 3 {
		t.Errorf("%s, %d asked", got, o.razor.debits)
	}
	if got := subjects(); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "Automatic payment failed") }) {
		t.Errorf("told: %q", got)
	}
	o.worker(t)
	if o.razor.debits != 3 {
		t.Errorf("tried a fourth time")
	}
	standing(t, admin.invoice(invoice.ID), "pending", 0, 0, 10000)
	// It can still be paid on a page.
	owner.want(201, owner.post(payAt(o.team, invoice.ID), nil))

	// A charge waiting for its day gives way to paying now.
	other := o.monthly(t, admin, 15000)
	o.worker(t)
	o.worker(t)
	if got := o.charges(t, other.ID); got != "failed 1, creating 2" {
		t.Fatalf("%s", got)
	}
	owner.want(201, owner.post(payAt(o.team, other.ID), nil))
	if got := o.charges(t, other.ID); got != "failed 1, cancelled 2" {
		t.Errorf("%s", got)
	}

	// A card the bank withdraws stops being used, and the team hears.
	o.razor.set(func() {
		for id := range o.razor.cards {
			o.razor.cards[id] = "cancelled"
		}
	})
	o.sent(t)
	o.worker(t)
	if v := owner.autopay(o.team); v.Active != nil || v.Waiting == nil || v.Waiting.Status != "failed" {
		t.Errorf("%+v %+v", v.Active, v.Waiting)
	}
	if got := subjects(); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "Automatic payment stopped") }) {
		t.Errorf("told: %q", got)
	}
}

func TestAutomaticPaymentEndsWithItsReasons(t *testing.T) {
	needs(t, "billing")
	o := charging(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")
	o.savedCard(t, owner, 500000)
	// Money for an invoice cancelled meanwhile is set aside, to be given back.
	invoice := o.monthly(t, admin, 10000)
	o.worker(t)
	admin.want(200, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))
	o.razor.decide("captured")
	o.worker(t)
	if left := admin.unapplied(); len(left.Items) != 1 || left.Items[0].AmountMinor != 10000 {
		t.Errorf("%+v", left)
	}
	// Archiving the team ends it.
	owner.want(200, owner.post(at(o.team, "/archive"), object{"currentPassword": password}))
	o.worker(t)
	if len(o.razor.cards) != 0 {
		t.Errorf("cards kept: %v", o.razor.cards)
	}

	// Without the account's permission there is nothing to set up.
	plain := takingMoney(t)
	them := plain.signedInAs(t, "owner@example.com")
	if v := them.autopay(plain.team); v.Available {
		t.Error("offered without being switched on")
	}
	refusedWith(t, them.post(autopayAt(plain.team), object{"contact": "9800000042", "maxAmountMinor": 500000}), 409, "", "not set up")
}

func TestAPageGivenUpIsStillWatched(t *testing.T) {
	needs(t, "billing")
	o := charging(t)
	owner := o.signedInAs(t, "owner@example.com")
	// A first page is begun and then replaced; the payer saves a card on the first all the same.
	owner.want(201, owner.post(autopayAt(o.team), object{"contact": "9800000042", "maxAmountMinor": 500000}))
	owner.want(201, owner.post(autopayAt(o.team), object{"contact": "9800000042", "maxAmountMinor": 600000}))
	var old string
	if err := o.db.Pool.QueryRow(t.Context(), `SELECT link_id FROM payment_methods WHERE status = 'removing'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	var card string
	o.razor.set(func() {
		page := o.razor.mandates[old]
		page.Status, page.PaymentID, page.CardID = "paid", "pay_late", "token_late"
		o.razor.cards[page.CardID], card = "confirmed", page.CardID
	})
	o.worker(t)
	// Its rupee goes back and its card is forgotten.
	if _, kept := o.razor.cards[card]; kept || len(o.razor.refunds) != 1 || o.razor.refunds[0].PaymentID != "pay_late" {
		t.Errorf("cards %v, refunds %+v", o.razor.cards, o.razor.refunds)
	}
	if v := owner.autopay(o.team); v.Active != nil || v.Waiting == nil || v.Waiting.MaxAmountMinor != 600000 {
		t.Errorf("%+v %+v", v.Active, v.Waiting)
	}
}

func TestTwoWorkersChargeOnce(t *testing.T) {
	needs(t, "billing")
	o := charging(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")
	o.savedCard(t, owner, 500000)
	o.monthly(t, admin, 10000)
	var running sync.WaitGroup
	for range 6 {
		running.Add(1)
		go func() {
			defer running.Done()
			_ = billingOf(t, o.world).Reconcile(context.Background())
		}()
	}
	running.Wait()
	o.worker(t)
	if o.razor.debits != 1 {
		t.Errorf("%d charges asked", o.razor.debits)
	}
}
