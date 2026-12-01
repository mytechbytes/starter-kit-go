package app_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"

	"starterkit/internal/app"
	"starterkit/internal/modules/billing"
	billingpg "starterkit/internal/modules/billing/postgres"
	billingwiring "starterkit/internal/modules/billing/wiring"
	"starterkit/internal/shared/principal"
)

func TestFromAPlanToPaymentAndRefund(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	root := a.signedInAs(t, "superadmin@example.com")
	root.want(200, root.change("PUT", billingAdmin+"/settings", object{
		"currency": "USD", "dueDays": 10, "tax": object{"label": "GST", "rateBps": 1800},
		"seller": object{"name": "Example Ltd", "address": "1 High Street", "taxId": "X1"},
	}))
	invoice := a.billed(t, admin, a.team)
	standing(t, invoice, "pending", 0, 0, 5782)
	if invoice.SubtotalMinor != 4900 || invoice.TaxMinor != 882 || invoice.TotalMinor != 5782 {
		t.Errorf("sums: %+v", invoice)
	}
	year := time.Now().UTC().Format("2006")
	if invoice.Number == nil || *invoice.Number != "INV-"+year+"-000001" {
		t.Errorf("number: %v", invoice.Number)
	}
	if want := time.Now().UTC().AddDate(0, 0, 10).Format(time.DateOnly); invoice.DueOn == nil || *invoice.DueOn != want {
		t.Errorf("due: %v, want %s", invoice.DueOn, want)
	}
	if invoice.BilledTo.Name != "Acme" || invoice.BilledTo.Email != "owner@example.com" || invoice.BilledFrom.Name != "Example Ltd" || len(invoice.Items) != 1 {
		t.Errorf("parties: %+v", invoice)
	}

	// More than is owed, another currency, nothing, and days that cannot be.
	refused := func(field string, change object) {
		t.Helper()
		body := cash(100)
		for k, v := range change {
			body[k] = v
		}
		r := admin.want(422, admin.post(invoiceAt(invoice.ID)+"/payments", body))
		if r.body.Error.Fields[field] == "" {
			t.Errorf("%v: %s", change, r.raw)
		}
	}
	refused("amountMinor", object{"amountMinor": 5783})
	refused("amountMinor", object{"amountMinor": 0})
	refused("amountMinor", object{"amountMinor": -100})
	refused("currency", object{"currency": "EUR"})
	refused("paidOn", object{"paidOn": time.Now().AddDate(0, 0, 3).Format(time.DateOnly)})
	refused("paidOn", object{"paidOn": "yesterday"})
	refused("status", object{"status": "refunded"})
	refused("idempotencyKey", object{"idempotencyKey": uuid.Nil})
	if n := a.count(t, `SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("%d payments after refusals", n)
	}

	first := admin.pay(invoice.ID, object{"amountMinor": 2000, "currency": "USD", "paidOn": today(), "status": "paid",
		"reference": "R-1", "notes": "at the desk", "idempotencyKey": uuid.New()})
	if first.Status != "paid" || first.Reference != "R-1" || first.Notes != "at the desk" || first.RecordedBy == "" {
		t.Errorf("payment: %+v", first)
	}
	standing(t, admin.invoice(invoice.ID), "partially_paid", 2000, 0, 3782)

	// Money awaited counts toward the limit and not toward what is paid.
	awaited := cash(3000)
	awaited["status"] = "pending"
	promise := admin.pay(invoice.ID, awaited)
	v := admin.invoice(invoice.ID)
	standing(t, v, "partially_paid", 2000, 0, 3782)
	if v.PendingMinor != 3000 {
		t.Errorf("pending: %d", v.PendingMinor)
	}
	refused("amountMinor", object{"amountMinor": 783})
	admin.want(200, admin.post(paymentAt(promise.ID)+"/settle", object{"status": "paid"}))
	admin.want(409, admin.post(paymentAt(promise.ID)+"/settle", object{"status": "paid"}))
	standing(t, admin.invoice(invoice.ID), "partially_paid", 5000, 0, 782)

	// One that fails leaves things as they were.
	awaited = cash(782)
	awaited["status"] = "pending"
	lost := admin.pay(invoice.ID, awaited)
	admin.want(200, admin.post(paymentAt(lost.ID)+"/settle", object{"status": "failed"}))
	standing(t, admin.invoice(invoice.ID), "partially_paid", 5000, 0, 782)
	admin.want(409, admin.post(paymentAt(lost.ID)+"/refund", object{"amountMinor": 1, "paidOn": today(), "idempotencyKey": uuid.New()}))

	last := admin.pay(invoice.ID, cash(782))
	standing(t, admin.invoice(invoice.ID), "paid", 5782, 0, 0)
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/payments", cash(1)))
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))

	// Refunds, each within its own payment. The invoice does not become owed again.
	admin.giveBack(first.ID, 500)
	standing(t, admin.invoice(invoice.ID), "paid", 5782, 500, 0)
	r := admin.want(422, admin.post(paymentAt(first.ID)+"/refund", object{"amountMinor": 1501, "paidOn": today(), "idempotencyKey": uuid.New()}))
	if !strings.Contains(r.raw, "USD 15.00") {
		t.Errorf("%s", r.raw)
	}
	back := admin.giveBack(first.ID, 1500)
	if back.Kind != "refund" {
		t.Errorf("%+v", back)
	}
	admin.want(409, admin.post(paymentAt(first.ID)+"/refund", object{"amountMinor": 1, "paidOn": today(), "idempotencyKey": uuid.New()}))
	admin.want(409, admin.post(paymentAt(back.ID)+"/refund", object{"amountMinor": 1, "paidOn": today(), "idempotencyKey": uuid.New()}))
	admin.giveBack(promise.ID, 3000)
	admin.giveBack(last.ID, 782)
	standing(t, admin.invoice(invoice.ID), "refunded", 5782, 5782, 0)

	// Once nothing is held, it can be withdrawn; its records are then closed.
	admin.want(200, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))
	admin.want(409, admin.post(paymentAt(back.ID)+"/cancel", object{"reason": "undo"}))
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/payments", cash(1)))
	if got := admin.invoice(invoice.ID).Status; got != "cancelled" {
		t.Errorf("status: %s", got)
	}
}

func TestMistakesAreCancelledNotErased(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	invoice := a.billed(t, admin, a.team)
	payment := admin.pay(invoice.ID, cash(4900))
	refund := admin.giveBack(payment.ID, 4900)
	standing(t, admin.invoice(invoice.ID), "refunded", 4900, 4900, 0)

	admin.want(422, admin.post(paymentAt(refund.ID)+"/cancel", object{"reason": " "}))
	admin.want(409, admin.post(paymentAt(payment.ID)+"/cancel", object{"reason": "wrong invoice"}))
	// The refund was the mistake: the payment is whole again.
	var cancelled paymentView
	admin.want(200, admin.post(paymentAt(refund.ID)+"/cancel", object{"reason": "typed twice"})).into(t, &cancelled)
	if cancelled.Status != "cancelled" || cancelled.CancelReason != "typed twice" {
		t.Errorf("%+v", cancelled)
	}
	v := admin.invoice(invoice.ID)
	standing(t, v, "paid", 4900, 0, 0)
	if len(v.Payments) != 2 || v.Payments[0].Status != "paid" || v.Payments[0].RefundedMinor != 0 {
		t.Errorf("%+v", v.Payments)
	}
	// Then the payment.
	admin.want(200, admin.post(paymentAt(payment.ID)+"/cancel", object{"reason": "wrong invoice"}))
	admin.want(409, admin.post(paymentAt(payment.ID)+"/cancel", object{"reason": "again"}))
	standing(t, admin.invoice(invoice.ID), "pending", 0, 0, 4900)

	// An awaited payment holds an invoice open until it is cancelled.
	body := cash(100)
	body["status"] = "pending"
	promise := admin.pay(invoice.ID, body)
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))
	admin.want(200, admin.post(paymentAt(promise.ID)+"/cancel", object{"reason": "will not come"}))
	admin.want(200, admin.post(invoiceAt(invoice.ID)+"/cancel", nil))
	if n := a.count(t, `SELECT count(*) FROM payments`); n != 3 {
		t.Errorf("%d records", n)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'billing.payment_cancelled'`); n != 3 {
		t.Errorf("%d audited", n)
	}
}

