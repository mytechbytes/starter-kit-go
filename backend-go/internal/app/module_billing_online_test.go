package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"starterkit/internal/modules/billing/gateway/razorpay"
	"starterkit/internal/platform/config"
)

const (
	keyID, keySecret, hookSecret = "rzp_test_stand_in", "stand-in-secret", "stand-in-hook-secret"
	razorCallback                = "/api/v1/billing/razorpay/callback"
)

type razorLink struct {
	ID        string `json:"id"`
	ShortURL  string `json:"short_url"`
	Status    string `json:"status"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Reference string `json:"reference_id"`
	Payments  []struct {
		PaymentID string `json:"payment_id"`
		Amount    int64  `json:"amount"`
		Status    string `json:"status"`
	} `json:"payments"`
	// asked is the request that made it.
	asked map[string]any
}

type razorRefund struct {
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	Receipt   string `json:"receipt"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Status    string `json:"status"`
}

// razor stands in for Razorpay, as its documentation describes the addresses used.
type razor struct {
	*httptest.Server
	mu      sync.Mutex
	links   map[string]*razorLink
	refunds []razorRefund
	made    int
	// down fails every request; lose makes the thing asked for and then fails to say so.
	down, lose bool
	// busy refuses to cancel a link for the moment.
	busy bool
	// refuse is the reason refunds are refused with; refundsAre is how new ones stand.
	refuse     string
	refundsAre string
	// Saved cards: the pages they are saved on, how the cards stand, and the orders charged to them.
	mandates map[string]*razorMandate
	cards    map[string]string
	orders   map[string]*razorOrder
	// debits counts the charges asked for; debitsAre is how a new one stands, and refuseDebit why they are refused.
	debits      int
	debitsAre   string
	refuseDebit string
}

func (z *razor) next(prefix string) string {
	z.made++
	return prefix + "_" + strings.Repeat("x", 4) + uuid.NewString()[:8]
}

