// Package billing owns what teams are charged and what they have paid: plans, subscriptions, invoices and payments.
//
// The four are kept apart. A subscription holds the price agreed; an invoice asks for money and, once issued, never
// changes what it asks; a payment or refund is a record of money moving, corrected by cancelling it or by another
// record, never rewritten. An invoice's standing follows from its payments.
//
// Money is taken in cash, which an administrator records through a Provider, or online through a payment gateway.
package billing

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/billing/gateway"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards billing within a team, and across the platform.
const (
	ReadSubscription rbac.Permission = "team:billing.subscription.read"
	ReadInvoices     rbac.Permission = "team:billing.invoice.read"
	ReadPayments     rbac.Permission = "team:billing.payment.read"
	UpdateDetails    rbac.Permission = "team:billing.details.update"
	PayInvoices      rbac.Permission = "team:billing.payment.create"

	ReadPlans             rbac.Permission = "platform:billing.plan.read"
	CreatePlans           rbac.Permission = "platform:billing.plan.create"
	UpdatePlans           rbac.Permission = "platform:billing.plan.update"
	ReadAllSubscriptions  rbac.Permission = "platform:billing.subscription.read"
	UpdateSubscriptions   rbac.Permission = "platform:billing.subscription.update"
	ReadAllInvoices       rbac.Permission = "platform:billing.invoice.read"
	CreateInvoices        rbac.Permission = "platform:billing.invoice.create"
	UpdateInvoices        rbac.Permission = "platform:billing.invoice.update"
	ReadAllPayments       rbac.Permission = "platform:billing.payment.read"
	CreatePayments        rbac.Permission = "platform:billing.payment.create"
	UpdatePayments        rbac.Permission = "platform:billing.payment.update"
	ReadBillingSettings   rbac.Permission = "platform:settings.settings.read"
	UpdateBillingSettings rbac.Permission = "platform:settings.settings.update"
)

// ErrNotFound means there is no such record.
var ErrNotFound = errors.New("no such billing record")

// ErrKeyUsed means another request recorded money under the same key.
var ErrKeyUsed = errors.New("this request has recorded a payment already")

// ErrCodeTaken means a plan, or a coupon, has the code.
var ErrCodeTaken = errors.New("this code is taken")

// Interval is how often a plan is paid for.
type Interval string

const (
	Monthly Interval = "month"
	Yearly  Interval = "year"
	Once    Interval = "once"
)

// Plan is something a team can subscribe to.
type Plan struct {
	ID          uuid.UUID
	Code        string
	Name        string
	Description string
	PriceMinor  int64
	Currency    string
	Interval    Interval
	Features    []string
	Limits      Limits
	// TrialDays is how long a team's first plan is free, before the first period that is paid for; 0 for no trial.
	TrialDays int
	// Active plans can be subscribed to.
	Active      bool
	Subscribers int
}

// SubscriptionStatus is where a subscription stands.
type SubscriptionStatus string

const (
	Running   SubscriptionStatus = "active"
	Cancelled SubscriptionStatus = "cancelled"
)

// Subscription is a team's agreement to a plan, at the price agreed.
type Subscription struct {
	ID         uuid.UUID
	TeamID     uuid.UUID
	PlanID     uuid.UUID
	PlanName   string
	Status     SubscriptionStatus
	PriceMinor int64
	Currency   string
	Interval   Interval
	// StartedOn is what periods are counted from.
	StartedOn   time.Time
	PeriodStart time.Time
	// PeriodEnd is the first day after the period; nil for a plan paid once.
	PeriodEnd   *time.Time
	CancelledAt *time.Time
	// TrialEndsOn is the day the free trial ends; nil where there was none.
	TrialEndsOn *time.Time
	// CouponID is set while the subscription is made; the code and what it takes off are kept with it.
	CouponID    *uuid.UUID
	CouponCode  string
	DiscountBps int
	// DiscountMinor is an amount taken off, where the coupon is not a percentage.
	DiscountMinor int64
	// DiscountLeft is how many invoices it still takes something off; nil for every one.
	DiscountLeft *int
}

