package app_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type subscriptionView struct {
	ID           uuid.UUID
	PeriodStart  string
	PeriodEnd    *string
	TrialEndsOn  *string
	CouponCode   string
	DiscountLeft *int
}

type moneyView struct {
	invoiceView
	DiscountMinor int64
	DiscountLabel string
	CreditedMinor int64
	TaxLabel      string
	TaxLines      []struct {
		Label   string
		RateBps int
		Minor   int64
	}
	PlaceOfSupply, TaxCode, TaxNote string
	CreditNotes                     []struct {
		ID                                                uuid.UUID
		Number, Reason                                    string
		TotalMinor, TaxMinor, ForgivenMinor, BalanceMinor int64
	}
	AppliedCredit []struct {
		CreditNoteNumber string
		AmountMinor      int64
	}
}

func (b *browser) money(invoice uuid.UUID) moneyView {
	b.t.Helper()
	var v moneyView
	b.want(200, b.get(invoiceAt(invoice))).into(b.t, &v)
	return v
}

// planWith makes a plan in rupees with whatever else is said of it.
func (b *browser) planWith(price int64, extra object) uuid.UUID {
	b.t.Helper()
	body := object{"code": "p-" + uuid.NewString()[:8], "name": "Team", "priceMinor": price, "currency": "INR", "interval": "month", "active": true}
	for k, v := range extra {
		body[k] = v
	}
	var p struct{ ID uuid.UUID }
	b.want(201, b.post(billingAdmin+"/plans", body)).into(b.t, &p)
	return p.ID
}

func (b *browser) subscribe(team, plan uuid.UUID, extra object) subscriptionView {
	b.t.Helper()
	body := object{"teamId": team, "planId": plan}
	for k, v := range extra {
		body[k] = v
	}
	var v subscriptionView
	b.want(201, b.post(billingAdmin+"/subscriptions", body)).into(b.t, &v)
	return v
}