func (z *razor) serve(w http.ResponseWriter, r *http.Request) {
	z.mu.Lock()
	defer z.mu.Unlock()
	answer := func(status int, body any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	reject := func(why string) {
		answer(400, object{"error": object{"code": "BAD_REQUEST_ERROR", "description": why}})
	}
	if user, secret, ok := r.BasicAuth(); !ok || user != keyID || secret != keySecret {
		answer(401, object{})
		return
	}
	if z.down {
		answer(503, object{})
		return
	}
	body, _ := io.ReadAll(r.Body)
	var in map[string]any
	_ = json.Unmarshal(body, &in)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if z.serveSaved(r, parts, in, answer, reject) {
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/v1/payment_links":
		id := z.next("plink")
		link := &razorLink{
			ID: id, ShortURL: "https://rzp.test/" + id, Status: "created", Amount: int64(in["amount"].(float64)),
			Currency: in["currency"].(string), Reference: in["reference_id"].(string), asked: in,
		}
		z.links[id] = link
		if z.lose {
			answer(502, object{})
			return
		}
		answer(200, link)
	case len(parts) == 3 && parts[1] == "payment_links":
		if link := z.links[parts[2]]; link != nil {
			answer(200, link)
			return
		}
		reject("The id provided does not exist")
	case len(parts) == 4 && parts[1] == "payment_links" && parts[3] == "cancel":
		if z.busy {
			reject("an update is already in progress")
			return
		}
		link := z.links[parts[2]]
		if link == nil || link.Status != "created" {
			reject("cannot cancel or expire an already paid/partially paid link")
			return
		}
		link.Status = "cancelled"
		answer(200, link)
	case len(parts) == 4 && parts[1] == "payments" && parts[3] == "refunds":
		found := []razorRefund{}
		for _, refund := range z.refunds {
			if refund.PaymentID == parts[2] {
				found = append(found, refund)
			}
		}
		answer(200, object{"entity": "collection", "count": len(found), "items": found})
	case len(parts) == 4 && parts[1] == "payments" && parts[3] == "refund":
		if z.refuse != "" {
			reject(z.refuse)
			return
		}
		receipt := in["receipt"].(string)
		if r.Header.Get("X-Refund-Idempotency") != receipt || slices.ContainsFunc(z.refunds, func(f razorRefund) bool { return f.Receipt == receipt }) {
			reject("Duplicate receipt found for this refund request.")
			return
		}
		refund := razorRefund{
			ID: z.next("rfnd"), PaymentID: parts[2], Receipt: receipt, Amount: int64(in["amount"].(float64)), Currency: "USD",
			Status: z.refundsAre,
		}
		z.refunds = append(z.refunds, refund)
		if z.lose {
			answer(502, object{})
			return
		}
		answer(200, refund)
	default:
		answer(404, object{})
	}
}

func (z *razor) set(change func()) {
	z.mu.Lock()
	defer z.mu.Unlock()
	change()
}

// link returns the newest link made for an amount owed.
func (z *razor) linkFor(t *testing.T, reference uuid.UUID) *razorLink {
	t.Helper()
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, link := range z.links {
		if link.Reference == reference.String() {
			return link
		}
	}
	t.Fatalf("no link was made for %s", reference)
	return nil
}

// payOn has someone pay on a link, and returns Razorpay's name for the payment.
func (z *razor) payOn(link *razorLink) string {
	z.mu.Lock()
	defer z.mu.Unlock()
	id := z.next("pay")
	link.Status = "paid"
	link.Payments = append(link.Payments, struct {
		PaymentID string `json:"payment_id"`
		Amount    int64  `json:"amount"`
		Status    string `json:"status"`
	}{id, link.Amount, "captured"})
	return id
}

type online struct {
	acme
	razor *razor
}

// takingMoney is an installation with a Razorpay account, the stand-in's.
func takingMoney(t *testing.T) online { t.Helper(); return withAccount(t, false) }

// withAccount is takingMoney with an account that may, or may not, charge saved cards.
func withAccount(t *testing.T, recurring bool) online {
	t.Helper()
	z := &razor{
		links: map[string]*razorLink{}, refundsAre: "processed", debitsAre: "created", mandates: map[string]*razorMandate{},
		cards: map[string]string{}, orders: map[string]*razorOrder{},
	}
	z.Server = httptest.NewServer(http.HandlerFunc(z.serve))
	t.Cleanup(z.Close)
	a := withAcmeOn(t, func(w *world, _ string) {
		w.infra.Config.Razorpay = &config.Razorpay{KeyID: keyID, KeySecret: keySecret, WebhookSecret: hookSecret, URL: z.URL, Recurring: recurring}
	})
	return online{a, z}
}

// post delivers news as Razorpay does: signed, with nothing a browser would send.
func (o online) post(t *testing.T, secret, event string, payload object) reply {
	t.Helper()
	body, err := json.Marshal(object{"entity": "event", "event": event, "payload": payload})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, o.url+razorCallback, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(razorpay.SignatureHeader, razorpay.Sign(secret, body))
	return o.browser(t).send(request)
}

func paidNews(link *razorLink, payment string, amount int64) object {
	return object{
		"payment_link": object{"entity": object{"id": link.ID, "reference_id": link.Reference}},
		"payment":      object{"entity": object{"id": payment, "amount": amount, "currency": link.Currency, "status": "captured"}},
	}
}

func (o online) paid(t *testing.T, link *razorLink, payment string) {
	t.Helper()
	if r := o.post(t, hookSecret, "payment_link.paid", paidNews(link, payment, link.Amount)); r.status != 204 {
		t.Fatalf("callback: %d %s", r.status, r.raw)
	}
}

func refundNews(refund razorRefund) object {
	return object{"refund": object{"entity": refund}}
}

func payAt(team, invoice uuid.UUID) string {
	return at(team, "/billing/invoices/", invoice.String(), "/pay")
}

// startPaying asks for a page and returns it as Razorpay holds it.
func (o online) startPaying(t *testing.T, b *browser, invoice uuid.UUID) (uuid.UUID, *razorLink) {
	t.Helper()
	var made struct {
		CheckoutID uuid.UUID
		URL        string
	}
	b.want(201, b.post(payAt(o.team, invoice), nil)).into(t, &made)
	link := o.razor.linkFor(t, made.CheckoutID)
	if made.URL != link.ShortURL {
		t.Fatalf("sent to %q", made.URL)
	}
	return made.CheckoutID, link
}

func (o online) reconcile(t *testing.T) {
	t.Helper()
	o.exec(t, `UPDATE checkouts SET check_at = now() - interval '1 second', checked_at = NULL`)
	o.exec(t, `UPDATE payments SET check_at = now() - interval '1 second' WHERE check_at IS NOT NULL`)
	if err := billingOf(t, o.world).Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (o online) checkoutIs(t *testing.T, id uuid.UUID, status string) {
	t.Helper()
	var got string
	if err := o.db.Pool.QueryRow(t.Context(), `SELECT status FROM checkouts WHERE id = $1`, id).Scan(&got); err != nil || got != status {
		t.Errorf("checkout is %q (%v), want %q", got, err, status)
	}
}

type unappliedView struct {
	Items []struct {
		ID                uuid.UUID
		Status, Note      string
		AmountMinor       int64
		ProviderPaymentID string
	}
}

func (b *browser) unapplied() unappliedView {
	b.t.Helper()
	var v unappliedView
	b.want(200, b.get(billingAdmin+"/unapplied")).into(b.t, &v)
	return v
}

func TestAnInvoiceIsPaidOnlineAndCountedOnce(t *testing.T) {
	needs(t, "billing")
	o := takingMoney(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")
	member, outsider := o.signedInAs(t, "member@example.com"), o.signedInAs(t, "outsider@example.com")
	invoice := o.billed(t, admin, o.team)
	view := func(b *browser) (v struct {
		invoiceView
		Payable bool
	}) {
		t.Helper()
		b.want(200, b.get(at(o.team, "/billing/invoices/", invoice.ID.String()))).into(t, &v)
		return v
	}
	if !view(owner).Payable {
		t.Error("the owner is not offered to pay")
	}
	member.want(403, member.post(payAt(o.team, invoice.ID), nil))
	outsider.want(404, outsider.post(payAt(o.team, invoice.ID), nil))
	// Another team's invoice is not there for this one.
	other := o.billed(t, admin, o.globex)
	owner.want(404, owner.post(payAt(o.team, other.ID), nil))

	checkout, link := o.startPaying(t, owner, invoice.ID)
	if again, _ := o.startPaying(t, owner, invoice.ID); again != checkout || len(o.razor.links) != 1 {
		t.Error("a second page was made while one waits")
	}
	asked := link.asked
	if link.Amount != 4900 || link.Currency != "USD" || asked["accept_partial"] != false || asked["callback_method"] != "get" ||
		asked["notify"].(map[string]any)["email"] != false || asked["customer"].(map[string]any)["email"] != "owner@example.com" ||
		!strings.HasSuffix(asked["callback_url"].(string), "/billing/invoices/"+invoice.ID.String()+"?checkout="+checkout.String()) {
		t.Errorf("asked %v", asked)
	}
	standing(t, admin.invoice(invoice.ID), "pending", 0, 0, 4900)

	// Only Razorpay's own news counts.
	payment := o.razor.payOn(link)
	if r := o.post(t, "another secret", "payment_link.paid", paidNews(link, payment, 4900)); r.status != 400 {
		t.Errorf("a forged callback: %d %s", r.status, r.raw)
	}
	standing(t, admin.invoice(invoice.ID), "pending", 0, 0, 4900)
	o.sent(t)
	// Told many times at once, and again by asking.
	var together sync.WaitGroup
	for range 8 {
		together.Go(func() {
			if r := o.post(t, hookSecret, "payment_link.paid", paidNews(link, payment, 4900)); r.status != 204 {
				t.Errorf("callback: %d %s", r.status, r.raw)
			}
		})
	}
	together.Wait()
	o.paid(t, link, payment)
	o.reconcile(t)
	got := admin.invoice(invoice.ID)
	standing(t, got, "paid", 4900, 0, 0)
	if len(got.Payments) != 1 || got.Payments[0].Reference != payment || got.Payments[0].RecordedBy != "" || got.Payments[0].Status != "paid" {
		t.Errorf("%+v", got.Payments)
	}
	o.checkoutIs(t, checkout, "paid")
	if n := o.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'billing.payment_received' AND actor_user_id IS NULL`); n != 1 {
		t.Errorf("%d records", n)
	}
	if n := o.count(t, `SELECT count(*) FROM notifications WHERE event_type = 'billing.payment_received' AND user_id = $1`, o.user(t, "owner@example.com")); n != 1 {
		t.Errorf("told %d times", n)
	}
	if view(owner).Payable {
		t.Error("still offered")
	}
	refusedWith(t, owner.post(payAt(o.team, invoice.ID), nil), 409, "", "Nothing is owed")
	// The record of money that moved cannot be undone by hand.
	refusedWith(t, admin.post(paymentAt(got.Payments[0].ID)+"/cancel", object{"reason": "mistake"}), 409, "", "Refund it instead")

	// News of what is not ours changes nothing and is not asked for again.
	if r := o.post(t, hookSecret, "payment_link.paid", paidNews(&razorLink{ID: "plink_other", Reference: "else", Currency: "USD"}, "pay_other", 1)); r.status != 204 {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

func TestPaymentNewsThatComesLateStillCounts(t *testing.T) {
	needs(t, "billing")
	o := takingMoney(t)
	admin, owner := o.signedInAs(t, "superadmin@example.com"), o.signedInAs(t, "owner@example.com")
	invoice := o.billed(t, admin, o.team)
	checkout, link := o.startPaying(t, owner, invoice.ID)
	if r := o.post(t, hookSecret, "payment_link.expired", object{"payment_link": object{"entity": object{"id": link.ID}}}); r.status != 204 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	o.checkoutIs(t, checkout, "expired")
	// Neither switching billing off nor maintenance keeps money from being counted.
	admin.switchFeature("billing", false)
	if has("maintenance") {
		admin.want(200, admin.maintain(true))
	}
	payment := o.razor.payOn(link)
	o.paid(t, link, payment)
	o.checkoutIs(t, checkout, "paid")
	if has("maintenance") {
		admin.want(200, admin.maintain(false))
	}
	admin.switchFeature("billing", true)
	standing(t, admin.invoice(invoice.ID), "paid", 4900, 0, 0)
}

func TestAMissedCallbackIsFoundByAsking(t *testing.T) {
	needs(t, "billing")
	o := takingMoney(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")

	// The payer comes back from the page.
	invoice := o.billed(t, admin, o.team)
	checkout, link := o.startPaying(t, owner, invoice.ID)
	check := at(o.team, "/billing/checkouts/", checkout.String(), "/check")
	var v struct{ Status string }
	owner.want(200, owner.post(check, nil)).into(t, &v)
	if v.Status != "open" {
		t.Errorf("%s", v.Status)
	}
	o.razor.payOn(link)
	o.exec(t, `UPDATE checkouts SET checked_at = now() - interval '1 minute'`)
	owner.want(200, owner.post(check, nil)).into(t, &v)
	if v.Status != "paid" {
		t.Errorf("%s", v.Status)
	}
	standing(t, admin.invoice(invoice.ID), "paid", 4900, 0, 0)
	outsider := o.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.post(at(o.globex, "/billing/checkouts/", checkout.String(), "/check"), nil))

	// Nobody comes back: the worker asks.
	invoice = o.billed(t, admin, o.team)
	checkout, link = o.startPaying(t, owner, invoice.ID)
	o.razor.payOn(link)
	o.reconcile(t)
	o.checkoutIs(t, checkout, "paid")
	standing(t, admin.invoice(invoice.ID), "paid", 4900, 0, 0)

	// And learns that a page has run out.
	invoice = o.billed(t, admin, o.team)
	checkout, link = o.startPaying(t, owner, invoice.ID)
	o.razor.set(func() { link.Status = "expired" })
	o.reconcile(t)
	o.checkoutIs(t, checkout, "expired")

	// The provider is away: nothing is lost, and asking again works.
	o.razor.set(func() { o.razor.down = true })
	r := owner.post(payAt(o.team, invoice.ID), nil)
	refusedWith(t, r, 502, "", "could not start")
	if r.body.Error.Code != "provider_unavailable" {
		t.Errorf("%s", r.raw)
	}
	o.razor.set(func() { o.razor.down = false })
	o.startPaying(t, owner, invoice.ID)

	// A page made without the application hearing of it is still known by its reference.
	invoice = o.billed(t, admin, o.team)
	o.razor.set(func() { o.razor.lose = true })
	owner.want(502, owner.post(payAt(o.team, invoice.ID), nil))
	o.razor.set(func() { o.razor.lose = false })
	lost := o.id(t, `SELECT id FROM checkouts WHERE invoice_id = $1`, invoice.ID)
	o.checkoutIs(t, lost, "failed")
	link = o.razor.linkFor(t, lost)
	o.paid(t, link, o.razor.payOn(link))
	o.checkoutIs(t, lost, "paid")
	standing(t, admin.invoice(invoice.ID), "paid", 4900, 0, 0)

	// An attempt cut off half way does not block the next.
	invoice = o.billed(t, admin, o.team)
	checkout, _ = o.startPaying(t, owner, invoice.ID)
	o.exec(t, `UPDATE checkouts SET status = 'creating' WHERE id = $1`, checkout)
	refusedWith(t, owner.post(payAt(o.team, invoice.ID), nil), 409, "", "being started")
	o.exec(t, `UPDATE checkouts SET created_at = now() - interval '5 minutes' WHERE id = $1`, checkout)
	if next, _ := o.startPaying(t, owner, invoice.ID); next == checkout {
		t.Error("the same")
	}
	o.checkoutIs(t, checkout, "failed")
}

func TestMoneyAnInvoiceCannotTakeIsSetAside(t *testing.T) {
	needs(t, "billing")
	o := takingMoney(t)
	admin, owner := o.signedInAs(t, "admin@example.com"), o.signedInAs(t, "owner@example.com")
	root := o.signedInAs(t, "superadmin@example.com")

	// Part is paid in cash meanwhile: the page that asks for all of it is withdrawn, and a new one asks for the rest.
	invoice := o.billed(t, admin, o.team)
	first, link := o.startPaying(t, owner, invoice.ID)
	root.pay(invoice.ID, cash(900))
	o.reconcile(t)
	o.reconcile(t)
	o.checkoutIs(t, first, "cancelled")
	if link.Status != "cancelled" {
		t.Errorf("at the provider it is %s", link.Status)
	}
	_, rest := o.startPaying(t, owner, invoice.ID)
	if rest.Amount != 4000 {
		t.Errorf("asks %d", rest.Amount)
	}
	// A moment's refusal to withdraw a page is tried again, not taken as done.
	root.pay(invoice.ID, cash(100))
	second := o.id(t, `SELECT id FROM checkouts WHERE invoice_id = $1 AND status = 'open'`, invoice.ID)
	o.razor.set(func() { o.razor.busy = true })
	o.reconcile(t)
	o.reconcile(t)
	o.checkoutIs(t, second, "cancelled")
	if rest.Status != "created" || o.count(t, `SELECT count(*) FROM checkouts WHERE id = $1 AND cancel_wanted`, second) != 1 {
		t.Error("given up on")
	}
	o.razor.set(func() { o.razor.busy = false })
	o.reconcile(t)
	if rest.Status != "cancelled" {
		t.Errorf("at the provider it is %s", rest.Status)
	}
	// Someone had the old page open and paid it all the same.
	stray := o.razor.payOn(link)
	o.paid(t, link, stray)
	o.paid(t, link, stray)
	standing(t, admin.invoice(invoice.ID), "partially_paid", 1000, 0, 3900)
	set := admin.unapplied()
	if len(set.Items) != 1 || set.Items[0].AmountMinor != 4900 || set.Items[0].ProviderPaymentID != stray || !strings.Contains(set.Items[0].Note, "less than") {
		t.Fatalf("%+v", set)
	}
	owner.want(403, owner.get(billingAdmin+"/unapplied"))
	back := billingAdmin + "/unapplied/" + set.Items[0].ID.String() + "/return"
	owner.want(403, owner.post(back, nil))

	// The provider refuses: it is waiting again, and says why.
	o.razor.set(func() { o.razor.refuse = "the payment is too old" })
	root.want(204, root.post(back, nil))
	if got := root.unapplied().Items[0]; got.Status != "unapplied" || !strings.Contains(got.Note, "could not") {
		t.Errorf("%+v", got)
	}
	// It takes a while: it shows as on its way until the news.
	o.razor.set(func() { o.razor.refuse, o.razor.refundsAre = "", "pending" })
	root.want(204, root.post(back, nil))
	if got := root.unapplied().Items[0]; got.Status != "returning" {
		t.Errorf("%+v", got)
	}
	refusedWith(t, root.post(back, nil), 409, "", "not waiting")
	o.reconcile(t)
	if n := len(o.razor.refunds); n != 1 {
		t.Fatalf("%d refunds were made", n)
	}
	done := o.razor.refunds[0]
	done.Status = "processed"
	if r := o.post(t, hookSecret, "refund.processed", refundNews(done)); r.status != 204 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if got := root.unapplied(); len(got.Items) != 0 {
		t.Errorf("%+v", got)
	}
	o.checkoutIs(t, set.Items[0].ID, "returned")
	// The books of the invoice never held it.
	standing(t, admin.invoice(invoice.ID), "partially_paid", 1000, 0, 3900)

	// An invoice cancelled while it was being paid.
	invoice = o.billed(t, admin, o.team)
	checkout, link := o.startPaying(t, owner, invoice.ID)
	root.want(200, root.post(invoiceAt(invoice.ID)+"/cancel", object{"reason": "wrong"}))
	o.paid(t, link, o.razor.payOn(link))
	o.checkoutIs(t, checkout, "unapplied")
}

func TestRefundsOfMoneyPaidOnline(t *testing.T) {
	needs(t, "billing")
	o := takingMoney(t)
	root, owner := o.signedInAs(t, "superadmin@example.com"), o.signedInAs(t, "owner@example.com")
	invoice := o.billed(t, root, o.team)
	_, link := o.startPaying(t, owner, invoice.ID)
	payment := o.razor.payOn(link)
	o.paid(t, link, payment)
	received := root.invoice(invoice.ID).Payments[0].ID
	refundsMade := func(n int) {
		t.Helper()
		if len(o.razor.refunds) != n {
			t.Fatalf("%d refunds at the provider, want %d", len(o.razor.refunds), n)
		}
	}

	// At once.
	first := root.giveBack(received, 900)
	if first.Status != "paid" || !strings.HasPrefix(first.Reference, "rfnd_") {
		t.Errorf("%+v", first)
	}
	refundsMade(1)
	standing(t, root.invoice(invoice.ID), "paid", 4900, 900, 0)
	refusedWith(t, root.post(paymentAt(first.ID)+"/cancel", object{"reason": "x"}), 409, "", "Refund it instead")

	// Later: what is on its way cannot be asked for twice.
	o.razor.set(func() { o.razor.refundsAre = "pending" })
	second := root.giveBack(received, 1000)
	if second.Status != "pending" {
		t.Errorf("%+v", second)
	}
	standing(t, root.invoice(invoice.ID), "paid", 4900, 900, 0)
	refusedWith(t, root.post(paymentAt(received)+"/refund", object{"amountMinor": 3001, "paidOn": today(), "idempotencyKey": uuid.New()}), 422, "amountMinor", "30.00")
	refusedWith(t, root.post(paymentAt(second.ID)+"/settle", object{"status": "paid"}), 409, "", "payment provider")
	made := o.razor.refunds[1]
	made.Status = "processed"
	// Even news that leaves our reference out is of this refund, not another.
	made.Receipt = ""
	for range 2 {
		if r := o.post(t, hookSecret, "refund.processed", refundNews(made)); r.status != 204 {
			t.Fatalf("%d %s", r.status, r.raw)
		}
	}
	standing(t, root.invoice(invoice.ID), "paid", 4900, 1900, 0)

	// The provider made it, and the answer was lost: asking again finds it, and nothing is given twice.
	o.razor.set(func() { o.razor.lose, o.razor.refundsAre = true, "processed" })
	third := root.giveBack(received, 500)
	if third.Status != "pending" {
		t.Errorf("%+v", third)
	}
	o.razor.set(func() { o.razor.lose = false })
	o.reconcile(t)
	o.reconcile(t)
	refundsMade(3)
	standing(t, root.invoice(invoice.ID), "paid", 4900, 2400, 0)

	// Refused: it failed, and the money can be asked for again.
	o.razor.set(func() { o.razor.refuse = "not enough balance" })
	fourth := root.giveBack(received, 500)
	if fourth.Status != "failed" {
		t.Errorf("%+v", fourth)
	}
	o.razor.set(func() { o.razor.refuse = "" })

	// One made on Razorpay's own screens comes onto the books once.
	outside := razorRefund{ID: "rfnd_outside", PaymentID: payment, Amount: 2500, Currency: "USD", Status: "processed"}
	for range 2 {
		if r := o.post(t, hookSecret, "refund.processed", refundNews(outside)); r.status != 204 {
			t.Fatalf("%d %s", r.status, r.raw)
		}
	}
	got := root.invoice(invoice.ID)
	standing(t, got, "refunded", 4900, 4900, 0)
	if len(got.Payments) != 6 || got.Payments[0].Status != "refunded" {
		t.Errorf("%+v", got.Payments)
	}
}

// Without an account nothing of it is there.
func TestWithoutAProviderNothingIsPaidOnline(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	admin, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	invoice := a.billed(t, admin, a.team)
	var v struct{ Payable bool }
	owner.want(200, owner.get(at(a.team, "/billing/invoices/", invoice.ID.String()))).into(t, &v)
	if v.Payable {
		t.Error("offered")
	}
	refusedWith(t, owner.post(payAt(a.team, invoice.ID), nil), 409, "", "not set up")
	visitor := a.browser(t)
	visitor.want(404, visitor.post(razorCallback, object{}))
	var settings struct {
		Online struct{ Provider, CallbackURL string }
	}
	admin.want(200, admin.get(billingAdmin+"/settings")).into(t, &settings)
	if settings.Online.Provider != "" || settings.Online.CallbackURL != "" {
		t.Errorf("%+v", settings)
	}
	if err := billingOf(t, a.world).Reconcile(context.Background()); err != nil {
		t.Error(err)
	}
}
