package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
	"starterkit/internal/platform/database"
)

// Repository stores billing records in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// absent turns "no row" into billing.ErrNotFound.
func absent(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return billing.ErrNotFound
	}
	return err
}

// Setting implements billing.Repository.
func (r *Repository) Setting(ctx context.Context, key string, into any) error {
	raw, err := r.queries(ctx).GetSetting(ctx, key)
	if err != nil {
		return fmt.Errorf("setting %s: %w", key, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("setting %s: %w", key, err)
	}
	return nil
}

// SetSetting implements billing.Repository.
func (r *Repository) SetSetting(ctx context.Context, key string, value any, by uuid.UUID) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return r.queries(ctx).SetSetting(ctx, SetSettingParams{Key: key, Value: raw, UpdatedBy: &by})
}

// InsertPlan implements billing.Repository.
func (r *Repository) InsertPlan(ctx context.Context, p billing.Plan) error {
	features, err := json.Marshal(p.Features)
	if err != nil {
		return err
	}
	limits, err := json.Marshal(p.Limits)
	if err != nil {
		return err
	}
	err = r.queries(ctx).InsertPlan(ctx, InsertPlanParams{
		Limits: limits, ID: p.ID, Code: p.Code, Name: p.Name, Description: p.Description, PriceMinor: p.PriceMinor, Currency: p.Currency,
		Interval: string(p.Interval), Features: features, IsActive: p.Active, TrialDays: int32(p.TrialDays),
	})
	if database.IsUniqueViolation(err, "plans_code_key") {
		return billing.ErrCodeTaken
	}
	return err
}

// UpdatePlan implements billing.Repository.
func (r *Repository) UpdatePlan(ctx context.Context, p billing.Plan) error {
	features, err := json.Marshal(p.Features)
	if err != nil {
		return err
	}
	limits, err := json.Marshal(p.Limits)
	if err != nil {
		return err
	}
	return r.queries(ctx).UpdatePlan(ctx, UpdatePlanParams{
		Limits: limits, ID: p.ID, Name: p.Name, Description: p.Description, PriceMinor: p.PriceMinor, Currency: p.Currency,
		Interval: string(p.Interval), Features: features, IsActive: p.Active, TrialDays: int32(p.TrialDays),
	})
}

func plan(row ListPlansRow) (billing.Plan, error) {
	p := billing.Plan{
		ID: row.ID, Code: row.Code, Name: row.Name, Description: row.Description, PriceMinor: row.PriceMinor,
		Currency: row.Currency, Interval: billing.Interval(row.Interval), Active: row.IsActive, Subscribers: int(row.Subscribers),
		TrialDays: int(row.TrialDays),
	}
	if err := json.Unmarshal(row.Features, &p.Features); err != nil {
		return billing.Plan{}, fmt.Errorf("features of plan %s: %w", row.ID, err)
	}
	if err := json.Unmarshal(row.Limits, &p.Limits); err != nil {
		return billing.Plan{}, fmt.Errorf("limits of plan %s: %w", row.ID, err)
	}
	return p, nil
}

// Plan implements billing.Repository.
func (r *Repository) Plan(ctx context.Context, id uuid.UUID) (billing.Plan, error) {
	row, err := r.queries(ctx).GetPlan(ctx, id)
	if err != nil {
		return billing.Plan{}, absent(err)
	}
	return plan(ListPlansRow{
		ID: row.ID, Code: row.Code, Name: row.Name, Description: row.Description, PriceMinor: row.PriceMinor,
		Currency: row.Currency, Interval: row.Interval, Features: row.Features, IsActive: row.IsActive, Limits: row.Limits,
		TrialDays: row.TrialDays,
	})
}

