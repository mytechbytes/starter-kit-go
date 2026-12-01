package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/billing"
	"starterkit/internal/platform/database"
)

// ReservedRefunds implements billing.Repository.
func (r *Repository) ReservedRefunds(ctx context.Context, paymentID uuid.UUID) (int64, error) {
	return r.queries(ctx).ReservedRefundsOfPayment(ctx, paymentID)
}

// SetPaymentCheck implements billing.Repository.
func (r *Repository) SetPaymentCheck(ctx context.Context, id uuid.UUID, next *time.Time, reference string) error {
	return r.queries(ctx).SetPaymentCheck(ctx, SetPaymentCheckParams{ID: id, CheckAt: next, Reference: reference})
}

// DueRefunds implements billing.Repository.
func (r *Repository) DueRefunds(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return r.queries(ctx).DueRefunds(ctx, DueRefundsParams{Now: now, MaxRows: int32(limit)})
}

// ProviderRecord implements billing.Repository.
func (r *Repository) ProviderRecord(ctx context.Context, provider, reference string, kind billing.PaymentKind) (billing.Payment, error) {
	row, err := r.queries(ctx).FindProviderRecord(ctx, FindProviderRecordParams{Provider: provider, Reference: reference, Kind: string(kind)})
	if err != nil {
		return billing.Payment{}, absent(err)
	}
	return payment(GetPaymentRow(row)), nil
}

// InsertCheckout implements billing.Repository.
func (r *Repository) InsertCheckout(ctx context.Context, c billing.Checkout) error {
	if c.Kind == "" {
		c.Kind = billing.Linked
	}
	err := r.queries(ctx).InsertCheckout(ctx, InsertCheckoutParams{
		ID: c.ID, InvoiceID: c.InvoiceID, TeamID: c.TeamID, Provider: c.Provider, Status: string(c.Status),
		AmountMinor: c.AmountMinor, Currency: c.Currency, LinkID: c.LinkID, Url: c.URL, ExpiresAt: c.ExpiresAt,
		ProviderPaymentID: c.ProviderPaymentID, ReceivedMinor: c.ReceivedMinor, ReceivedCurrency: c.ReceivedCurrency,
		ReceivedAt: c.ReceivedAt, Note: c.Note, PaymentID: c.PaymentID, StartedBy: c.StartedBy, CheckAt: c.CheckAt, CreatedAt: c.CreatedAt,
		Kind: string(c.Kind), MethodID: c.MethodID, Attempt: int32(c.Attempt), AskedPaymentID: c.AskedPaymentID,
	})
	if database.IsUniqueViolation(err, "checkouts_one_open_key") {
		return billing.ErrCheckoutOpen
	}
	return err
}

func checkout(row Checkout, err error) (billing.Checkout, error) {
	if err != nil {
		return billing.Checkout{}, absent(err)
	}
	return billing.Checkout{
		ID: row.ID, InvoiceID: row.InvoiceID, TeamID: row.TeamID, Provider: row.Provider,
		Status: billing.CheckoutStatus(row.Status), AmountMinor: row.AmountMinor, Currency: row.Currency, LinkID: row.LinkID,
		URL: row.Url, ExpiresAt: row.ExpiresAt, ProviderPaymentID: row.ProviderPaymentID, ReceivedMinor: row.ReceivedMinor,
		ReceivedCurrency: row.ReceivedCurrency, ReceivedAt: row.ReceivedAt, Note: row.Note, PaymentID: row.PaymentID,
		StartedBy: row.StartedBy, CancelWanted: row.CancelWanted, CheckedAt: row.CheckedAt, CheckAt: row.CheckAt,
		CreatedAt: row.CreatedAt, Kind: billing.CheckoutKind(row.Kind), MethodID: row.MethodID, Attempt: int(row.Attempt),
		AskedPaymentID: row.AskedPaymentID,
	}, nil
}