// InTrial reports whether a day falls within the free trial.
func (s Subscription) InTrial(today time.Time) bool {
	return s.TrialEndsOn != nil && s.TrialEndsOn.After(today)
}

// InvoiceStatus is where an invoice stands.
type InvoiceStatus string

const (
	Draft         InvoiceStatus = "draft"
	Pending       InvoiceStatus = "pending"
	PartiallyPaid InvoiceStatus = "partially_paid"
	Paid          InvoiceStatus = "paid"
	Refunded      InvoiceStatus = "refunded"
	Void          InvoiceStatus = "cancelled"
)

// StandingOf is an issued invoice's status, which follows from what was received and given back. A refund returns money
// and never makes a new amount owed.
func StandingOf(total, paid, refunded, credited int64) InvoiceStatus {
	switch {
	case paid+credited < total && paid+credited == 0:
		return Pending
	case paid+credited < total:
		// Giving back part of what is owed forgives none of the rest.
		return PartiallyPaid
	case paid > 0 && refunded == paid:
		return Refunded
	}
	// Settled: paid, or taken off by credit.
	return Paid
}

// Party is one side of an invoice.
type Party struct {
	Name    string `json:"name"`
	Contact string `json:"contact,omitempty"`
	Email   string `json:"email,omitempty"`
	Address string `json:"address,omitempty"`
	TaxID   string `json:"taxId,omitempty"`
	// Country and State place a party for tax: an ISO 3166 code and, in India, the GST code.
	Country string `json:"country,omitempty"`
	State   string `json:"state,omitempty"`
}

// Item is a line of an invoice.
type Item struct {
	Description string
	Quantity    int
	UnitMinor   int64
	AmountMinor int64
}

// Invoice asks a team for money.
type Invoice struct {
	ID uuid.UUID
	// Number is empty for a draft.
	Number         *string
	TeamID         uuid.UUID
	TeamName       string
	SubscriptionID *uuid.UUID
	PeriodStart    *time.Time
	PeriodEnd      *time.Time
	Status         InvoiceStatus
	Currency       string
	SubtotalMinor  int64
	// DiscountMinor is taken off the subtotal before tax; DiscountLabel says what for.
	DiscountMinor int64
	DiscountLabel string
	TaxLabel      string
	TaxRateBps    int
	TaxMinor      int64
	// TaxLines are the parts of the tax, where it has parts; PlaceOfSupply, TaxCode (an SAC) and TaxNote are what GST
	// has said on the document.
	TaxLines      []TaxLine
	PlaceOfSupply string
	TaxCode       string
	TaxNote       string
	TotalMinor    int64
	PaidMinor     int64
	RefundedMinor int64
	// CreditedMinor is what credit notes took off what is owed, and ConvertedMinor money paid that became credit.
	CreditedMinor  int64
	ConvertedMinor int64
	// PendingMinor is what payments not yet received would cover.
	PendingMinor int64
	IssuedAt     *time.Time
	DueOn        *time.Time
	BilledTo     Party
	BilledFrom   Party
	Notes        string
	CreatedAt    time.Time
}

// Outstanding is what is still owed.
func (i Invoice) Outstanding() int64 {
	if i.Status != Pending && i.Status != PartiallyPaid {
		return 0
	}
	return i.TotalMinor - i.PaidMinor - i.CreditedMinor
}

// Overdue reports whether it is owed and its day has passed.
func (i Invoice) Overdue(today time.Time) bool {
	return i.Outstanding() > 0 && i.DueOn != nil && i.DueOn.Before(today)
}

// PaymentKind tells money received from money given back.
type PaymentKind string

const (
	Received PaymentKind = "payment"
	Returned PaymentKind = "refund"
)