// Plans implements billing.Repository.
func (r *Repository) Plans(ctx context.Context) ([]billing.Plan, error) {
	rows, err := r.queries(ctx).ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]billing.Plan, len(rows))
	for i, row := range rows {
		if out[i], err = plan(row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LockTeam implements billing.Repository.
func (r *Repository) LockTeam(ctx context.Context, id uuid.UUID) (billing.Team, error) {
	row, err := r.queries(ctx).LockTeam(ctx, id)
	if err != nil {
		return billing.Team{}, absent(err)
	}
	return billing.Team{
		ID: row.ID, Name: row.Name, OwnerName: row.OwnerName, OwnerEmail: row.OwnerEmail, Deleted: row.Deleted, Archived: row.Archived,
	}, nil
}

// InsertSubscription implements billing.Repository.
func (r *Repository) InsertSubscription(ctx context.Context, s billing.Subscription, by *uuid.UUID) error {
	return r.queries(ctx).InsertSubscription(ctx, InsertSubscriptionParams{
		ID: s.ID, TeamID: s.TeamID, PlanID: s.PlanID, PriceMinor: s.PriceMinor, Currency: s.Currency, Interval: string(s.Interval),
		StartedOn: s.StartedOn, PeriodStart: s.PeriodStart, PeriodEnd: s.PeriodEnd, CreatedBy: by, TrialEndsOn: s.TrialEndsOn,
		CouponID: s.CouponID, CouponCode: s.CouponCode, DiscountBps: some32(s.DiscountBps), DiscountMinor: some(s.DiscountMinor),
		DiscountLeft: narrow(s.DiscountLeft),
	})
}

// some and some32 are nil for nothing; narrow and wide change the size of a number that may be absent.
func some(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func some32(v int) *int32 {
	if v == 0 {
		return nil
	}
	n := int32(v)
	return &n
}

func narrow(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}

func wide(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func value[T any](v *T) (zero T) {
	if v == nil {
		return zero
	}
	return *v
}

func subscription(row GetSubscriptionRow) billing.Subscription {
	return billing.Subscription{
		ID: row.ID, TeamID: row.TeamID, PlanID: row.PlanID, PlanName: row.PlanName, Status: billing.SubscriptionStatus(row.Status),
		PriceMinor: row.PriceMinor, Currency: row.Currency, Interval: billing.Interval(row.Interval), StartedOn: row.StartedOn,
		PeriodStart: row.PeriodStart, PeriodEnd: row.PeriodEnd, CancelledAt: row.CancelledAt, TrialEndsOn: row.TrialEndsOn,
		CouponCode: row.CouponCode, DiscountBps: int(value(row.DiscountBps)), DiscountMinor: value(row.DiscountMinor),
		DiscountLeft: wide(row.DiscountLeft),
	}
}

// Subscription implements billing.Repository.
func (r *Repository) Subscription(ctx context.Context, id uuid.UUID) (billing.Subscription, error) {
	row, err := r.queries(ctx).GetSubscription(ctx, id)
	if err != nil {
		return billing.Subscription{}, absent(err)
	}
	return subscription(row), nil
}

// RunningSubscription implements billing.Repository.
func (r *Repository) RunningSubscription(ctx context.Context, teamID uuid.UUID) (billing.Subscription, error) {
	row, err := r.queries(ctx).RunningSubscription(ctx, teamID)
	if err != nil {
		return billing.Subscription{}, absent(err)
	}
	return subscription(GetSubscriptionRow(row)), nil
}

// CancelSubscription implements billing.Repository.
func (r *Repository) CancelSubscription(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).CancelSubscription(ctx, id)
	return n == 1, err
}

// SetPeriod implements billing.Repository.
func (r *Repository) SetPeriod(ctx context.Context, id uuid.UUID, start time.Time, end *time.Time) error {
	return r.queries(ctx).SetPeriod(ctx, SetPeriodParams{ID: id, PeriodStart: start, PeriodEnd: end})
}

// DueSubscriptions implements billing.Repository.
func (r *Repository) DueSubscriptions(ctx context.Context, today time.Time, limit int) ([]billing.Due, error) {
	rows, err := r.queries(ctx).DueSubscriptions(ctx, DueSubscriptionsParams{Today: today, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]billing.Due, len(rows))
	for i, row := range rows {
		out[i] = billing.Due{ID: row.ID, TeamID: row.TeamID}
	}
	return out, nil
}

// NextInvoiceNumber implements billing.Repository.
func (r *Repository) NextInvoiceNumber(ctx context.Context, year int) (int, error) {
	n, err := r.queries(ctx).NextInvoiceNumber(ctx, int32(year))
	return int(n), err
}

// InsertDraft implements billing.Repository.
func (r *Repository) InsertDraft(ctx context.Context, i billing.Invoice, items []billing.Item, by *uuid.UUID) error {
	lines, err := taxLines(i.TaxLines)
	if err != nil {
		return err
	}
	n, err := r.queries(ctx).InsertInvoice(ctx, InsertInvoiceParams{
		ID: i.ID, TeamID: i.TeamID, SubscriptionID: i.SubscriptionID, PeriodStart: i.PeriodStart, PeriodEnd: i.PeriodEnd,
		Currency: i.Currency, SubtotalMinor: i.SubtotalMinor, TaxLabel: i.TaxLabel, TaxRateBps: int32(i.TaxRateBps),
		TaxMinor: i.TaxMinor, TotalMinor: i.TotalMinor, DueOn: i.DueOn, Notes: i.Notes, CreatedBy: by,
		DiscountMinor: i.DiscountMinor, DiscountLabel: i.DiscountLabel, TaxLines: lines, PlaceOfSupply: i.PlaceOfSupply,
		TaxCode: i.TaxCode, TaxNote: i.TaxNote,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return billing.ErrPeriodBilled
	}
	return r.insertItems(ctx, i.ID, items)
}

func (r *Repository) insertItems(ctx context.Context, invoiceID uuid.UUID, items []billing.Item) error {
	for position, item := range items {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := r.queries(ctx).InsertItem(ctx, InsertItemParams{
			ID: id, InvoiceID: invoiceID, Position: int32(position), Description: item.Description, Quantity: int32(item.Quantity),
			UnitAmountMinor: item.UnitMinor, AmountMinor: item.AmountMinor,
		}); err != nil {
			return err
		}
	}
	return nil
}

// UpdateDraft implements billing.Repository.
func (r *Repository) UpdateDraft(ctx context.Context, i billing.Invoice, items []billing.Item) error {
	lines, err := taxLines(i.TaxLines)
	if err != nil {
		return err
	}
	n, err := r.queries(ctx).UpdateDraft(ctx, UpdateDraftParams{
		ID: i.ID, Currency: i.Currency, SubtotalMinor: i.SubtotalMinor, TaxLabel: i.TaxLabel, TaxRateBps: int32(i.TaxRateBps),
		TaxMinor: i.TaxMinor, TotalMinor: i.TotalMinor, DueOn: i.DueOn, Notes: i.Notes, TaxLines: lines,
		PlaceOfSupply: i.PlaceOfSupply, TaxCode: i.TaxCode, TaxNote: i.TaxNote,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("invoice %s is not a draft", i.ID)
	}
	if err := r.queries(ctx).DeleteItems(ctx, i.ID); err != nil {
		return err
	}
	return r.insertItems(ctx, i.ID, items)
}

// Issue implements billing.Repository.
func (r *Repository) Issue(ctx context.Context, i billing.Invoice) error {
	to, err := json.Marshal(i.BilledTo)
	if err != nil {
		return err
	}
	from, err := json.Marshal(i.BilledFrom)
	if err != nil {
		return err
	}
	lines, err := taxLines(i.TaxLines)
	if err != nil {
		return err
	}
	n, err := r.queries(ctx).IssueInvoice(ctx, IssueInvoiceParams{
		ID: i.ID, Status: string(i.Status), Number: i.Number, IssuedAt: i.IssuedAt, DueOn: i.DueOn, BilledTo: to, BilledFrom: from,
		TaxLabel: i.TaxLabel, TaxRateBps: int32(i.TaxRateBps), TaxMinor: i.TaxMinor, TotalMinor: i.TotalMinor, TaxLines: lines,
		PlaceOfSupply: i.PlaceOfSupply, TaxCode: i.TaxCode, TaxNote: i.TaxNote,
	})
	if err == nil && n != 1 {
		err = fmt.Errorf("invoice %s is not a draft", i.ID)
	}
	return err
}

// CancelInvoice implements billing.Repository.
func (r *Repository) CancelInvoice(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).CancelInvoice(ctx, id)
}

// LockInvoice implements billing.Repository.
func (r *Repository) LockInvoice(ctx context.Context, id uuid.UUID) (billing.Invoice, error) {
	row, err := r.queries(ctx).LockInvoice(ctx, id)
	if err != nil {
		return billing.Invoice{}, absent(err)
	}
	return billing.Invoice{
		ID: row.ID, TeamID: row.TeamID, Number: row.Number, Status: billing.InvoiceStatus(row.Status), Currency: row.Currency,
		TotalMinor: row.TotalMinor, PaidMinor: row.PaidMinor, RefundedMinor: row.RefundedMinor, DueOn: row.DueOn,
		CreditedMinor: row.CreditedMinor, ConvertedMinor: row.ConvertedMinor,
	}, nil
}

// SetInvoiceMoney implements billing.Repository.
func (r *Repository) SetInvoiceMoney(ctx context.Context, i billing.Invoice) error {
	return r.queries(ctx).SetInvoiceMoney(ctx, SetInvoiceMoneyParams{
		ID: i.ID, PaidMinor: i.PaidMinor, RefundedMinor: i.RefundedMinor, Status: string(i.Status), CreditedMinor: i.CreditedMinor,
		ConvertedMinor: i.ConvertedMinor,
	})
}

// Items implements billing.Repository.
func (r *Repository) Items(ctx context.Context, invoiceID uuid.UUID) ([]billing.Item, error) {
	rows, err := r.queries(ctx).ListItems(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	out := make([]billing.Item, len(rows))
	for i, row := range rows {
		out[i] = billing.Item{Description: row.Description, Quantity: int(row.Quantity), UnitMinor: row.UnitAmountMinor, AmountMinor: row.AmountMinor}
	}
	return out, nil
}

// OverdueUntold implements billing.Repository.
func (r *Repository) OverdueUntold(ctx context.Context, today time.Time, limit int) ([]billing.Due, error) {
	rows, err := r.queries(ctx).OverdueUntold(ctx, OverdueUntoldParams{Today: today, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]billing.Due, len(rows))
	for i, row := range rows {
		out[i] = billing.Due{ID: row.ID, TeamID: row.TeamID}
	}
	return out, nil
}

// MarkOverdueTold implements billing.Repository.
func (r *Repository) MarkOverdueTold(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).MarkOverdueTold(ctx, id)
	return n == 1, err
}

// PendingAmount implements billing.Repository.
func (r *Repository) PendingAmount(ctx context.Context, invoiceID uuid.UUID) (int64, error) {
	return r.queries(ctx).PendingAmount(ctx, invoiceID)
}

// RefundedOf implements billing.Repository.
func (r *Repository) RefundedOf(ctx context.Context, paymentID uuid.UUID) (int64, error) {
	return r.queries(ctx).RefundedOfPayment(ctx, paymentID)
}

// HasRefunds implements billing.Repository.
func (r *Repository) HasRefunds(ctx context.Context, paymentID uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).CountRefunds(ctx, paymentID)
	return n > 0, err
}

// InsertPayment implements billing.Repository.
func (r *Repository) InsertPayment(ctx context.Context, p billing.Payment, by *uuid.UUID, data []byte) error {
	if len(data) == 0 {
		data = []byte("{}")
	}
	err := r.queries(ctx).InsertPayment(ctx, InsertPaymentParams{
		ID: p.ID, InvoiceID: p.InvoiceID, TeamID: p.TeamID, Kind: string(p.Kind), RefundsPaymentID: p.RefundsPaymentID,
		Provider: p.Provider, Status: string(p.Status), AmountMinor: p.AmountMinor, Currency: p.Currency, Reference: p.Reference,
		PaidOn: p.PaidOn, Notes: p.Notes, RecordedBy: by, IdempotencyKey: p.IdempotencyKey, ProviderData: data,
	})
	if database.IsUniqueViolation(err, "payments_idempotency_key") {
		return billing.ErrKeyUsed
	}
	return err
}

func payment(row GetPaymentRow) billing.Payment {
	return billing.Payment{
		ID: row.ID, InvoiceID: row.InvoiceID, TeamID: row.TeamID, Kind: billing.PaymentKind(row.Kind),
		RefundsPaymentID: row.RefundsPaymentID, Provider: row.Provider, Status: billing.PaymentStatus(row.Status),
		AmountMinor: row.AmountMinor, Currency: row.Currency, Reference: row.Reference, PaidOn: row.PaidOn, Notes: row.Notes,
		IdempotencyKey: row.IdempotencyKey,
	}
}

// Payment implements billing.Repository.
func (r *Repository) Payment(ctx context.Context, id uuid.UUID) (billing.Payment, error) {
	row, err := r.queries(ctx).GetPayment(ctx, id)
	if err != nil {
		return billing.Payment{}, absent(err)
	}
	return payment(row), nil
}

// PaymentByKey implements billing.Repository.
func (r *Repository) PaymentByKey(ctx context.Context, key uuid.UUID) (billing.Payment, error) {
	row, err := r.queries(ctx).FindPaymentByKey(ctx, key)
	if err != nil {
		return billing.Payment{}, absent(err)
	}
	return payment(GetPaymentRow(row)), nil
}

// SetPaymentStatus implements billing.Repository.
func (r *Repository) SetPaymentStatus(ctx context.Context, id uuid.UUID, status billing.PaymentStatus, reason string) error {
	return r.queries(ctx).SetPaymentStatus(ctx, SetPaymentStatusParams{ID: id, Status: string(status), CancelReason: reason})
}