// invoices lists a team's invoices in the order they were made. Their numbers do not tell it: a billing run told that it
// is later numbers its invoices by that date, which near the end of a year is ahead of ones made after them.
func (a acme) invoices(t *testing.T, team uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := a.db.Pool.Query(t.Context(), `SELECT id FROM invoices WHERE team_id = $1 ORDER BY created_at, number`, team)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func inDays(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }

func TestAPlanCanBeginWithAFreeTrial(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	for body, words := range map[*object]string{
		{"priceMinor": 0, "trialDays": 7}:    "paid for again and again",
		{"interval": "once", "trialDays": 7}: "paid for again and again",
		{"trialDays": 366}:                   "0 to 365",
	} {
		full := object{"code": "x", "name": "X", "priceMinor": 100, "currency": "INR", "interval": "month", "active": true}
		for k, v := range *body {
			full[k] = v
		}
		refusedWith(t, admin.post(billingAdmin+"/plans", full), 422, "trialDays", words)
	}
	plan := admin.planWith(50000, object{"trialDays": 14})
	a.sent(t)
	sub := admin.subscribe(a.team, plan, nil)
	if sub.TrialEndsOn == nil || *sub.TrialEndsOn != inDays(14) || *sub.PeriodEnd != inDays(14) || len(a.invoices(t, a.team)) != 0 {
		t.Fatalf("%+v, %d invoices", sub, len(a.invoices(t, a.team)))
	}
	told := a.sent(t)
	if len(told) == 0 || !strings.Contains(told[0].Subject, "free trial") {
		t.Errorf("told: %+v", told)
	}

	// Three days before the end the team is told, once; at the end it is billed for the first period.
	run(t, later(a.world, days(10)))
	if len(a.sent(t)) != 0 {
		t.Error("told too early")
	}
	run(t, later(a.world, days(11)))
	warned := a.sent(t)
	run(t, later(a.world, days(12)))
	if len(warned) == 0 || !strings.Contains(warned[0].Subject, "ends soon") || len(a.sent(t)) != 0 {
		t.Errorf("warned: %d", len(warned))
	}
	run(t, later(a.world, days(14)))
	list := a.invoices(t, a.team)
	if len(list) != 1 {
		t.Fatalf("%d invoices", len(list))
	}
	v := admin.money(list[0])
	if v.TotalMinor != 50000 || !strings.Contains(v.Items[0].Description, "plan, ") {
		t.Errorf("%+v", v)
	}

	// A team has one trial, ever, and none when it already has a plan, or when it is not to have one.
	if again := admin.subscribe(a.team, admin.planWith(70000, object{"trialDays": 30}), nil); again.TrialEndsOn != nil {
		t.Errorf("a second trial: %+v", again)
	}
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled' WHERE team_id = $1`, a.team)
	if again := admin.subscribe(a.team, plan, nil); again.TrialEndsOn != nil {
		t.Errorf("a trial after leaving: %+v", again)
	}
	if first := admin.subscribe(a.globex, plan, object{"withoutTrial": true}); first.TrialEndsOn != nil || len(a.invoices(t, a.globex)) != 1 {
		t.Errorf("without a trial: %+v", first)
	}
}

func TestCouponsTakeSomethingOff(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin, owner := a.signedInAs(t, "admin@example.com"), a.signedInAs(t, "owner@example.com")
	coupons := billingAdmin + "/coupons"
	owner.want(403, owner.get(coupons))
	owner.want(403, owner.post(coupons, object{}))
	for field, body := range map[string]object{
		"code":        {"code": "a b", "percentBps": 100},
		"percentBps":  {"code": "NONE"},
		"amountMinor": {"code": "NEG", "amountMinor": -1, "currency": "INR"},
		"currency":    {"code": "CUR", "amountMinor": 5, "currency": "XXX"},
		"periods":     {"code": "PER", "percentBps": 100, "periods": 0},
		"validUntil":  {"code": "OLD", "percentBps": 100, "validUntil": inDays(-1)},
	} {
		if r := admin.post(coupons, body); r.status != 422 || r.body.Error.Fields[field] == "" {
			t.Errorf("%s: %d %s", field, r.status, r.raw)
		}
	}
	make := func(body object) uuid.UUID {
		t.Helper()
		body["active"] = true
		var c struct{ ID uuid.UUID }
		admin.want(201, admin.post(coupons, body)).into(t, &c)
		return c.ID
	}
	half := make(object{"code": "half", "percentBps": 5000, "periods": 1, "maxUses": 1})
	make(object{"code": "FREE", "percentBps": 10000})
	make(object{"code": "DOLLARS", "amountMinor": 100, "currency": "USD"})
	make(object{"code": "HUNDRED", "amountMinor": 10000, "currency": "INR"})
	refusedWith(t, admin.post(coupons, object{"code": "HALF", "percentBps": 1}), 422, "code", "Another coupon")

	plan := admin.planWith(50000, nil)
	refuse := func(team uuid.UUID, code, words string) {
		t.Helper()
		refusedWith(t, admin.post(billingAdmin+"/subscriptions", object{"teamId": team, "planId": plan, "couponCode": code}), 422, "couponCode", words)
	}
	refuse(a.team, "NOSUCH", "no such coupon")
	refuse(a.team, "DOLLARS", "is in USD")
	if len(a.invoices(t, a.team)) != 0 || a.count(t, `SELECT count(*) FROM subscriptions WHERE team_id = $1`, a.team) != 0 {
		t.Fatal("a refused coupon left something behind")
	}

	// Half off, once: the next period costs the whole price.
	sub := admin.subscribe(a.team, plan, object{"couponCode": " Half "})
	if sub.CouponCode != "HALF" || sub.DiscountLeft == nil || *sub.DiscountLeft != 0 {
		t.Errorf("%+v", sub)
	}
	first := admin.money(a.invoices(t, a.team)[0])
	if first.SubtotalMinor != 50000 || first.DiscountMinor != 25000 || first.TotalMinor != 25000 || first.DiscountLabel != "Coupon HALF" {
		t.Errorf("%+v", first)
	}
	run(t, later(a.world, days(32)))
	if second := admin.money(a.invoices(t, a.team)[1]); second.DiscountMinor != 0 || second.TotalMinor != 50000 {
		t.Errorf("%+v", second)
	}
	refuse(a.globex, "HALF", "as often as it can be")

	// An amount off every period, kept as agreed though the coupon is withdrawn.
	admin.subscribe(a.globex, plan, object{"couponCode": "HUNDRED"})
	var all struct {
		Items []struct {
			ID   uuid.UUID
			Code string
			Uses int
		}
	}
	admin.want(200, admin.get(coupons)).into(t, &all)
	for _, c := range all.Items {
		if c.Code == "HUNDRED" {
			admin.want(200, admin.patch(coupons+"/"+c.ID.String(), object{"active": false}))
		}
		if c.ID == half && c.Uses != 1 {
			t.Errorf("uses: %d", c.Uses)
		}
	}
	run(t, later(a.world, days(32)))
	list := a.invoices(t, a.globex)
	if second := admin.money(list[len(list)-1]); len(list) != 2 || second.TotalMinor != 40000 {
		t.Errorf("%d invoices, %+v", len(list), second)
	}
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled' WHERE team_id = $1`, a.team)
	refuse(a.team, "HUNDRED", "no such coupon")

	// Wholly free: the invoice is settled as it is issued.
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled'`)
	admin.subscribe(a.team, plan, object{"couponCode": "FREE"})
	list = a.invoices(t, a.team)
	if free := admin.money(list[len(list)-1]); free.TotalMinor != 0 || free.Status != "paid" {
		t.Errorf("%+v", free)
	}
}

func TestChangingPlanCreditsWhatIsLeft(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin, owner := a.signedInAs(t, "admin@example.com"), a.signedInAs(t, "owner@example.com")
	large, small := admin.planWith(60000, nil), admin.planWith(20000, nil)

	// Unpaid: what is left of it is simply no longer owed. Changed the same day, that is all of it.
	admin.subscribe(a.team, large, nil)
	admin.subscribe(a.team, small, nil)
	list := a.invoices(t, a.team)
	old := admin.money(list[0])
	if old.Status != "paid" || old.CreditedMinor != 60000 || old.OutstandingMinor != 0 || len(old.CreditNotes) != 1 {
		t.Fatalf("%+v", old)
	}
	note := old.CreditNotes[0]
	if note.TotalMinor != 60000 || note.ForgivenMinor != 60000 || note.BalanceMinor != 0 || !strings.HasPrefix(note.Number, "CN-") ||
		!strings.Contains(note.Reason, "plan not used from") {
		t.Errorf("%+v", note)
	}
	if next := admin.money(list[1]); next.OutstandingMinor != 20000 || next.CreditedMinor != 0 {
		t.Errorf("%+v", next)
	}

	// Paid, and a dearer plan: the money becomes credit and goes to the new invoice.
	pay := func(id uuid.UUID, amount int64) paymentView {
		body := cash(amount)
		body["currency"] = "INR"
		return admin.pay(id, body)
	}
	payment := pay(list[1], 20000)
	a.sent(t)
	admin.subscribe(a.team, large, nil)
	list = a.invoices(t, a.team)
	paid, dearer := admin.money(list[1]), admin.money(list[2])
	if paid.Status != "paid" || paid.PaidMinor != 20000 || len(paid.CreditNotes) != 1 || paid.CreditNotes[0].BalanceMinor != 20000 {
		t.Errorf("%+v", paid)
	}
	if dearer.CreditedMinor != 20000 || dearer.OutstandingMinor != 40000 || dearer.Status != "partially_paid" ||
		len(dearer.AppliedCredit) != 1 || dearer.AppliedCredit[0].CreditNoteNumber != paid.CreditNotes[0].Number {
		t.Errorf("%+v", dearer)
	}
	told := 0
	for _, m := range a.sent(t) {
		if strings.Contains(m.Subject, "Credit note") {
			told++
		}
	}
	if told == 0 {
		t.Error("nobody heard of the credit note")
	}
	// Money that became credit cannot also be given back, nor its record withdrawn, nor either invoice cancelled while
	// the note stands.
	refusedWith(t, admin.post(paymentAt(payment.ID)+"/refund", object{"amountMinor": 1, "paidOn": today(), "idempotencyKey": uuid.New()}),
		422, "amountMinor", "become the team's credit")
	refusedWith(t, admin.post(paymentAt(payment.ID)+"/cancel", object{"reason": "wrong"}), 409, "", "credit")
	refusedWith(t, admin.post(invoiceAt(list[1])+"/cancel", nil), 409, "", "")

	// Cancelling an invoice that used credit gives the credit back, for the next.
	admin.want(200, admin.post(invoiceAt(list[2])+"/cancel", nil))
	var summary struct {
		Credit []struct {
			Currency    string
			AmountMinor int64
		}
	}
	owner.want(200, owner.get(at(a.team, "/billing"))).into(t, &summary)
	if len(summary.Credit) != 1 || summary.Credit[0].AmountMinor != 20000 {
		t.Errorf("credit: %+v", summary.Credit)
	}

	// A cheaper plan after paying: more credit than the new invoice takes is carried to the ones after.
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled'`)
	admin.subscribe(a.team, large, object{"startsOn": inDays(0)})
	list = a.invoices(t, a.team)
	big := admin.money(list[len(list)-1])
	if big.CreditedMinor != 20000 {
		t.Errorf("%+v", big)
	}
	pay(big.ID, 40000)
	admin.subscribe(a.team, small, nil)
	list = a.invoices(t, a.team)
	cheaper := admin.money(list[len(list)-1])
	// 40,000 paid and 20,000 of credit brought: only what was paid, and what is still held, can become credit again.
	if cheaper.OutstandingMinor != 0 || cheaper.Status != "paid" {
		t.Errorf("%+v", cheaper)
	}
	owner.want(200, owner.get(at(a.team, "/billing"))).into(t, &summary)
	if len(summary.Credit) != 1 || summary.Credit[0].AmountMinor != 20000 {
		t.Errorf("credit carried: %+v", summary.Credit)
	}
	run(t, later(a.world, days(32)))
	list = a.invoices(t, a.team)
	if next := admin.money(list[len(list)-1]); next.CreditedMinor != 20000 || next.Status != "paid" {
		t.Errorf("next period: %+v", next)
	}

	// The note is the team's to download, and nobody else's.
	first := admin.money(a.invoices(t, a.team)[0]).CreditNotes[0]
	path := at(a.team, "/billing/credit-notes/", first.ID.String(), "/pdf")
	r := owner.want(200, owner.get(path))
	if r.header.Get("Content-Type") != "application/pdf" || !strings.Contains(r.header.Get("Content-Disposition"), first.Number) {
		t.Errorf("%v", r.header)
	}
	admin.want(200, admin.get(billingAdmin+"/credit-notes/"+first.ID.String()+"/pdf"))
	outsider := a.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.get(path))
	outsider.want(404, outsider.get(at(a.globex, "/billing/credit-notes/", first.ID.String(), "/pdf")))
}