// Checkout implements billing.Repository.
func (r *Repository) Checkout(ctx context.Context, id uuid.UUID) (billing.Checkout, error) {
	return checkout(r.queries(ctx).GetCheckout(ctx, id))
}

// LockCheckout implements billing.Repository.
func (r *Repository) LockCheckout(ctx context.Context, id uuid.UUID) (billing.Checkout, error) {
	return checkout(r.queries(ctx).LockCheckout(ctx, id))
}

// OpenCheckout implements billing.Repository.
func (r *Repository) OpenCheckout(ctx context.Context, invoiceID uuid.UUID) (billing.Checkout, error) {
	return checkout(r.queries(ctx).OpenCheckout(ctx, invoiceID))
}

// CheckoutByLink implements billing.Repository.
func (r *Repository) CheckoutByLink(ctx context.Context, provider, linkID string) (billing.Checkout, error) {
	return checkout(r.queries(ctx).CheckoutByLink(ctx, CheckoutByLinkParams{Provider: provider, LinkID: linkID}))
}

// CheckoutByMoney implements billing.Repository.
func (r *Repository) CheckoutByMoney(ctx context.Context, provider, paymentID string) (billing.Checkout, error) {
	return checkout(r.queries(ctx).CheckoutByMoney(ctx, CheckoutByMoneyParams{Provider: provider, ProviderPaymentID: paymentID}))
}

// SaveCheckout implements billing.Repository.
func (r *Repository) SaveCheckout(ctx context.Context, c billing.Checkout) error {
	return r.queries(ctx).SaveCheckout(ctx, SaveCheckoutParams{
		ID: c.ID, Status: string(c.Status), LinkID: c.LinkID, Url: c.URL, ProviderPaymentID: c.ProviderPaymentID,
		ReceivedMinor: c.ReceivedMinor, ReceivedCurrency: c.ReceivedCurrency, ReceivedAt: c.ReceivedAt, Note: c.Note,
		PaymentID: c.PaymentID, CancelWanted: c.CancelWanted, CheckedAt: c.CheckedAt, CheckAt: c.CheckAt,
		AskedPaymentID: c.AskedPaymentID,
	})
}

// DueCheckouts implements billing.Repository.
func (r *Repository) DueCheckouts(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return r.queries(ctx).DueCheckouts(ctx, DueCheckoutsParams{Now: now, MaxRows: int32(limit)})
}

// Unpayable implements billing.Repository.
func (r *Repository) Unpayable(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return r.queries(ctx).UnpayableCheckouts(ctx, int32(limit))
}

// Unapplied implements billing.Repository.
func (r *Repository) Unapplied(ctx context.Context) ([]billing.Unapplied, error) {
	rows, err := r.queries(ctx).UnappliedMoney(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]billing.Unapplied, len(rows))
	for i, row := range rows {
		found, _ := checkout(Checkout{
			ID: row.ID, InvoiceID: row.InvoiceID, TeamID: row.TeamID, Provider: row.Provider, Status: row.Status,
			AmountMinor: row.AmountMinor, Currency: row.Currency, LinkID: row.LinkID, Url: row.Url, ExpiresAt: row.ExpiresAt,
			ProviderPaymentID: row.ProviderPaymentID, ReceivedMinor: row.ReceivedMinor, ReceivedCurrency: row.ReceivedCurrency,
			ReceivedAt: row.ReceivedAt, Note: row.Note, PaymentID: row.PaymentID, StartedBy: row.StartedBy,
			CancelWanted: row.CancelWanted, CheckedAt: row.CheckedAt, CheckAt: row.CheckAt, CreatedAt: row.CreatedAt,
			Kind: row.Kind, MethodID: row.MethodID, Attempt: row.Attempt, AskedPaymentID: row.AskedPaymentID,
		}, nil)
		out[i] = billing.Unapplied{Checkout: found, TeamName: row.TeamName}
		if row.InvoiceNumber != nil {
			out[i].InvoiceNumber = *row.InvoiceNumber
		}
	}
	return out, nil
}
