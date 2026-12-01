package billing

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// PlanResponse is a plan.
type PlanResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceMinor  int64     `json:"priceMinor"`
	Currency    string    `json:"currency"`
	Interval    Interval  `json:"interval"`
	Features    []string  `json:"features"`
	Limits      Limits    `json:"limits"`
	TrialDays   int       `json:"trialDays"`
	Active      bool      `json:"active"`
	// Subscribers is how many teams are on it; shown to administrators, 0 elsewhere.
	Subscribers int `json:"subscribers"`
}

// UsageResponse is how much of something a team has, and may have.
type UsageResponse struct {
	What  string `json:"what"`
	Used  int    `json:"used"`
	Limit *int   `json:"limit"`
}

// SubscriptionResponse is a team's plan.
type SubscriptionResponse struct {
	ID          uuid.UUID          `json:"id"`
	TeamID      uuid.UUID          `json:"teamId"`
	TeamName    string             `json:"teamName"`
	PlanID      uuid.UUID          `json:"planId"`
	PlanName    string             `json:"planName"`
	Status      SubscriptionStatus `json:"status"`
	PriceMinor  int64              `json:"priceMinor"`
	Currency    string             `json:"currency"`
	Interval    Interval           `json:"interval"`
	StartedOn   string             `json:"startedOn"`
	PeriodStart string             `json:"periodStart"`
	PeriodEnd   *string            `json:"periodEnd"`
	CancelledAt *time.Time         `json:"cancelledAt"`
	// TrialEndsOn is the day a free trial ends, and CouponCode and what follows the discount agreed, if any.
	TrialEndsOn   *string `json:"trialEndsOn"`
	CouponCode    string  `json:"couponCode"`
	DiscountBps   int     `json:"discountBps"`
	DiscountMinor int64   `json:"discountMinor"`
	DiscountLeft  *int    `json:"discountLeft"`
}

// CouponResponse is a discount on offer, as administrators see it.
type CouponResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Description string    `json:"description"`
	PercentBps  int       `json:"percentBps"`
	AmountMinor int64     `json:"amountMinor"`
	Currency    string    `json:"currency"`
	Periods     *int      `json:"periods"`
	MaxUses     *int      `json:"maxUses"`
	ValidUntil  *string   `json:"validUntil"`
	Active      bool      `json:"active"`
	Uses        int       `json:"uses"`
	CreatedAt   time.Time `json:"createdAt"`
}

// InvoiceResponse is an invoice in a list.
type InvoiceResponse struct {
	ID               uuid.UUID     `json:"id"`
	Number           *string       `json:"number"`
	TeamID           uuid.UUID     `json:"teamId"`
	TeamName         string        `json:"teamName"`
	Status           InvoiceStatus `json:"status"`
	Overdue          bool          `json:"overdue"`
	Currency         string        `json:"currency"`
	SubtotalMinor    int64         `json:"subtotalMinor"`
	DiscountMinor    int64         `json:"discountMinor"`
	DiscountLabel    string        `json:"discountLabel"`
	TaxLabel         string        `json:"taxLabel"`
	TaxRateBps       int           `json:"taxRateBps"`
	TaxMinor         int64         `json:"taxMinor"`
	TotalMinor       int64         `json:"totalMinor"`
	PaidMinor        int64         `json:"paidMinor"`
	RefundedMinor    int64         `json:"refundedMinor"`
	PendingMinor     int64         `json:"pendingMinor"`
	CreditedMinor    int64         `json:"creditedMinor"`
	OutstandingMinor int64         `json:"outstandingMinor"`
	IssuedAt         *time.Time    `json:"issuedAt"`
	DueOn            *string       `json:"dueOn"`
	PeriodStart      *string       `json:"periodStart"`
	PeriodEnd        *string       `json:"periodEnd"`
	CreatedAt        time.Time     `json:"createdAt"`
}

// ItemResponse is a line of an invoice.
type ItemResponse struct {
	Description     string `json:"description"`
	Quantity        int    `json:"quantity"`
	UnitAmountMinor int64  `json:"unitAmountMinor"`
	AmountMinor     int64  `json:"amountMinor"`
}