// PaymentStatus is where a record of money stands.
type PaymentStatus string

const (
	PaymentPending   PaymentStatus = "pending" // promised, not yet received
	PaymentPaid      PaymentStatus = "paid"
	PaymentFailed    PaymentStatus = "failed"
	PaymentRefunded  PaymentStatus = "refunded" // all of it given back
	PaymentCancelled PaymentStatus = "cancelled"
)

// Payment is a record of money received against an invoice, or given back.
type Payment struct {
	ID               uuid.UUID
	InvoiceID        uuid.UUID
	InvoiceNumber    string
	TeamID           uuid.UUID
	TeamName         string
	Kind             PaymentKind
	RefundsPaymentID *uuid.UUID
	Provider         string
	Status           PaymentStatus
	AmountMinor      int64
	Currency         string
	Reference        string
	PaidOn           time.Time
	// Notes and CancelReason are the administrators' own; teams are not shown them.
	Notes          string
	CancelReason   string
	RecordedBy     string
	IdempotencyKey uuid.UUID
	// RefundedMinor is how much of a payment has been given back.
	RefundedMinor int64
	CreatedAt     time.Time
}

// Team is what billing needs to know of a team.
type Team struct {
	ID                    uuid.UUID
	Name                  string
	OwnerName, OwnerEmail string
	Deleted, Archived     bool
}