func TestAPaymentSentAgainIsRecordedOnce(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	invoice := a.billed(t, admin, a.team)
	other := a.billed(t, admin, a.globex)

	body := cash(1000)
	first := admin.pay(invoice.ID, body)
	if again := admin.pay(invoice.ID, body); again.ID != first.ID {
		t.Errorf("recorded again: %v %v", first.ID, again.ID)
	}
	admin.want(409, admin.post(invoiceAt(other.ID)+"/payments", body))
	body["amountMinor"] = 1001
	admin.want(409, admin.post(invoiceAt(invoice.ID)+"/payments", body))
	standing(t, admin.invoice(invoice.ID), "partially_paid", 1000, 0, 3900)

	refund := object{"amountMinor": 400, "paidOn": today(), "idempotencyKey": uuid.New()}
	var one, two paymentView
	admin.want(201, admin.post(paymentAt(first.ID)+"/refund", refund)).into(t, &one)
	admin.want(201, admin.post(paymentAt(first.ID)+"/refund", refund)).into(t, &two)
	if one.ID != two.ID {
		t.Errorf("refunded twice")
	}
	standing(t, admin.invoice(invoice.ID), "partially_paid", 1000, 400, 3900)

	// All at once: the same request records once, and different ones never take more than is owed.
	statuses := func(bodies []object) []int {
		out := make([]int, len(bodies))
		var wg sync.WaitGroup
		for i, body := range bodies {
			wg.Go(func() { out[i] = admin.post(invoiceAt(other.ID)+"/payments", body).status })
		}
		wg.Wait()
		slices.Sort(out)
		return out
	}
	same := cash(900)
	if got := statuses([]object{same, same, same, same, same, same}); got[0] != 201 || got[5] != 201 {
		t.Errorf("the same at once: %v", got)
	}
	standing(t, admin.invoice(other.ID), "partially_paid", 900, 0, 4000)
	got := statuses([]object{cash(4000), cash(4000), cash(4000), cash(4000), cash(4000), cash(4000)})
	if !slices.Equal(got, []int{201, 409, 409, 409, 409, 409}) {
		t.Errorf("different at once: %v", got)
	}
	standing(t, admin.invoice(other.ID), "paid", 4900, 0, 0)

	// Refunds at once stay within the payment.
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			admin.post(paymentAt(first.ID)+"/refund", object{"amountMinor": 200, "paidOn": today(), "idempotencyKey": uuid.New()})
		})
	}
	wg.Wait()
	// What was never paid is still owed.
	standing(t, admin.invoice(invoice.ID), "partially_paid", 1000, 1000, 3900)
}