// InvoiceDetailResponse is an invoice with its lines and, for those who may see them, its payments.
type InvoiceDetailResponse struct {
	InvoiceResponse
	Notes      string         `json:"notes"`
	BilledTo   Party          `json:"billedTo"`
	BilledFrom Party          `json:"billedFrom"`
	Items      []ItemResponse `json:"items"`
	// Payments is null for someone who may not see them.
	Payments []PaymentResponse `json:"payments"`
	// Payable says the one asking can pay what is left online now.
	Payable bool `json:"payable"`
	// TaxLines are the parts of the tax, where it has parts, with what GST has said on the document.
	TaxLines      []TaxLine `json:"taxLines"`
	PlaceOfSupply string    `json:"placeOfSupply"`
	TaxCode       string    `json:"taxCode"`
	TaxNote       string    `json:"taxNote"`
	// CreditNotes were made against this invoice; AppliedCredit was brought to it from others.
	CreditNotes   []CreditNoteResponse  `json:"creditNotes"`
	AppliedCredit []ApplicationResponse `json:"appliedCredit"`
}

// CreditNoteResponse is a credit note against an invoice.
type CreditNoteResponse struct {
	ID            uuid.UUID `json:"id"`
	Number        string    `json:"number"`
	TotalMinor    int64     `json:"totalMinor"`
	TaxMinor      int64     `json:"taxMinor"`
	ForgivenMinor int64     `json:"forgivenMinor"`
	BalanceMinor  int64     `json:"balanceMinor"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	IssuedAt      time.Time `json:"issuedAt"`
}

// ApplicationResponse is credit brought to an invoice.
type ApplicationResponse struct {
	CreditNoteNumber string `json:"creditNoteNumber"`
	AmountMinor      int64  `json:"amountMinor"`
}

// DetailsResponse is who a team is billed as.
type DetailsResponse struct {
	LegalName string `json:"legalName"`
	Address   string `json:"address"`
	Country   string `json:"country"`
	State     string `json:"state"`
	TaxID     string `json:"taxId"`
}

// CreditResponse is what a team has to use in one currency.
type CreditResponse struct {
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amountMinor"`
}

// PaymentResponse is a record of money. Notes, the reason for cancelling and who recorded it are given to
// administrators only.
type PaymentResponse struct {
	ID               uuid.UUID     `json:"id"`
	InvoiceID        uuid.UUID     `json:"invoiceId"`
	InvoiceNumber    string        `json:"invoiceNumber"`
	TeamID           uuid.UUID     `json:"teamId"`
	TeamName         string        `json:"teamName"`
	Kind             PaymentKind   `json:"kind"`
	RefundsPaymentID *uuid.UUID    `json:"refundsPaymentId"`
	Provider         string        `json:"provider"`
	Status           PaymentStatus `json:"status"`
	AmountMinor      int64         `json:"amountMinor"`
	RefundedMinor    int64         `json:"refundedMinor"`
	Currency         string        `json:"currency"`
	Reference        string        `json:"reference"`
	PaidOn           string        `json:"paidOn"`
	Notes            string        `json:"notes"`
	CancelReason     string        `json:"cancelReason"`
	RecordedBy       string        `json:"recordedBy"`
	CreatedAt        time.Time     `json:"createdAt"`
}

// BalanceResponse is the money of one currency.
type BalanceResponse struct {
	Currency         string `json:"currency"`
	OutstandingMinor int64  `json:"outstandingMinor"`
	OverdueMinor     int64  `json:"overdueMinor"`
	ReceivedMinor    int64  `json:"receivedMinor"`
}

// Handler answers the addresses of billing: a team's own, and those of the platform's administrators.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
	Guard     rbac.Guard
	// AppOrigin is where the application is reached, for the address a payment provider is to be given.
	AppOrigin string
	// Languages says what each reader reads, for the documents.
	Languages notifications.Languages
}