func TestCreditIsInProportionToTheDaysLeft(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	admin.subscribe(a.team, admin.planWith(31000, nil), object{"startsOn": inDays(-10)})
	var days, left int
	if err := a.db.Pool.QueryRow(t.Context(), `SELECT period_end - period_start, period_end - current_date FROM subscriptions
		WHERE team_id = $1`, a.team).Scan(&days, &left); err != nil {
		t.Fatal(err)
	}
	admin.subscribe(a.team, admin.planWith(1000, nil), nil)
	old := admin.money(a.invoices(t, a.team)[0])
	want := (int64(31000)*int64(left)*2 + int64(days)) / (2 * int64(days))
	if len(old.CreditNotes) != 1 || old.CreditNotes[0].TotalMinor != want || old.OutstandingMinor != 31000-want {
		t.Errorf("%d of %d days left: %+v, want %d", left, days, old.CreditNotes, want)
	}
}

func TestGSTFollowsWhereThePartiesAre(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	settings := func(extra object) reply {
		body := object{"currency": "INR", "dueDays": 7, "tax": object{"label": "Tax", "rateBps": 1800, "mode": "gst", "sac": "998314", "exportNote": "Supply for export under LUT."},
			"seller": object{"name": "Seller", "address": "Bengaluru", "taxId": "29ABCDE1234F1Z5", "state": "29"}, "freeLimits": object{}}
		for k, v := range extra {
			body[k] = v
		}
		return root.change(http.MethodPut, billingAdmin+"/settings", body)
	}
	refusedWith(t, settings(object{"seller": object{"name": "S", "state": ""}}), 422, "seller.state", "registered")
	refusedWith(t, settings(object{"tax": object{"mode": "vat"}}), 422, "tax.mode", "worked out")
	refusedWith(t, settings(object{"tax": object{"mode": "gst", "sac": "12"}}), 422, "tax.sac", "4 to 8")
	root.want(200, settings(nil))
	var states struct {
		Items []struct{ Code, Name string }
	}
	owner.want(200, owner.get("/api/v1/billing/states")).into(t, &states)
	if len(states.Items) < 35 {
		t.Errorf("%d states", len(states.Items))
	}

	details := at(a.team, "/billing/details")
	save := func(body object) reply { return owner.change(http.MethodPut, details, body) }
	refusedWith(t, save(object{"country": "IN", "state": "99"}), 422, "state", "state")
	refusedWith(t, save(object{"country": "IN", "state": "27", "taxId": "123"}), 422, "taxId", "GSTIN")
	refusedWith(t, save(object{"country": "IN", "state": "27", "taxId": "29ABCDE1234F1Z5"}), 422, "taxId", "another state")
	refusedWith(t, save(object{"country": "India"}), 422, "country", "country")
	member := a.signedInAs(t, "member@example.com")
	member.want(403, member.change(http.MethodPut, details, object{}))
	outsider := a.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.get(details))

	plan := root.planWith(100000, nil)
	billed := func() moneyView {
		t.Helper()
		a.exec(t, `UPDATE subscriptions SET status = 'cancelled' WHERE team_id = $1`, a.team)
		root.subscribe(a.team, plan, nil)
		list := a.invoices(t, a.team)
		return root.money(list[len(list)-1])
	}
	lines := func(v moneyView) string {
		out := []string{}
		for _, l := range v.TaxLines {
			out = append(out, l.Label+":"+itoa(l.Minor))
		}
		return strings.Join(out, " ")
	}
	// With nothing said, the supply is placed where the seller is.
	v := billed()
	if lines(v) != "CGST:9000 SGST:9000" || v.TaxMinor != 18000 || v.TotalMinor != 118000 || v.PlaceOfSupply != "29 Karnataka" ||
		v.TaxCode != "998314" || v.TaxLabel != "GST" {
		t.Errorf("in the state: %s %+v", lines(v), v)
	}
	owner.want(200, save(object{"legalName": "Acme Pvt Ltd", "address": "Mumbai", "country": "IN", "state": "27", "taxId": "27abcde1234f1z5"}))
	v = billed()
	if lines(v) != "IGST:18000" || v.PlaceOfSupply != "27 Maharashtra" || v.BilledTo.Name != "Acme Pvt Ltd" {
		t.Errorf("another state: %s %+v", lines(v), v)
	}
	owner.want(200, save(object{"country": "IN", "state": "04"}))
	owner.want(200, save(object{"country": "US", "state": "27"}))
	v = billed()
	if lines(v) != "" || v.TaxMinor != 0 || v.TotalMinor != 100000 || v.TaxNote != "Supply for export under LUT." || v.PlaceOfSupply != "Outside India (US)" {
		t.Errorf("abroad: %s %+v", lines(v), v)
	}

	// A draft shows what it would carry now, and carries what holds on the day it is issued. What is issued stays.
	var d moneyView
	root.want(201, root.post(billingAdmin+"/invoices", object{"teamId": a.team, "currency": "INR",
		"items": []object{{"description": "Work", "quantity": 1, "unitAmountMinor": 1001}}, "taxRateBps": 500})).into(t, &d)
	if d.TaxMinor != 0 {
		t.Errorf("draft abroad: %+v", d)
	}
	owner.want(200, save(object{"country": "IN", "state": "29"}))
	root.want(200, root.post(invoiceAt(d.ID)+"/issue", nil))
	issued := root.money(d.ID)
	if lines(issued) != "CGST:25 SGST:25" || issued.TotalMinor != 1051 {
		t.Errorf("issued: %s %+v", lines(issued), issued)
	}
	owner.want(200, save(object{"country": "IN", "state": "27"}))
	if again := root.money(d.ID); lines(again) != "CGST:25 SGST:25" {
		t.Errorf("an issued invoice changed: %s", lines(again))
	}
	// A credit note takes the tax back part by part, to the last paisa.
	a.exec(t, `UPDATE subscriptions SET status = 'cancelled' WHERE team_id = $1`, a.team)
	owner.want(200, save(object{"country": "IN", "state": "29"}))
	root.subscribe(a.team, root.planWith(99999, nil), nil)
	list := a.invoices(t, a.team)
	last := list[len(list)-1]
	root.subscribe(a.team, root.planWith(100, nil), nil)
	note := root.money(last).CreditNotes[0]
	if note.TaxMinor != root.money(last).TaxMinor || a.count(t, `SELECT count(*) FROM credit_notes c WHERE c.id = $1 AND c.tax_minor =
		(SELECT sum((l->>'minor')::bigint) FROM jsonb_array_elements(c.tax_lines) l)`, note.ID) != 1 {
		t.Errorf("%+v", note)
	}
	r := owner.want(200, owner.get(at(a.team, "/billing/invoices/", last.String(), "/pdf?language=hi")))
	if r.header.Get("Content-Type") != "application/pdf" {
		t.Errorf("%v", r.header)
	}
}