func TestAnIssuedInvoiceIsFixed(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")

	var v invoiceView
	admin.want(201, admin.post(billingAdmin+"/invoices", draft(a.team, 1500))).into(t, &v)
	if v.Status != "draft" || v.Number != nil || v.TotalMinor != 3000 || v.OutstandingMinor != 0 {
		t.Errorf("draft: %+v", v)
	}
	// The team knows nothing of a draft, and nothing can be paid against it.
	mine := at(a.team, "/billing/invoices/", v.ID.String())
	owner.want(404, owner.get(mine))
	owner.want(404, owner.get(mine+"/pdf"))
	var list struct{ Total int }
	owner.want(200, owner.get(at(a.team, "/billing/invoices"))).into(t, &list)
	if list.Total != 0 {
		t.Errorf("a team saw %d drafts", list.Total)
	}
	owner.want(422, owner.get(at(a.team, "/billing/invoices?status=draft")))
	admin.want(409, admin.post(invoiceAt(v.ID)+"/payments", cash(100)))

	admin.want(200, admin.patch(invoiceAt(v.ID), draft(a.team, 2000))).into(t, &v)
	if v.TotalMinor != 4000 {
		t.Errorf("changed: %d", v.TotalMinor)
	}
	// Two at once: one invoice, one number.
	var wg sync.WaitGroup
	got := make([]int, 4)
	for i := range got {
		wg.Go(func() { got[i] = admin.post(invoiceAt(v.ID)+"/issue", nil).status })
	}
	wg.Wait()
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 409, 409, 409}) {
		t.Errorf("issued at once: %v", got)
	}
	issued := admin.invoice(v.ID)
	admin.want(409, admin.patch(invoiceAt(v.ID), draft(a.team, 1)))
	owner.want(200, owner.get(mine))

	// Numbers follow on, whatever was drafted or refused between.
	var second invoiceView
	admin.want(201, admin.post(billingAdmin+"/invoices", draft(a.globex, 100))).into(t, &second)
	admin.want(200, admin.post(invoiceAt(second.ID)+"/issue", nil)).into(t, &second)
	if !strings.HasSuffix(*issued.Number, "-000001") || !strings.HasSuffix(*second.Number, "-000002") {
		t.Errorf("numbers: %s %s", *issued.Number, *second.Number)
	}

	// A later change of settings or of the team's name leaves it as it was.
	root := a.signedInAs(t, "superadmin@example.com")
	root.want(200, root.change("PUT", billingAdmin+"/settings", object{
		"currency": "EUR", "dueDays": 1, "tax": object{"label": "VAT", "rateBps": 2000}, "seller": object{"name": "New Name"},
	}))
	owner.want(200, owner.patch(at(a.team), object{"name": "Acme Two", "description": ""}))
	if now := admin.invoice(v.ID); now.TotalMinor != issued.TotalMinor || now.BilledFrom != issued.BilledFrom || now.BilledTo != issued.BilledTo {
		t.Errorf("changed after issue: %+v", now)
	}

	// The database itself refuses.
	payment := admin.pay(v.ID, cash(100))
	for _, statement := range []string{
		`UPDATE invoices SET total_minor = total_minor + 1, subtotal_minor = subtotal_minor + 1 WHERE id = '` + v.ID.String() + `'`,
		`UPDATE invoices SET number = 'INV-1999-000001' WHERE id = '` + v.ID.String() + `'`,
		`UPDATE invoices SET status = 'draft' WHERE id = '` + v.ID.String() + `'`,
		`UPDATE invoices SET paid_minor = total_minor + 1 WHERE id = '` + v.ID.String() + `'`,
		`UPDATE invoice_items SET amount_minor = 1 WHERE invoice_id = '` + v.ID.String() + `'`,
		`DELETE FROM invoice_items WHERE invoice_id = '` + v.ID.String() + `'`,
		`DELETE FROM invoices WHERE id = '` + v.ID.String() + `'`,
		`UPDATE payments SET amount_minor = 1 WHERE id = '` + payment.ID.String() + `'`,
		`UPDATE payments SET invoice_id = '` + second.ID.String() + `', team_id = '` + a.globex.String() + `' WHERE id = '` + payment.ID.String() + `'`,
		`DELETE FROM payments WHERE id = '` + payment.ID.String() + `'`,
		`TRUNCATE payments`,
		`TRUNCATE invoices CASCADE`,
	} {
		if _, err := a.db.Pool.Exec(t.Context(), statement); err == nil {
			t.Errorf("allowed: %s", statement)
		}
	}
	// What has been withdrawn stays withdrawn.
	admin.want(200, admin.post(paymentAt(payment.ID)+"/cancel", object{"reason": "mistake"}))
	admin.want(200, admin.post(invoiceAt(v.ID)+"/cancel", nil))
	for _, statement := range []string{
		`UPDATE payments SET status = 'paid' WHERE id = '` + payment.ID.String() + `'`,
		`UPDATE invoices SET status = 'pending' WHERE id = '` + v.ID.String() + `'`,
	} {
		if _, err := a.db.Pool.Exec(t.Context(), statement); err == nil {
			t.Errorf("allowed: %s", statement)
		}
	}
}