// Routes adds every billing address. They go behind authentication; each says what it asks of the caller.
func (h Handler) Routes(r chi.Router, signedIn func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	r.With(signedIn).Get("/billing/currencies", handle(h.currencies))
	r.With(signedIn).Get("/billing/plans", handle(h.offered))
	r.With(signedIn).Get("/billing/states", handle(h.states))

	in := func(permission rbac.Permission) chi.Router { return r.With(h.Guard.RequireTeam(permission)) }
	const team = "/teams/{teamId}/billing"
	in(ReadSubscription).Get(team, handle(h.teamSummary))
	in(ReadInvoices).Get(team+"/invoices", handle(h.teamInvoices))
	in(ReadInvoices).Get(team+"/invoices/{invoiceId}", handle(h.teamInvoice))
	in(ReadInvoices).Get(team+"/invoices/{invoiceId}/pdf", handle(h.teamPDF))
	in(ReadPayments).Get(team+"/payments", handle(h.teamPayments))
	in(ReadInvoices).Get(team+"/credit-notes/{creditNoteId}/pdf", handle(h.teamCreditNotePDF))
	in(ReadSubscription).Get(team+"/details", handle(h.details))
	in(UpdateDetails).Put(team+"/details", handle(h.saveDetails))
	in(ReadSubscription).Get(team+"/autopay", handle(h.autopay))
	in(UpdateDetails).Post(team+"/autopay", handle(h.startAutopay))
	in(UpdateDetails).Post(team+"/autopay/check", handle(h.checkAutopay))
	in(UpdateDetails).Delete(team+"/autopay", handle(h.removeAutopay))
	in(PayInvoices).Post(team+"/invoices/{invoiceId}/pay", handle(h.pay))
	in(PayInvoices).Post(team+"/checkouts/{checkoutId}/check", handle(h.check))

	may := func(permission rbac.Permission) chi.Router { return r.With(h.Guard.Require(permission)) }
	const admin = "/admin/billing"
	may(ReadAllInvoices).Get(admin+"/summary", handle(h.summary))
	may(ReadAllSubscriptions).Get(admin+"/teams", handle(h.customers))
	may(ReadPlans).Get(admin+"/plans", handle(h.plans))
	may(CreatePlans).Post(admin+"/plans", handle(h.createPlan))
	may(UpdatePlans).Patch(admin+"/plans/{planId}", handle(h.updatePlan))
	may(ReadPlans).Get(admin+"/coupons", handle(h.coupons))
	may(CreatePlans).Post(admin+"/coupons", handle(h.createCoupon))
	may(UpdatePlans).Patch(admin+"/coupons/{couponId}", handle(h.updateCoupon))
	may(ReadAllSubscriptions).Get(admin+"/subscriptions", handle(h.subscriptions))
	may(UpdateSubscriptions).Post(admin+"/subscriptions", handle(h.subscribe))
	may(UpdateSubscriptions).Post(admin+"/subscriptions/{subscriptionId}/cancel", handle(h.cancelSubscription))
	may(ReadAllInvoices).Get(admin+"/invoices", handle(h.invoices))
	may(CreateInvoices).Post(admin+"/invoices", handle(h.createInvoice))
	may(ReadAllInvoices).Get(admin+"/invoices/{invoiceId}", handle(h.invoice))
	may(UpdateInvoices).Patch(admin+"/invoices/{invoiceId}", handle(h.updateInvoice))
	may(UpdateInvoices).Post(admin+"/invoices/{invoiceId}/issue", handle(h.issue))
	may(UpdateInvoices).Post(admin+"/invoices/{invoiceId}/cancel", handle(h.cancelInvoice))
	may(ReadAllInvoices).Get(admin+"/invoices/{invoiceId}/pdf", handle(h.pdf))
	may(ReadAllInvoices).Get(admin+"/credit-notes/{creditNoteId}/pdf", handle(h.creditNotePDF))
	may(CreatePayments).Post(admin+"/invoices/{invoiceId}/payments", handle(h.recordPayment))
	may(ReadAllPayments).Get(admin+"/payments", handle(h.payments))
	may(UpdatePayments).Post(admin+"/payments/{paymentId}/settle", handle(h.settle))
	may(UpdatePayments).Post(admin+"/payments/{paymentId}/cancel", handle(h.cancelPayment))
	may(UpdatePayments).Post(admin+"/payments/{paymentId}/refund", handle(h.refund))
	may(ReadAllPayments).Get(admin+"/unapplied", handle(h.unapplied))
	may(UpdatePayments).Post(admin+"/unapplied/{checkoutId}/return", handle(h.giveBack))
	may(ReadBillingSettings).Get(admin+"/settings", handle(h.settings))
	may(UpdateBillingSettings).Put(admin+"/settings", handle(h.saveSettings))
}

// Writing dates, and reading them.

func date(t time.Time) string { return t.Format(time.DateOnly) }

func maybeDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

// readDate reads a date such as "2026-11-28"; nil for an empty one.
func readDate(field, value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return nil, httpx.InvalidField(field, "Enter a date.")
	}
	return &t, nil
}

func planResponse(p Plan) PlanResponse {
	if p.Features == nil {
		p.Features = []string{}
	}
	return PlanResponse(p)
}

func subscriptionResponse(s Subscription, teamName string) SubscriptionResponse {
	return SubscriptionResponse{
		ID: s.ID, TeamID: s.TeamID, TeamName: teamName, PlanID: s.PlanID, PlanName: s.PlanName, Status: s.Status,
		PriceMinor: s.PriceMinor, Currency: s.Currency, Interval: s.Interval, StartedOn: date(s.StartedOn),
		PeriodStart: date(s.PeriodStart), PeriodEnd: maybeDate(s.PeriodEnd), CancelledAt: s.CancelledAt,
		TrialEndsOn: maybeDate(s.TrialEndsOn), CouponCode: s.CouponCode, DiscountBps: s.DiscountBps, DiscountMinor: s.DiscountMinor,
		DiscountLeft: s.DiscountLeft,
	}
}