func TestStorageAndRequestsAreLimited(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	refusedWith(t, root.post(billingAdmin+"/plans", object{"code": "big", "name": "Big", "priceMinor": 0, "currency": "INR",
		"interval": "month", "limits": object{"apiRequests": 2_000_000_000}}), 422, "limits.apiRequests", "1,000,000,000")

	free := root.planWith(0, object{"limits": object{"storageMb": 0, "apiRequests": 3}})
	root.subscribe(a.team, free, nil)
	refusedWith(t, owner.upload(at(a.team, "/logo"), "picture", picture(t, 64, 64)), 409, "", "file of this size")
	root.subscribe(a.team, root.planWith(0, object{"limits": object{"storageMb": 1, "apiRequests": 3}}), nil)
	owner.want(200, owner.upload(at(a.team, "/logo"), "picture", picture(t, 64, 64)))
	// Replacing it takes no room of its own.
	owner.want(200, owner.upload(at(a.team, "/logo"), "picture", picture(t, 64, 64)))

	// What a plan says of requests made with keys, where there are keys.
	if !has("integrations") {
		return
	}
	key := owner.makeKey(a.team, "Reader", []string{"team:members.member.read"})
	program := a.program(t, key)
	for range 3 {
		program.get(at(a.team, "/members"))
	}
	r := program.get(at(a.team, "/members"))
	if r.status != 429 || r.body.Error.Code != "plan_limit" || r.header.Get("Retry-After") == "" {
		t.Fatalf("%d %s %v", r.status, r.raw, r.header)
	}
	program.get(at(a.team, "/members"))
	var summary struct {
		Usage []struct {
			What  string
			Used  int
			Limit *int
		}
	}
	owner.want(200, owner.get(at(a.team, "/billing"))).into(t, &summary)
	used := map[string]string{}
	for _, u := range summary.Usage {
		limit := "-"
		if u.Limit != nil {
			limit = itoa(int64(*u.Limit))
		}
		used[u.What] = itoa(int64(u.Used)) + "/" + limit
	}
	// What was refused is not counted.
	if used["apiRequests"] != "3/3" || used["storageMb"] != "1/1" {
		t.Errorf("%v", used)
	}
	root.switchFeature("billing", false)
	if r := program.get(at(a.team, "/members")); r.status != 200 {
		t.Errorf("with billing off: %d %s", r.status, r.raw)
	}
}