func TestWhatCannotBeBilled(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	refused := func(r reply, field string) {
		t.Helper()
		if r.status != 422 || r.body.Error.Fields[field] == "" {
			t.Errorf("%s: %d %s", field, r.status, r.raw)
		}
	}
	line := func(quantity, price int64) object {
		return object{"teamId": a.team, "currency": "USD", "items": []object{{"description": "x", "quantity": quantity, "unitAmountMinor": price}}}
	}
	refused(admin.post(billingAdmin+"/invoices", line(0, 1)), "items.0.quantity")
	refused(admin.post(billingAdmin+"/invoices", line(1, -1)), "items.0.unitAmountMinor")
	// Multiplied, this would wrap round to something small.
	refused(admin.post(billingAdmin+"/invoices", line(4, 1<<62)), "items.0.unitAmountMinor")
	refused(admin.post(billingAdmin+"/invoices", line(100_000, billing.MaxAmount)), "items.0.unitAmountMinor")
	body := line(1, billing.MaxAmount)
	body["taxRateBps"] = 1
	refused(admin.post(billingAdmin+"/invoices", body), "items")
	body = line(1, 100)
	body["currency"] = "XXX"
	refused(admin.post(billingAdmin+"/invoices", body), "currency")
	body = line(1, 100)
	body["teamId"] = uuid.New()
	refused(admin.post(billingAdmin+"/invoices", body), "teamId")
	body = line(1, 100)
	body["dueOn"] = "2001-01-01"
	refused(admin.post(billingAdmin+"/invoices", body), "dueOn")
	refused(admin.post(billingAdmin+"/invoices", object{"teamId": a.team, "currency": "USD", "items": []object{}}), "items")

	var free invoiceView
	admin.want(201, admin.post(billingAdmin+"/invoices", line(1, 0))).into(t, &free)
	admin.want(409, admin.post(invoiceAt(free.ID)+"/issue", nil))

	plan := object{"code": "gold", "name": "Gold", "priceMinor": 100, "currency": "USD", "interval": "month", "active": true}
	admin.want(201, admin.post(billingAdmin+"/plans", plan))
	refused(admin.post(billingAdmin+"/plans", plan), "code")
	for field, value := range map[string]any{"code": "Not Good", "name": "", "priceMinor": -1, "currency": "usd", "interval": "week"} {
		body := object{"code": "silver", "name": "Silver", "priceMinor": 1, "currency": "USD", "interval": "month", "active": true}
		body[field] = value
		refused(admin.post(billingAdmin+"/plans", body), field)
	}

	subscribe := func(team, plan uuid.UUID, starts string) reply {
		return admin.post(billingAdmin+"/subscriptions", object{"teamId": team, "planId": plan, "startsOn": starts})
	}
	gold := a.id(t, `SELECT id FROM plans WHERE code = 'gold'`)
	refused(subscribe(a.team, uuid.New(), ""), "planId")
	refused(subscribe(uuid.New(), gold, ""), "teamId")
	refused(subscribe(a.team, gold, time.Now().AddDate(0, 0, 2).Format(time.DateOnly)), "startsOn")
	refused(subscribe(a.team, gold, time.Now().AddDate(0, 0, -40).Format(time.DateOnly)), "startsOn")
	// A plan withdrawn takes nobody new.
	old := admin.plan("old", 100, "month")
	admin.want(200, admin.patch(billingAdmin+"/plans/"+old.String(), object{"name": "Old", "priceMinor": 100, "currency": "USD", "interval": "month", "active": false}))
	refused(subscribe(a.team, old, ""), "planId")

	admin.want(201, subscribe(a.team, gold, ""))
	admin.want(409, subscribe(a.team, gold, ""))
	if n := a.count(t, `SELECT count(*) FROM subscriptions WHERE team_id = $1`, a.team); n != 1 {
		t.Errorf("%d subscriptions", n)
	}
	// Changing plan ends the one before; there is never more than one.
	admin.want(201, subscribe(a.team, admin.plan("platinum", 900, "year"), ""))
	if n := a.count(t, `SELECT count(*) FROM subscriptions WHERE team_id = $1 AND status = 'active'`, a.team); n != 1 {
		t.Errorf("%d running", n)
	}
	root := a.signedInAs(t, "superadmin@example.com")
	for _, settings := range []object{
		{"currency": "BTC", "dueDays": 1, "tax": object{"label": "", "rateBps": 0}, "seller": object{"name": ""}},
		{"currency": "USD", "dueDays": 400, "tax": object{"label": "", "rateBps": 0}, "seller": object{"name": ""}},
		{"currency": "USD", "dueDays": 1, "tax": object{"label": "", "rateBps": 10001}, "seller": object{"name": ""}},
	} {
		root.want(422, root.change("PUT", billingAdmin+"/settings", settings))
	}
}