// Repository stores billing records.
type Repository interface {
	Setting(ctx context.Context, key string, into any) error
	SetSetting(ctx context.Context, key string, value any, by uuid.UUID) error

	// InsertPlan returns ErrCodeTaken.
	InsertPlan(context.Context, Plan) error
	UpdatePlan(context.Context, Plan) error
	Plan(context.Context, uuid.UUID) (Plan, error)
	Plans(context.Context) ([]Plan, error)

	// LockTeam holds a team's billing until the transaction ends; ErrNotFound if there never was such a team.
	LockTeam(context.Context, uuid.UUID) (Team, error)
	InsertSubscription(ctx context.Context, subscription Subscription, by *uuid.UUID) error
	Subscription(context.Context, uuid.UUID) (Subscription, error)
	// RunningSubscription returns ErrNotFound if the team has none.
	RunningSubscription(ctx context.Context, teamID uuid.UUID) (Subscription, error)
	CancelSubscription(context.Context, uuid.UUID) (bool, error)
	SetPeriod(ctx context.Context, id uuid.UUID, start time.Time, end *time.Time) error
	DueSubscriptions(ctx context.Context, today time.Time, limit int) ([]Due, error)
	// HadTrial reports whether the team has had a free trial.
	HadTrial(ctx context.Context, teamID uuid.UUID) (bool, error)
	SetDiscountLeft(ctx context.Context, subscriptionID uuid.UUID, left int) error
	TrialsEnding(ctx context.Context, today, until time.Time, limit int) ([]Due, error)
	// MarkTrialTold reports whether nobody had been told yet.
	MarkTrialTold(context.Context, uuid.UUID) (bool, error)

	Coupons(context.Context) ([]Coupon, error)
	// Coupon and LockCoupon return ErrNotFound; InsertCoupon returns ErrCodeTaken.
	Coupon(context.Context, uuid.UUID) (Coupon, error)
	LockCoupon(ctx context.Context, code string) (Coupon, error)
	InsertCoupon(context.Context, Coupon) error
	UpdateCoupon(ctx context.Context, id uuid.UUID, description string, maxUses *int, validUntil *time.Time, active bool) error
	Subscriptions(context.Context, ListQuery) ([]SubscriptionRow, int, error)
	Customers(context.Context, ListQuery) ([]Customer, int, error)

	NextInvoiceNumber(ctx context.Context, year int) (int, error)
	// InsertDraft stores a draft and its lines; ErrPeriodBilled if the subscription's period has an invoice.
	InsertDraft(ctx context.Context, invoice Invoice, items []Item, by *uuid.UUID) error
	UpdateDraft(ctx context.Context, invoice Invoice, items []Item) error
	Issue(ctx context.Context, invoice Invoice) error
	CancelInvoice(context.Context, uuid.UUID) error
	// LockInvoice holds an invoice until the transaction ends.
	LockInvoice(context.Context, uuid.UUID) (Invoice, error)
	// SetInvoiceMoney keeps what an invoice has received, given back, had credited and had turned into credit, and its
	// standing.
	SetInvoiceMoney(context.Context, Invoice) error

	// Method and MethodBy return ErrNotFound.
	Method(context.Context, uuid.UUID) (Method, error)
	Methods(ctx context.Context, teamID uuid.UUID) ([]Method, error)
	InsertMethod(context.Context, Method) error
	SaveMethod(context.Context, Method) error
	MethodBy(ctx context.Context, provider, linkID, cardID string) (uuid.UUID, error)
	DueMethods(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	WithdrawCharges(ctx context.Context, teamID uuid.UUID) error

	// Requests is how many a team's keys have made in a month. AddRequest counts one more, unless there are as many as
	// most already, and says whether it did.
	Requests(ctx context.Context, teamID uuid.UUID, month time.Time) (int64, error)
	AddRequest(ctx context.Context, teamID uuid.UUID, month time.Time, most *int) (bool, error)

	// Details returns ErrNotFound for a team that has not said.
	Details(ctx context.Context, teamID uuid.UUID) (Details, error)
	SaveDetails(ctx context.Context, teamID uuid.UUID, details Details, by uuid.UUID) error

	// PeriodInvoice and CreditNote return ErrNotFound.
	PeriodInvoice(ctx context.Context, subscriptionID uuid.UUID, start time.Time) (uuid.UUID, error)
	AwaitedRefunds(ctx context.Context, invoiceID uuid.UUID) (int64, error)
	NotedAgainst(ctx context.Context, invoiceID uuid.UUID) (int64, error)
	NextCreditNoteNumber(ctx context.Context, year int) (int, error)
	InsertCreditNote(ctx context.Context, note CreditNote, by *uuid.UUID) error
	CreditNote(context.Context, uuid.UUID) (CreditNote, error)
	CreditNotes(ctx context.Context, invoiceID uuid.UUID) ([]CreditNote, error)
	NotesWithCredit(ctx context.Context, teamID uuid.UUID, currency string) ([]CreditNote, error)
	Credits(ctx context.Context, teamID uuid.UUID) ([]Credit, error)
	InsertApplication(context.Context, Application) error
	Applications(ctx context.Context, invoiceID uuid.UUID) ([]Application, error)
	// ReleaseCredit gives back the credit brought to an invoice.
	ReleaseCredit(ctx context.Context, invoiceID uuid.UUID) error
	Invoice(context.Context, uuid.UUID) (Invoice, error)
	Items(context.Context, uuid.UUID) ([]Item, error)
	Invoices(context.Context, ListQuery) ([]Invoice, int, error)
	OverdueUntold(ctx context.Context, today time.Time, limit int) ([]Due, error)
	// MarkOverdueTold reports whether nobody had been told yet.
	MarkOverdueTold(context.Context, uuid.UUID) (bool, error)

	PendingAmount(ctx context.Context, invoiceID uuid.UUID) (int64, error)
	RefundedOf(ctx context.Context, paymentID uuid.UUID) (int64, error)
	// HasRefunds reports whether any refund of the payment stands.
	HasRefunds(ctx context.Context, paymentID uuid.UUID) (bool, error)
	// InsertPayment returns ErrKeyUsed. Nobody recorded what a provider told of.
	InsertPayment(ctx context.Context, payment Payment, by *uuid.UUID, providerData []byte) error
	// ReservedRefunds is what of a payment has been given back or is on its way.
	ReservedRefunds(ctx context.Context, paymentID uuid.UUID) (int64, error)
	// SetPaymentCheck says when a refund is to be asked about again, never if next is nil, and names it as the provider
	// does if reference is not empty.
	SetPaymentCheck(ctx context.Context, id uuid.UUID, next *time.Time, reference string) error
	DueRefunds(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	// ProviderRecord returns the record of money received, or given back, by the provider's name for it, or ErrNotFound.
	ProviderRecord(ctx context.Context, provider, reference string, kind PaymentKind) (Payment, error)

	// InsertCheckout returns ErrCheckoutOpen if the invoice has one waiting.
	InsertCheckout(context.Context, Checkout) error
	// Checkout, LockCheckout, OpenCheckout, CheckoutByLink and CheckoutByMoney return ErrNotFound.
	Checkout(context.Context, uuid.UUID) (Checkout, error)
	LockCheckout(context.Context, uuid.UUID) (Checkout, error)
	OpenCheckout(ctx context.Context, invoiceID uuid.UUID) (Checkout, error)
	CheckoutByLink(ctx context.Context, provider, linkID string) (Checkout, error)
	CheckoutByMoney(ctx context.Context, provider, paymentID string) (Checkout, error)
	SaveCheckout(context.Context, Checkout) error
	DueCheckouts(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	// Unpayable lists open pages asking for more than their invoice can now take.
	Unpayable(ctx context.Context, limit int) ([]uuid.UUID, error)
	Unapplied(context.Context) ([]Unapplied, error)
	// Payment and PaymentByKey return ErrNotFound.
	Payment(context.Context, uuid.UUID) (Payment, error)
	PaymentByKey(context.Context, uuid.UUID) (Payment, error)
	SetPaymentStatus(ctx context.Context, id uuid.UUID, status PaymentStatus, reason string) error
	Payments(context.Context, ListQuery) ([]Payment, int, error)

	// Balances sums, for each currency, what one team or all of them owe and have paid.
	Balances(ctx context.Context, teamID *uuid.UUID, today, since time.Time) ([]Balance, error)
}

// ErrPeriodBilled means the subscription's period has an invoice already.
var ErrPeriodBilled = errors.New("this period has an invoice")

// Due names something the billing run has to look at.
type Due struct{ ID, TeamID uuid.UUID }

// ListQuery says which records, and in what order.
type ListQuery struct {
	// TeamID, if set, keeps to one team's. InvoiceID, in payments, to one invoice's, and PaymentID to one record.
	TeamID    *uuid.UUID
	InvoiceID *uuid.UUID
	PaymentID *uuid.UUID
	// IssuedOnly leaves out drafts and what was cancelled before it was issued: what a team may see.
	IssuedOnly    bool
	Status, Kind  string
	Search        string
	Today         time.Time
	Sort          string
	Descending    bool
	Limit, Offset int
}

// SubscriptionRow is a subscription in a list.
type SubscriptionRow struct {
	Subscription
	TeamName string
}

// Customer is a team as billing's administrators choose one.
type Customer struct {
	ID        uuid.UUID
	Name      string
	OwnerName string
	// PlanName and SubscriptionID are empty for a team without a running subscription.
	PlanName       string
	SubscriptionID *uuid.UUID
}

// Balance is the money of one currency.
type Balance struct {
	Currency string
	// Outstanding is owed, Overdue of it past its day; Received is what came in, less what went back, since a day.
	OutstandingMinor, OverdueMinor, ReceivedMinor int64
}

// Notices tells people things.
type Notices interface {
	Notify(context.Context, notifications.Notice) error
}

// Readers says who in a team may see its invoices, and so is told about them.
type Readers interface {
	TeamHolders(ctx context.Context, teamID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error)
}

// Workspace names the installation, for invoices that name no seller.
type Workspace interface {
	WorkspaceName(context.Context) (string, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Options are everything the Service is made of.
type Options struct {
	TX         database.Transactor
	Repository Repository
	Notices    Notices
	Readers    Readers
	Workspace  Workspace
	Auditor    Auditor
	// Features says whether billing is switched on; without it, it is.
	Features Features
	// Providers take money that is recorded by hand. The first is used where none is named.
	Providers []Provider
	// Gateway takes money online; nil if none is set up. With it come Payers, who names whoever pays, and AppOrigin,
	// where a payer is sent back to.
	Gateway gateway.Gateway
	// Autopay says teams may save a card to be charged, where the Gateway can: the account has to allow it.
	Autopay bool
	// Counts says how much a team has of what a plan can limit.
	Counts    Counts
	Payers    Payers
	AppOrigin string
	Logger    *slog.Logger
	// Now is the clock; time.Now if nil.
	Now func() time.Time
}

// Features says whether a feature is switched on.
type Features interface {
	Enabled(ctx context.Context, key string) (bool, error)
}

// Service holds the rules for billing.
type Service struct{ o Options }

// NewService returns a Service. With no providers given, cash is taken.
func NewService(o Options) *Service {
	if len(o.Providers) == 0 {
		o.Providers = []Provider{Cash{}}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{o: o}
}

// Silently returns the same service telling nobody, for sample or imported data.
func (s *Service) Silently() *Service {
	o := s.o
	o.Notices = silence{}
	return &Service{o: o}
}

type silence struct{}

func (silence) Notify(context.Context, notifications.Notice) error { return nil }

// today is the day billing counts from, the same everywhere: UTC.
func (s *Service) today() time.Time {
	y, m, d := s.o.Now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today is the day billing counts from.
func (s *Service) Today() time.Time { return s.today() }

func actor(ctx context.Context) (uuid.UUID, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return uuid.Nil, httpx.Unauthorized()
	}
	return who.UserID, nil
}

// actorIfAny is the person acting, or nil for the billing run.
func actorIfAny(ctx context.Context) *uuid.UUID {
	if who, ok := principal.From(ctx); ok {
		return &who.UserID
	}
	return nil
}

func missing(err error) error {
	if errors.Is(err, ErrNotFound) {
		return httpx.NotFound()
	}
	return err
}

func (s *Service) record(ctx context.Context, action, targetType string, target, teamID uuid.UUID, metadata map[string]any) error {
	entry := audit.Entry{Category: Category, Action: action, TargetType: targetType, TargetID: &target, Metadata: metadata}
	if teamID != uuid.Nil {
		entry.TeamID = &teamID
	}
	return s.o.Auditor.Record(ctx, entry)
}

// tell gives news to everyone in the team who may see its invoices.
func (s *Service) tell(ctx context.Context, team Team, event notifications.Event, path string, data map[string]string) error {
	readers, err := s.o.Readers.TeamHolders(ctx, team.ID, ReadInvoices)
	if err != nil {
		return err
	}
	for _, userID := range readers {
		each := map[string]string{"Team": team.Name}
		for k, v := range data {
			each[k] = v
		}
		if err := s.o.Notices.Notify(ctx, notifications.Notice{
			Event: event, UserID: userID, TeamID: &team.ID, Path: path, Data: each,
		}); err != nil {
			return err
		}
	}
	return nil
}

func invoicePath(i Invoice) string {
	return "/teams/" + i.TeamID.String() + "/billing/invoices/" + i.ID.String()
}

func billingPath(teamID uuid.UUID) string { return "/teams/" + teamID.String() + "/billing" }

// day writes a date in English, as an invoice's lines keep it.
func day(t time.Time) string { return t.Format("2 January 2006") }

// trimmed returns text without surrounding space and says whether it is within most characters.
func trimmed(text string, most int) (string, bool) {
	text = strings.TrimSpace(text)
	return text, len([]rune(text)) <= most
}

func oneOf[T ~string](value T, allowed ...T) bool { return slices.Contains(allowed, value) }