func (h Handler) invoiceResponse(i Invoice) InvoiceResponse {
	return InvoiceResponse{
		ID: i.ID, Number: i.Number, TeamID: i.TeamID, TeamName: i.TeamName, Status: i.Status, Overdue: i.Overdue(h.Service.Today()),
		Currency: i.Currency, SubtotalMinor: i.SubtotalMinor, DiscountMinor: i.DiscountMinor, DiscountLabel: i.DiscountLabel,
		TaxLabel: i.TaxLabel, TaxRateBps: i.TaxRateBps, TaxMinor: i.TaxMinor,
		TotalMinor: i.TotalMinor, PaidMinor: i.PaidMinor, RefundedMinor: i.RefundedMinor, PendingMinor: i.PendingMinor,
		CreditedMinor: i.CreditedMinor, OutstandingMinor: i.Outstanding(), IssuedAt: i.IssuedAt, DueOn: maybeDate(i.DueOn), PeriodStart: maybeDate(i.PeriodStart),
		PeriodEnd: maybeDate(i.PeriodEnd), CreatedAt: i.CreatedAt,
	}
}

func paymentResponse(p Payment, administrator bool) PaymentResponse {
	out := PaymentResponse{
		ID: p.ID, InvoiceID: p.InvoiceID, InvoiceNumber: p.InvoiceNumber, TeamID: p.TeamID, TeamName: p.TeamName, Kind: p.Kind,
		RefundsPaymentID: p.RefundsPaymentID, Provider: p.Provider, Status: p.Status, AmountMinor: p.AmountMinor,
		RefundedMinor: p.RefundedMinor, Currency: p.Currency, Reference: p.Reference, PaidOn: date(p.PaidOn), CreatedAt: p.CreatedAt,
	}
	if administrator {
		out.Notes, out.CancelReason, out.RecordedBy = p.Notes, p.CancelReason, p.RecordedBy
	}
	return out
}

// Reading requests.

// pathID reads an id from the path. One that is not an id names nothing.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, httpx.NotFound()
	}
	return id, nil
}

func admitted(r *http.Request) (rbac.TeamAccess, error) {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return access, httpx.NotFound()
	}
	return access, nil
}

var (
	invoiceStatuses = []string{"draft", "pending", "partially_paid", "paid", "refunded", "cancelled", "overdue"}
	paymentStatuses = []string{"pending", "paid", "failed", "refunded", "cancelled"}
)

// listQuery reads paging, order, search and filters. Filters not among the allowed values are refused.
func listQuery(r *http.Request, statuses []string, sorts ...string) (ListQuery, httpx.ListParams, error) {
	params, err := httpx.ParseList(r, sorts...)
	if err != nil {
		return ListQuery{}, params, err
	}
	words := []rune(strings.TrimSpace(r.URL.Query().Get("q")))
	query := ListQuery{
		Search: string(words[:min(len(words), 100)]), Sort: params.Sort, Descending: params.Descending,
		Limit: params.PageSize, Offset: params.Offset(),
	}
	one := func(name string, allowed []string) (string, error) {
		value := r.URL.Query().Get(name)
		if value == "" || slices.Contains(allowed, value) {
			return value, nil
		}
		return "", httpx.InvalidField(name, "Choose one of: "+strings.Join(allowed, ", ")+".")
	}
	if query.Status, err = one("status", statuses); err != nil {
		return query, params, err
	}
	if query.Kind, err = one("kind", []string{"payment", "refund"}); err != nil {
		return query, params, err
	}
	for name, into := range map[string]**uuid.UUID{"teamId": &query.TeamID, "invoiceId": &query.InvoiceID} {
		if raw := r.URL.Query().Get(name); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return query, params, httpx.InvalidField(name, "Choose from the list.")
			}
			*into = &id
		}
	}
	return query, params, nil
}

func (h Handler) currencies(w http.ResponseWriter, _ *http.Request) error {
	httpx.JSON(w, http.StatusOK, map[string]any{"items": Currencies})
	return nil
}