// later is billing as it will be after some time, over the same database.
func later(w world, ahead func(time.Time) time.Time) *billing.Service {
	return billing.NewService(billing.Options{
		TX: w.db, Repository: billingpg.NewRepository(w.db), Notices: w.modules.Notifier, Readers: w.modules.Authorizer,
		Workspace: w.modules.Settings, Auditor: w.modules.Audit, Features: w.modules.Features, Now: func() time.Time { return ahead(time.Now()) },
	})
}

func days(n int) func(time.Time) time.Time {
	return func(t time.Time) time.Time { return t.AddDate(0, 0, n) }
}

func run(t *testing.T, service *billing.Service) {
	t.Helper()
	if err := service.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTimeBringsNewInvoicesAndWarnings(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")
	monthly := admin.plan("monthly", 1000, "month")
	admin.want(201, admin.post(billingAdmin+"/subscriptions", object{"teamId": a.team, "planId": monthly}))
	admin.want(201, admin.post(billingAdmin+"/subscriptions", object{"teamId": a.globex, "planId": admin.plan("once", 500, "once")}))
	invoices := func(team uuid.UUID) int { return a.count(t, `SELECT count(*) FROM invoices WHERE team_id = $1`, team) }
	warned := func() int {
		return len(slices.DeleteFunc(owner.events(), func(e string) bool { return e != "billing.invoice_overdue" }))
	}

	run(t, billingOf(t, a.world))
	run(t, later(a.world, days(14))) // due that day, and not yet late
	if invoices(a.team) != 1 || warned() != 0 {
		t.Fatalf("early: %d invoices, %d warnings", invoices(a.team), warned())
	}
	// Runs at once, and again the next day: one warning.
	late := later(a.world, days(15))
	var warning sync.WaitGroup
	for range 4 {
		warning.Go(func() {
			if err := late.Run(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	warning.Wait()
	run(t, later(a.world, days(16)))
	if got := warned(); got != 1 {
		t.Errorf("%d warnings", got)
	}
	var list struct{ Items []invoiceView }
	admin.want(200, admin.get(billingAdmin+"/invoices?status=pending")).into(t, &list)
	if len(list.Items) != 2 {
		t.Errorf("%+v", list)
	}

	// The price of the plan changes; those on it keep theirs.
	admin.want(200, admin.patch(billingAdmin+"/plans/"+monthly.String(), object{"name": "Monthly", "priceMinor": 9999, "currency": "USD", "interval": "month", "active": true}))
	next := later(a.world, func(now time.Time) time.Time { return now.AddDate(0, 1, 2) })
	run(t, next)
	run(t, next)
	if invoices(a.team) != 2 || invoices(a.globex) != 1 {
		t.Fatalf("after a month: %d, %d", invoices(a.team), invoices(a.globex))
	}
	if n := a.count(t, `SELECT count(*) FROM invoices WHERE team_id = $1 AND total_minor = 1000`, a.team); n != 2 {
		t.Errorf("price moved: %d", n)
	}

	// Months missed are each billed, however many runs there are at once.
	much := later(a.world, func(now time.Time) time.Time { return now.AddDate(0, 4, 2) })
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := much.Run(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := invoices(a.team); got != 5 {
		t.Errorf("after four months: %d invoices", got)
	}
	if n := a.count(t, `SELECT count(*) FROM (SELECT period_start FROM invoices WHERE team_id = $1 GROUP BY period_start HAVING count(*) > 1) x`, a.team); n != 0 {
		t.Errorf("%d periods billed twice", n)
	}

	// A period found billed already is passed over, and the ones after it are still billed.
	a.exec(t, `UPDATE subscriptions SET period_start = started_on, period_end = (started_on + interval '1 month')::date WHERE team_id = $1`, a.team)
	run(t, later(a.world, func(now time.Time) time.Time { return now.AddDate(0, 5, 2) }))
	if got := invoices(a.team); got != 6 {
		t.Errorf("after going over billed months: %d invoices", got)
	}

	// A plan ended brings nothing more.
	admin.want(204, admin.post(billingAdmin+"/subscriptions/"+a.id(t, `SELECT id FROM subscriptions WHERE team_id = $1`, a.team).String()+"/cancel", nil))
	run(t, later(a.world, days(400)))
	if got := invoices(a.team); got != 6 {
		t.Errorf("billed after the end: %d", got)
	}
}

func TestEndingATeamEndsItsPlan(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")
	plan := admin.plan("monthly", 1000, "month")
	subscribe := func() reply {
		return admin.post(billingAdmin+"/subscriptions", object{"teamId": a.team, "planId": plan})
	}
	running := func() int { return a.count(t, `SELECT count(*) FROM subscriptions WHERE status = 'active'`) }
	admin.want(201, subscribe())

	owner.want(200, owner.post(at(a.team, "/archive"), nil))
	if running() != 0 {
		t.Errorf("an archived team is still on a plan")
	}
	if r := admin.want(422, subscribe()); r.body.Error.Fields["teamId"] == "" {
		t.Errorf("%s", r.raw)
	}
	// It can still see, and be asked for, what it owes.
	var list struct{ Total int }
	owner.want(200, owner.get(at(a.team, "/billing/invoices"))).into(t, &list)
	if list.Total != 1 {
		t.Errorf("%d invoices", list.Total)
	}
	owner.want(200, owner.post(at(a.team, "/restore"), nil))
	if running() != 0 {
		t.Errorf("restoring started a plan")
	}
	admin.want(201, subscribe())
	owner.want(204, owner.remove(at(a.team), object{"currentPassword": password}))
	if running() != 0 {
		t.Errorf("a deleted team is still on a plan")
	}
	// Its records stay, and it can still be marked as paid.
	id := a.id(t, `SELECT id FROM invoices ORDER BY number LIMIT 1`)
	admin.pay(id, cash(1000))
	standing(t, admin.invoice(id), "paid", 1000, 0, 0)
}

func TestWhoMaySeeAndChangeBilling(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")
	invoice := a.billed(t, admin, a.team)
	theirs := a.billed(t, admin, a.globex)
	secret := cash(100)
	secret["notes"] = "private remark"
	payment := admin.pay(invoice.ID, secret)
	elsewhere := cash(100)
	elsewhere["reference"] = "GLOBEX-RECEIPT"
	foreign := admin.pay(theirs.ID, elsewhere)

	// Nothing of administration opens to someone without the platform's permission, whatever they are in a team.
	for _, b := range []*browser{owner, a.signedInAs(t, "member@example.com")} {
		for _, path := range []string{"/summary", "/teams", "/plans", "/subscriptions", "/invoices", "/payments", "/settings",
			"/invoices/" + invoice.ID.String(), "/invoices/" + invoice.ID.String() + "/pdf"} {
			b.want(403, b.get(billingAdmin+path))
		}
		b.want(403, b.post(billingAdmin+"/invoices/"+invoice.ID.String()+"/payments", cash(1)))
		b.want(403, b.post(paymentAt(payment.ID)+"/cancel", object{"reason": "x"}))
		b.want(403, b.post(billingAdmin+"/plans", object{}))
		b.want(403, b.post(billingAdmin+"/subscriptions", object{}))
	}
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.get(billingAdmin+"/invoices"))
	anonymous.want(401, anonymous.get("/api/v1/billing/plans"))
	for _, path := range []string{"/summary", "/teams", "/plans", "/subscriptions", "/invoices", "/payments", "/settings"} {
		admin.want(200, admin.get(billingAdmin+path))
	}
	// An administrator reads the installation's settings and does not change them.
	admin.want(403, admin.change("PUT", billingAdmin+"/settings", object{}))

	// An id of another team leads nowhere through one's own.
	owner.want(404, owner.get(at(a.team, "/billing/invoices/", theirs.ID.String())))
	owner.want(404, owner.get(at(a.team, "/billing/invoices/", theirs.ID.String(), "/pdf")))
	owner.want(404, owner.get(at(a.team, "/billing/invoices/not-an-id")))
	// Nor can a filter widen what a team sees.
	for _, path := range []string{"/billing/invoices?teamId=" + a.globex.String(), "/billing/payments?teamId=" + a.globex.String(),
		"/billing/payments?invoiceId=" + theirs.ID.String(), "/billing/invoices?q=Globex"} {
		r := owner.want(200, owner.get(at(a.team, path)))
		if strings.Contains(r.raw, theirs.ID.String()) || strings.Contains(r.raw, foreign.ID.String()) || strings.Contains(r.raw, "Globex") ||
			strings.Contains(r.raw, "GLOBEX") {
			t.Errorf("%s: %s", path, r.raw)
		}
	}

	// A team is not told what administrators wrote.
	mine := at(a.team, "/billing/invoices/", invoice.ID.String())
	for _, path := range []string{mine, at(a.team, "/billing/payments")} {
		r := owner.want(200, owner.get(path))
		if strings.Contains(r.raw, "private remark") || strings.Contains(r.raw, "Priya") {
			t.Errorf("%s: %s", path, r.raw)
		}
	}

	// Each permission opens its own part.
	member := a.signedInAs(t, "member@example.com")
	give := func(name string, permissions ...string) {
		role := a.customRole(t, owner, name, permissions...)
		owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": role}))
	}
	give("Plan reader", "team:billing.subscription.read")
	var summary struct {
		Subscription *struct{ PlanName string }
		Balances     []struct{ OutstandingMinor int64 }
	}
	member.want(200, member.get(at(a.team, "/billing"))).into(t, &summary)
	if summary.Subscription == nil || summary.Balances != nil {
		t.Errorf("%+v", summary)
	}
	member.want(403, member.get(mine))
	member.want(403, member.get(at(a.team, "/billing/payments")))

	give("Invoice reader", "team:billing.invoice.read")
	var v invoiceView
	member.want(200, member.get(mine)).into(t, &v)
	if v.Payments != nil {
		t.Errorf("payments shown: %+v", v.Payments)
	}
	member.want(403, member.get(at(a.team, "/billing")))
	member.want(403, member.get(at(a.team, "/billing/payments")))

	give("Both", "team:billing.invoice.read", "team:billing.payment.read", "team:billing.subscription.read")
	member.want(200, member.get(mine)).into(t, &v)
	if len(v.Payments) != 1 {
		t.Errorf("payments: %+v", v.Payments)
	}
	member.want(200, member.get(at(a.team, "/billing"))).into(t, &summary)
	if len(summary.Balances) != 1 || summary.Balances[0].OutstandingMinor != 4800 {
		t.Errorf("balance: %+v", summary.Balances)
	}
}

func TestThoseWhoSeeInvoicesHearOfThem(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")
	teamAdmin := a.signedInAs(t, "teamadmin@example.com")
	member := a.signedInAs(t, "member@example.com")
	a.sent(t)
	invoice := a.billed(t, admin, a.team)
	for _, b := range []*browser{owner, teamAdmin} {
		got := b.events()
		for _, want := range []string{"billing.subscription_started", "billing.invoice_issued"} {
			if !slices.Contains(got, want) {
				t.Errorf("not told of %s: %v", want, got)
			}
		}
	}
	for _, who := range []*browser{member, admin} {
		if got := who.events(); slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, "billing.") }) {
			t.Errorf("told someone who does not see invoices: %v", got)
		}
	}
	var issued string
	for _, m := range a.sent(t) {
		if m.To == "owner@example.com" && strings.Contains(m.Subject, *invoice.Number) {
			issued = m.Text
		}
	}
	if !strings.Contains(issued, "USD 49.00") || !strings.Contains(issued, a.url+"/teams/"+a.team.String()+"/billing/invoices/"+invoice.ID.String()) {
		t.Errorf("email: %q", issued)
	}
	admin.pay(invoice.ID, cash(4900))
	if got := owner.events(); !slices.Contains(got, "billing.payment_received") {
		t.Errorf("%v", got)
	}
}

func TestInvoicesAreDownloadedAsPDF(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	owner := a.signedInAs(t, "owner@example.com")
	invoice := a.billed(t, admin, a.team)
	check := func(r reply, name string) {
		t.Helper()
		if r.status != 200 || r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix([]byte(r.raw), []byte("%PDF-")) {
			t.Fatalf("%d %s", r.status, r.header)
		}
		if got := r.header.Get("Content-Disposition"); got != "attachment; filename="+name {
			t.Errorf("disposition: %q", got)
		}
	}
	check(owner.get(at(a.team, "/billing/invoices/", invoice.ID.String(), "/pdf")), *invoice.Number+".pdf")
	check(admin.get(invoiceAt(invoice.ID)+"/pdf"), *invoice.Number+".pdf")
	var v invoiceView
	admin.want(201, admin.post(billingAdmin+"/invoices", draft(a.team, 1))).into(t, &v)
	check(admin.get(invoiceAt(v.ID)+"/pdf"), "draft-invoice.pdf")

	// Its words are in the language asked for, or else the reader's own. The title says which.
	mine := at(a.team, "/billing/invoices/", invoice.ID.String(), "/pdf")
	titled := func(r reply, word string) {
		t.Helper()
		check(r, *invoice.Number+".pdf")
		title := []byte{0xfe, 0xff}
		for _, unit := range utf16.Encode([]rune(word + " " + *invoice.Number)) {
			title = append(title, byte(unit>>8), byte(unit))
		}
		// Within a PDF's text these bytes are written after a backslash.
		written := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`, "\r", `\r`).Replace(string(title))
		if !strings.Contains(r.raw, written) {
			t.Errorf("the document is not titled %q", word)
		}
	}
	titled(owner.get(mine), "Invoice")
	titled(owner.get(mine+"?language=hi"), "इनवॉइस")
	titled(owner.get(mine+"?language=tlh"), "Invoice")
	owner.want(204, owner.change("PUT", "/api/v1/profile/language", object{"language": "hi"}))
	titled(owner.get(mine), "इनवॉइस")
	titled(owner.get(mine+"?language=en"), "Invoice")
	// Another reader of the same invoice has their own language.
	titled(admin.get(invoiceAt(invoice.ID)+"/pdf"), "Invoice")
}

func TestSampleBilling(t *testing.T) {
	needs(t, "billing")
	w := seeded(t)
	w.sent(t)
	for range 2 {
		if err := app.SeedModules(context.Background(), w.db, w.modules); err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM plans`: 3, `SELECT count(*) FROM subscriptions`: 1,
		`SELECT count(*) FROM invoices WHERE status = 'partially_paid'`: 1, `SELECT count(*) FROM payments`: 1,
		`SELECT count(*) FROM notifications WHERE category = 'billing'`: 0,
	} {
		if got := w.count(t, query); got != want {
			t.Errorf("%s: %d, want %d", query, got, want)
		}
	}
	if got := w.sent(t); len(got) != 0 {
		t.Errorf("sample data sent %d messages", len(got))
	}
	// Silence is the sample data's alone.
	ctx := principal.With(context.Background(), principal.Principal{UserID: w.user(t, "superadmin@example.com")})
	if _, err := billingOf(t, w).CreateDraft(ctx, w.team(t, "Globex"), billing.DraftInput{
		Currency: "USD", Items: []billing.Item{{Description: "x", Quantity: 1, UnitMinor: 1}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBillingSwitchedOff(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	// A monthly plan, whose next period begins while billing is off.
	root.want(201, root.post(billingAdmin+"/subscriptions", object{"teamId": a.team, "planId": root.plan("monthly", 1000, "month")}))
	invoices := func() int { return a.count(t, `SELECT count(*) FROM invoices WHERE team_id = $1`, a.team) }
	before := invoices()
	nextMonth := later(a.world, days(40))
	owner.want(200, owner.get(at(a.team, "/billing")))

	root.switchFeature("billing", false)
	for _, r := range []reply{
		owner.get(at(a.team, "/billing")), owner.get(at(a.team, "/billing/invoices")), owner.get("/api/v1/billing/plans"),
		root.get(billingAdmin + "/invoices"), root.post(billingAdmin+"/plans", object{}),
	} {
		switchedOff(t, r)
	}
	run(t, nextMonth)
	if n := invoices(); n != before {
		t.Errorf("billed while off: %d, had %d", n, before)
	}
	if r := root.want(200, root.get(adminAll+"/dashboard")); strings.Contains(r.raw, `"payments":[`) {
		t.Errorf("the dashboard still shows payments: %s", r.raw)
	}
	// A team can still be put away: what ends with it ends.
	owner.want(200, owner.get(at(a.team)))

	root.switchFeature("billing", true)
	owner.want(200, owner.get(at(a.team, "/billing")))
	run(t, nextMonth)
	if n := invoices(); n != before+1 {
		t.Errorf("what fell due was not billed afterwards: %d, had %d", n, before)
	}
}

// billingOf is the service of the billing module in a built application.
func billingOf(t *testing.T, w world) *billing.Service {
	t.Helper()
	for _, part := range w.modules.Added {
		if keeper, ok := part.Plans.(billingwiring.Keeper); ok {
			return keeper.Service
		}
	}
	t.Fatal("no billing was made")
	return nil
}