func TestAFlagCanBeForSomeTeamsOnly(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	outsider := a.signedInAs(t, "outsider@example.com")
	root.want(201, root.post(adminFlags, object{"key": "reports.new", "name": "New reports"}))
	aim := func(audience object) reply {
		return root.patch(adminFlags+"/reports.new", object{"enabled": true, "audience": audience})
	}
	on := func(b *browser, team uuid.UUID) bool {
		t.Helper()
		var v struct{ Features map[string]bool }
		b.want(200, b.get(at(team, "/features"))).into(t, &v)
		return v.Features["reports.new"]
	}
	refusedWith(t, root.patch(adminFlags+"/billing", object{"audience": object{"targeted": true}}), 422, "audience", "everyone or nobody")
	refusedWith(t, aim(object{"targeted": true, "percent": 101}), 422, "audience.percent", "0 to 100")

	root.want(200, aim(object{"targeted": true}))
	if on(owner, a.team) || root.on()["reports.new"] {
		t.Error("on for someone not named")
	}
	root.want(200, aim(object{"targeted": true, "teamIds": []uuid.UUID{a.team}}))
	if !on(owner, a.team) || on(outsider, a.globex) || root.on()["reports.new"] {
		t.Error("a named team")
	}
	plan := root.planWith(0, nil)
	root.subscribe(a.globex, plan, nil)
	root.want(200, aim(object{"targeted": true, "planIds": []uuid.UUID{plan}}))
	if on(owner, a.team) || !on(outsider, a.globex) {
		t.Error("a plan")
	}
	root.want(200, aim(object{"targeted": true, "percent": 100}))
	if !on(owner, a.team) || !on(outsider, a.globex) {
		t.Error("everyone's share")
	}
	root.want(200, root.patch(adminFlags+"/reports.new", object{"enabled": false}))
	if on(owner, a.team) {
		t.Error("switched off")
	}
	root.want(200, aim(object{"targeted": false, "percent": 50}))
	if !on(owner, a.team) || !root.on()["reports.new"] {
		t.Error("for everyone again")
	}
	// Only members ask, and only those who may change flags see what they can be aimed at.
	outsider.want(404, outsider.get(at(a.team, "/features")))
	owner.want(403, owner.get("/api/v1/admin/feature-targets"))
	var choices struct {
		Plans, Teams []struct{ Name string }
	}
	root.want(200, root.get("/api/v1/admin/feature-targets?q=glo")).into(t, &choices)
	if len(choices.Teams) != 1 || choices.Teams[0].Name != "Globex" || len(choices.Plans) == 0 {
		t.Errorf("%+v", choices)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