func (h Handler) offered(w http.ResponseWriter, r *http.Request) error {
	plans, err := h.Service.Plans(r.Context())
	if err != nil {
		return err
	}
	items := []PlanResponse{}
	for _, p := range plans {
		if p.Active {
			p.Subscribers = 0
			items = append(items, planResponse(p))
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func balances(list []Balance) []BalanceResponse {
	out := make([]BalanceResponse, len(list))
	for i, b := range list {
		out[i] = BalanceResponse(b)
	}
	return out
}

func (h Handler) teamSummary(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	sub, err := h.Service.Running(r.Context(), access.TeamID)
	if err != nil {
		return err
	}
	out := struct {
		Subscription *SubscriptionResponse `json:"subscription"`
		// Balances is null for someone who may not see invoices. Received is since 1 January.
		Balances []BalanceResponse `json:"balances"`
		// Usage is what the team has of what a plan can limit, and may have.
		Usage []UsageResponse `json:"usage"`
		// Credit is what the team has to use on later invoices; null for someone who may not see invoices.
		Credit []CreditResponse `json:"credit"`
	}{Usage: []UsageResponse{}}
	used, err := h.Service.Used(r.Context(), access.TeamID)
	if err != nil {
		return err
	}
	for _, u := range used {
		out.Usage = append(out.Usage, UsageResponse{What: u.What, Used: u.Used, Limit: u.Limit})
	}
	if sub != nil {
		response := subscriptionResponse(*sub, "")
		out.Subscription = &response
	}
	if access.Permissions.Has(ReadInvoices) {
		today := h.Service.Today()
		list, err := h.Service.Balances(r.Context(), &access.TeamID, time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			return err
		}
		out.Balances = balances(list)
		credits, err := h.Service.Credits(r.Context(), access.TeamID)
		if err != nil {
			return err
		}
		out.Credit = make([]CreditResponse, len(credits))
		for i, c := range credits {
			out.Credit[i] = CreditResponse(c)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (h Handler) listInvoices(w http.ResponseWriter, r *http.Request, teamID *uuid.UUID) error {
	statuses := invoiceStatuses
	if teamID != nil {
		statuses = invoiceStatuses[1:] // a team never sees a draft
	}
	query, params, err := listQuery(r, statuses, "-createdAt", "number", "dueOn", "total", "team")
	if err != nil {
		return err
	}
	if teamID != nil {
		// The team of the path, whatever else was asked.
		query.TeamID, query.IssuedOnly = teamID, true
	}
	found, total, err := h.Service.Invoices(r.Context(), query)
	if err != nil {
		return err
	}
	items := make([]InvoiceResponse, len(found))
	for i, invoice := range found {
		items[i] = h.invoiceResponse(invoice)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) teamInvoices(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	return h.listInvoices(w, r, &access.TeamID)
}

func (h Handler) invoices(w http.ResponseWriter, r *http.Request) error {
	return h.listInvoices(w, r, nil)
}

// detail describes an invoice, with its payments if the reader may see them.
func (h Handler) detail(ctx context.Context, d Detail, payments, administrator bool) (InvoiceDetailResponse, error) {
	out := InvoiceDetailResponse{
		InvoiceResponse: h.invoiceResponse(d.Invoice), Notes: d.Notes, BilledTo: d.BilledTo, BilledFrom: d.BilledFrom,
		Items: make([]ItemResponse, len(d.Items)),
	}
	for i, item := range d.Items {
		out.Items[i] = ItemResponse{Description: item.Description, Quantity: item.Quantity, UnitAmountMinor: item.UnitMinor, AmountMinor: item.AmountMinor}
	}
	if err := h.credit(ctx, d, &out); err != nil {
		return out, err
	}
	if payments {
		list, _, err := h.Service.Payments(ctx, ListQuery{InvoiceID: &d.ID, TeamID: &d.TeamID, Sort: "createdAt", Limit: 500})
		if err != nil {
			return out, err
		}
		out.Payments = make([]PaymentResponse, len(list))
		for i, p := range list {
			out.Payments[i] = paymentResponse(p, administrator)
		}
	}
	return out, nil
}

// credit adds the tax's parts and the credit of an invoice to its answer.
func (h Handler) credit(ctx context.Context, d Detail, out *InvoiceDetailResponse) error {
	out.TaxLines, out.PlaceOfSupply, out.TaxCode, out.TaxNote = d.TaxLines, d.PlaceOfSupply, d.TaxCode, d.TaxNote
	if out.TaxLines == nil {
		out.TaxLines = []TaxLine{}
	}
	notes, err := h.Service.CreditNotes(ctx, d.ID)
	if err != nil {
		return err
	}
	out.CreditNotes = make([]CreditNoteResponse, len(notes))
	for i, n := range notes {
		out.CreditNotes[i] = CreditNoteResponse{
			ID: n.ID, Number: n.Number, TotalMinor: n.TotalMinor, TaxMinor: n.TaxMinor, ForgivenMinor: n.ForgivenMinor,
			BalanceMinor: n.BalanceMinor, Currency: n.Currency, Reason: n.Reason, IssuedAt: n.IssuedAt,
		}
	}
	applied, err := h.Service.Applications(ctx, d.ID)
	if err != nil {
		return err
	}
	out.AppliedCredit = make([]ApplicationResponse, len(applied))
	for i, a := range applied {
		out.AppliedCredit[i] = ApplicationResponse{CreditNoteNumber: a.CreditNoteNumber, AmountMinor: a.AmountMinor}
	}
	return nil
}

func (h Handler) teamDetail(r *http.Request) (Detail, rbac.TeamAccess, error) {
	access, err := admitted(r)
	if err != nil {
		return Detail{}, access, err
	}
	id, err := pathID(r, "invoiceId")
	if err != nil {
		return Detail{}, access, err
	}
	d, err := h.Service.TeamInvoice(r.Context(), access.TeamID, id)
	return d, access, err
}

func (h Handler) teamInvoice(w http.ResponseWriter, r *http.Request) error {
	d, access, err := h.teamDetail(r)
	if err != nil {
		return err
	}
	out, err := h.detail(r.Context(), d, access.Permissions.Has(ReadPayments), false)
	if err != nil {
		return err
	}
	out.Payable = access.Permissions.Has(PayInvoices) && h.Service.Payable(d.Invoice)
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

// document sends an invoice as a file to keep.
func (h Handler) document(w http.ResponseWriter, r *http.Request, d Detail) error {
	words, err := h.words(r)
	if err != nil {
		return err
	}
	data, err := PDF(d, h.Service.Today(), words)
	if err != nil {
		return err
	}
	name := "draft-invoice.pdf"
	if d.Number != nil {
		name = *d.Number + ".pdf"
	}
	sendPDF(w, name, data)
	return nil
}

// words chooses the language of a document: the one asked for, if there is such a language, and otherwise the
// reader's own. A program using a key has none but what it asks in.
func (h Handler) words(r *http.Request) (Words, error) {
	ctx := r.Context()
	language := r.URL.Query().Get("language")
	if language != "" {
		known, err := h.Languages.Known(ctx, language)
		if err != nil {
			return Words{}, err
		}
		if !known {
			language = ""
		}
	}
	if language == "" {
		var reader *uuid.UUID
		if who, ok := principal.From(ctx); ok && who.Key == nil {
			reader = &who.UserID
		}
		var err error
		if language, err = h.Languages.For(ctx, reader); err != nil {
			return Words{}, err
		}
	}
	return Words{Language: language, Say: func(text string) string { return h.Languages.Say(ctx, language, text) }}, nil
}

func (h Handler) teamPDF(w http.ResponseWriter, r *http.Request) error {
	d, _, err := h.teamDetail(r)
	if err != nil {
		return err
	}
	return h.document(w, r, d)
}

func (h Handler) listPayments(w http.ResponseWriter, r *http.Request, teamID *uuid.UUID) error {
	query, params, err := listQuery(r, paymentStatuses, "-createdAt", "paidOn", "amount", "team")
	if err != nil {
		return err
	}
	if teamID != nil {
		query.TeamID = teamID
	}
	found, total, err := h.Service.Payments(r.Context(), query)
	if err != nil {
		return err
	}
	items := make([]PaymentResponse, len(found))
	for i, p := range found {
		items[i] = paymentResponse(p, teamID == nil)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) teamPayments(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	return h.listPayments(w, r, &access.TeamID)
}

func (h Handler) payments(w http.ResponseWriter, r *http.Request) error {
	return h.listPayments(w, r, nil)
}

func (h Handler) summary(w http.ResponseWriter, r *http.Request) error {
	list, err := h.Service.Balances(r.Context(), nil, h.Service.Today().AddDate(0, 0, -30))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"balances": balances(list)})
	return nil
}

func (h Handler) customers(w http.ResponseWriter, r *http.Request) error {
	query, params, err := listQuery(r, nil, "name")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Customers(r.Context(), query)
	if err != nil {
		return err
	}
	type customer struct {
		ID             uuid.UUID  `json:"id"`
		Name           string     `json:"name"`
		OwnerName      string     `json:"ownerName"`
		PlanName       string     `json:"planName"`
		SubscriptionID *uuid.UUID `json:"subscriptionId"`
	}
	items := make([]customer, len(found))
	for i, c := range found {
		items[i] = customer(c)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) plans(w http.ResponseWriter, r *http.Request) error {
	plans, err := h.Service.Plans(r.Context())
	if err != nil {
		return err
	}
	items := make([]PlanResponse, len(plans))
	for i, p := range plans {
		items[i] = planResponse(p)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

type planRequest struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	PriceMinor  int64    `json:"priceMinor"`
	Currency    string   `json:"currency"`
	Interval    Interval `json:"interval"`
	Features    []string `json:"features"`
	Limits      Limits   `json:"limits"`
	TrialDays   int      `json:"trialDays"`
	Active      bool     `json:"active"`
}

func (h Handler) answerPlan(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	plan, err := h.Service.Plan(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, planResponse(plan))
	return nil
}

func (h Handler) createPlan(w http.ResponseWriter, r *http.Request) error {
	var input planRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	id, err := h.Service.CreatePlan(r.Context(), PlanInput(input))
	if err != nil {
		return err
	}
	return h.answerPlan(w, r, http.StatusCreated, id)
}

func (h Handler) updatePlan(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "planId")
	if err != nil {
		return err
	}
	var input planRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.UpdatePlan(r.Context(), id, PlanInput(input)); err != nil {
		return err
	}
	return h.answerPlan(w, r, http.StatusOK, id)
}

func (h Handler) subscriptions(w http.ResponseWriter, r *http.Request) error {
	query, params, err := listQuery(r, []string{"active", "cancelled"}, "-createdAt", "team", "periodEnd")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Subscriptions(r.Context(), query)
	if err != nil {
		return err
	}
	items := make([]SubscriptionResponse, len(found))
	for i, s := range found {
		items[i] = subscriptionResponse(s.Subscription, s.TeamName)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) subscribe(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		TeamID       uuid.UUID `json:"teamId"`
		PlanID       uuid.UUID `json:"planId"`
		StartsOn     string    `json:"startsOn"`
		CouponCode   string    `json:"couponCode"`
		WithoutTrial bool      `json:"withoutTrial"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	starts, err := readDate("startsOn", input.StartsOn)
	if err != nil {
		return err
	}
	if _, err := h.Service.Subscribe(r.Context(), input.TeamID, input.PlanID, NewSubscription{
		StartsOn: starts, Coupon: input.CouponCode, WithoutTrial: input.WithoutTrial,
	}); err != nil {
		return err
	}
	sub, err := h.Service.Running(r.Context(), input.TeamID)
	if err != nil {
		return err
	}
	if sub == nil {
		return httpx.Conflict("The plan changed again. Reload the page.")
	}
	httpx.JSON(w, http.StatusCreated, subscriptionResponse(*sub, ""))
	return nil
}

func (h Handler) cancelSubscription(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "subscriptionId")
	if err != nil {
		return err
	}
	if err := h.Service.CancelSubscription(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type invoiceRequest struct {
	TeamID   uuid.UUID `json:"teamId"`
	Currency string    `json:"currency"`
	Items    []struct {
		Description     string `json:"description"`
		Quantity        int    `json:"quantity"`
		UnitAmountMinor int64  `json:"unitAmountMinor"`
	} `json:"items"`
	TaxRateBps *int    `json:"taxRateBps"`
	TaxLabel   *string `json:"taxLabel"`
	DueOn      string  `json:"dueOn"`
	Notes      string  `json:"notes"`
}

func (in invoiceRequest) draft() (DraftInput, error) {
	due, err := readDate("dueOn", in.DueOn)
	if err != nil {
		return DraftInput{}, err
	}
	out := DraftInput{Currency: in.Currency, TaxRateBps: in.TaxRateBps, TaxLabel: in.TaxLabel, DueOn: due, Notes: in.Notes}
	for _, item := range in.Items {
		out.Items = append(out.Items, Item{Description: item.Description, Quantity: item.Quantity, UnitMinor: item.UnitAmountMinor})
	}
	return out, nil
}

// answerInvoice sends an invoice as an administrator sees it.
func (h Handler) answerInvoice(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	d, err := h.Service.Invoice(r.Context(), id)
	if err != nil {
		return err
	}
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	payments, err := h.Guard.Authorizer.Allowed(r.Context(), who.UserID, ReadAllPayments)
	if err != nil {
		return err
	}
	out, err := h.detail(r.Context(), d, payments, true)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, out)
	return nil
}

func (h Handler) createInvoice(w http.ResponseWriter, r *http.Request) error {
	var input invoiceRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	draft, err := input.draft()
	if err != nil {
		return err
	}
	id, err := h.Service.CreateDraft(r.Context(), input.TeamID, draft)
	if err != nil {
		return err
	}
	return h.answerInvoice(w, r, http.StatusCreated, id)
}

func (h Handler) invoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	return h.answerInvoice(w, r, http.StatusOK, id)
}

func (h Handler) updateInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	var input invoiceRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	draft, err := input.draft()
	if err != nil {
		return err
	}
	if err := h.Service.UpdateDraft(r.Context(), id, draft); err != nil {
		return err
	}
	return h.answerInvoice(w, r, http.StatusOK, id)
}

// on does one thing to the invoice in the path and answers with it.
func (h Handler) on(w http.ResponseWriter, r *http.Request, do func(context.Context, uuid.UUID) error) error {
	id, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	if err := do(r.Context(), id); err != nil {
		return err
	}
	return h.answerInvoice(w, r, http.StatusOK, id)
}

func (h Handler) issue(w http.ResponseWriter, r *http.Request) error {
	return h.on(w, r, h.Service.Issue)
}

func (h Handler) cancelInvoice(w http.ResponseWriter, r *http.Request) error {
	return h.on(w, r, h.Service.CancelInvoice)
}

func (h Handler) pdf(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	d, err := h.Service.Invoice(r.Context(), id)
	if err != nil {
		return err
	}
	return h.document(w, r, d)
}

// answerPayment sends a record of money as an administrator sees it.
func (h Handler) answerPayment(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	payment, err := h.Service.Payment(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, paymentResponse(payment, true))
	return nil
}

type moneyRequest struct {
	AmountMinor    int64     `json:"amountMinor"`
	PaidOn         string    `json:"paidOn"`
	Reference      string    `json:"reference"`
	Notes          string    `json:"notes"`
	IdempotencyKey uuid.UUID `json:"idempotencyKey"`
}

func (in moneyRequest) day() (time.Time, error) {
	paid, err := readDate("paidOn", in.PaidOn)
	if err != nil {
		return time.Time{}, err
	}
	if paid == nil {
		return time.Time{}, httpx.InvalidField("paidOn", "Enter the date.")
	}
	return *paid, nil
}

func (h Handler) recordPayment(w http.ResponseWriter, r *http.Request) error {
	invoiceID, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	var input struct {
		moneyRequest
		Currency string `json:"currency"`
		// Status is "paid", or "pending" for money promised and not yet received.
		Status string `json:"status"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if input.Status != string(PaymentPaid) && input.Status != string(PaymentPending) {
		return httpx.InvalidField("status", "Choose received or awaited.")
	}
	paidOn, err := input.day()
	if err != nil {
		return err
	}
	id, err := h.Service.Record(r.Context(), invoiceID, NewPayment{
		AmountMinor: input.AmountMinor, Currency: input.Currency, PaidOn: paidOn, Reference: input.Reference, Notes: input.Notes,
		Awaited: input.Status == string(PaymentPending), Key: input.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	return h.answerPayment(w, r, http.StatusCreated, id)
}

func (h Handler) settle(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "paymentId")
	if err != nil {
		return err
	}
	var input struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if input.Status != string(PaymentPaid) && input.Status != string(PaymentFailed) {
		return httpx.InvalidField("status", "Choose received or failed.")
	}
	if err := h.Service.Settle(r.Context(), id, input.Status == string(PaymentPaid)); err != nil {
		return err
	}
	return h.answerPayment(w, r, http.StatusOK, id)
}

func (h Handler) cancelPayment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "paymentId")
	if err != nil {
		return err
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.CancelPayment(r.Context(), id, input.Reason); err != nil {
		return err
	}
	return h.answerPayment(w, r, http.StatusOK, id)
}

func (h Handler) refund(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "paymentId")
	if err != nil {
		return err
	}
	var input moneyRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	paidOn, err := input.day()
	if err != nil {
		return err
	}
	refund, err := h.Service.Refund(r.Context(), id, NewRefund{
		AmountMinor: input.AmountMinor, PaidOn: paidOn, Reference: input.Reference, Notes: input.Notes, Key: input.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	return h.answerPayment(w, r, http.StatusCreated, refund)
}

// settled is the settings as answered: with what is set up for taking money online, which is not changed here.
func (h Handler) settled(settings Settings) any {
	online := Online{Provider: h.Service.ProviderName()}
	if online.Provider != "" {
		online.CallbackURL = h.AppOrigin + "/api/v1/billing/" + online.Provider + "/callback"
	}
	return struct {
		Settings
		Online Online `json:"online"`
	}{settings, online}
}

func (h Handler) settings(w http.ResponseWriter, r *http.Request) error {
	settings, err := h.Service.Settings(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, h.settled(settings))
	return nil
}

func (h Handler) saveSettings(w http.ResponseWriter, r *http.Request) error {
	var input Settings
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	settings, err := h.Service.SaveSettings(r.Context(), input)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, h.settled(settings))
	return nil
}
