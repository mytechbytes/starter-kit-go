package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// NewPayment is money someone records against an invoice.
type NewPayment struct {
	AmountMinor int64
	// Currency must be the invoice's: it is sent to catch the wrong one being assumed.
	Currency  string
	PaidOn    time.Time
	Reference string
	Notes     string
	// Awaited says the money is promised and not yet received.
	Awaited bool
	// Key is chosen by whoever sends the request: the same key records once.
	Key uuid.UUID
}

// check says what is wrong with an amount, day and words recorded.
func (s *Service) check(amount int64, paidOn time.Time, key uuid.UUID, reference, notes *string) map[string]string {
	problems := map[string]string{}
	if amount <= 0 || amount > MaxAmount {
		problems["amountMinor"] = "Enter an amount above zero."
	}
	// A day ahead is allowed: it is tomorrow already somewhere.
	if paidOn.After(s.today().AddDate(0, 0, 1)) || paidOn.Before(s.today().AddDate(-5, 0, 0)) {
		problems["paidOn"] = "Choose a day that has passed."
	}
	var ok bool
	if *reference, ok = trimmed(*reference, 100); !ok {
		problems["reference"] = "Use at most 100 characters."
	}
	if *notes, ok = trimmed(*notes, 1000); !ok {
		problems["notes"] = "Use at most 1,000 characters."
	}
	if key == uuid.Nil {
		problems["idempotencyKey"] = "Send a new key with each new payment."
	}
	return problems
}

// repeated returns the payment a key recorded, if it records the same thing; a conflict if it records something else.
func (s *Service) repeated(ctx context.Context, key, invoiceID uuid.UUID, kind PaymentKind, amount int64, refunds *uuid.UUID) (*Payment, error) {
	before, err := s.o.Repository.PaymentByKey(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	same := before.InvoiceID == invoiceID && before.Kind == kind && before.AmountMinor == amount &&
		(refunds == nil || (before.RefundsPaymentID != nil && *before.RefundsPaymentID == *refunds))
	if !same {
		return nil, httpx.Conflict("This request has recorded something else already. Reload the page and try again.")
	}
	return &before, nil
}

// Record enters a payment against an invoice, up to what is still to be paid. Sent again with the same key it answers
// with what it recorded the first time.
func (s *Service) Record(ctx context.Context, invoiceID uuid.UUID, in NewPayment) (uuid.UUID, error) {
	who, err := actor(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if problems := s.check(in.AmountMinor, in.PaidOn, in.Key, &in.Reference, &in.Notes); len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	var id uuid.UUID
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		// The invoice is held first: a second request with the key waits here, then finds what the first recorded.
		team, invoice, err := s.held(ctx, invoiceID)
		if err != nil {
			return err
		}
		if before, err := s.repeated(ctx, in.Key, invoiceID, Received, in.AmountMinor, nil); err != nil || before != nil {
			if before != nil {
				id = before.ID
			}
			return err
		}
		if invoice.Outstanding() == 0 {
			return httpx.Conflict("Nothing is owed on this invoice.")
		}
		if in.Currency != invoice.Currency {
			return httpx.InvalidField("currency", "This invoice is in "+invoice.Currency+".")
		}
		pending, err := s.o.Repository.PendingAmount(ctx, invoiceID)
		if err != nil {
			return err
		}
		if left := invoice.Outstanding() - pending; in.AmountMinor > left {
			message := "Only " + Format(left, invoice.Currency) + " is left to pay."
			if pending > 0 {
				message = "Only " + Format(left, invoice.Currency) + " is left to pay, counting payments still awaited."
			}
			return httpx.InvalidField("amountMinor", message)
		}
		provider := s.o.Providers[0]
		outcome, err := provider.Take(ctx, Charge{
			InvoiceNumber: *invoice.Number, AmountMinor: in.AmountMinor, Currency: invoice.Currency, Reference: in.Reference,
			Awaited: in.Awaited,
		})
		if err != nil {
			return err
		}
		if outcome.Reference != "" {
			in.Reference = outcome.Reference
		}
		if id, err = uuid.NewV7(); err != nil {
			return err
		}
		payment := Payment{
			ID: id, InvoiceID: invoiceID, TeamID: invoice.TeamID, Kind: Received, Provider: provider.Name(),
			Status: outcome.Status, AmountMinor: in.AmountMinor, Currency: invoice.Currency, Reference: in.Reference,
			PaidOn: in.PaidOn, Notes: in.Notes, IdempotencyKey: in.Key,
		}
		if err := s.insert(ctx, payment, who, outcome.Data); err != nil {
			return err
		}
		if err := s.record(ctx, "billing.payment_recorded", "payment", id, invoice.TeamID, map[string]any{
			"invoice": *invoice.Number, "amountMinor": in.AmountMinor, "currency": invoice.Currency, "status": outcome.Status,
		}); err != nil {
			return err
		}
		if outcome.Status != PaymentPaid {
			return nil
		}
		return s.receive(ctx, team, invoice, in.AmountMinor)
	})
	return id, err
}

func (s *Service) insert(ctx context.Context, payment Payment, by uuid.UUID, data []byte) error {
	err := s.o.Repository.InsertPayment(ctx, payment, &by, data)
	if errors.Is(err, ErrKeyUsed) {
		// Used a moment ago against another invoice.
		return httpx.Conflict("This request has recorded something else already. Reload the page and try again.")
	}
	return err
}

// move changes what a held invoice has received and given back, and so its standing.
func (s *Service) move(ctx context.Context, invoice Invoice, paid, refunded int64) error {
	invoice.PaidMinor, invoice.RefundedMinor = paid, refunded
	return s.settle(ctx, invoice)
}

// settle keeps the money of a held invoice, with the standing that follows from it.
func (s *Service) settle(ctx context.Context, invoice Invoice) error {
	invoice.Status = StandingOf(invoice.TotalMinor, invoice.PaidMinor, invoice.RefundedMinor, invoice.CreditedMinor)
	return s.o.Repository.SetInvoiceMoney(ctx, invoice)
}

// refundable is how much of an invoice's money can still be given back: what became credit has been given in another
// way.
func (s *Service) refundable(ctx context.Context, invoice Invoice) (int64, error) {
	returning, err := s.o.Repository.AwaitedRefunds(ctx, invoice.ID)
	return invoice.PaidMinor - invoice.RefundedMinor - invoice.ConvertedMinor - returning, err
}

// receive counts money received and says so.
func (s *Service) receive(ctx context.Context, team Team, invoice Invoice, amount int64) error {
	if err := s.move(ctx, invoice, invoice.PaidMinor+amount, invoice.RefundedMinor); err != nil {
		return err
	}
	return s.tell(ctx, team, NewsPaymentReceived, invoicePath(invoice), map[string]string{
		"Number": *invoice.Number, "Amount": Format(amount, invoice.Currency),
		"Outstanding": Format(max(invoice.TotalMinor-invoice.PaidMinor-invoice.CreditedMinor-amount, 0), invoice.Currency),
	})
}

// heldPayment locks the invoice of a payment, then reads the payment as it stands.
func (s *Service) heldPayment(ctx context.Context, paymentID uuid.UUID) (Team, Invoice, Payment, error) {
	found, err := s.o.Repository.Payment(ctx, paymentID)
	if err != nil {
		return Team{}, Invoice{}, Payment{}, missing(err)
	}
	team, invoice, err := s.held(ctx, found.InvoiceID)
	if err != nil {
		return Team{}, Invoice{}, Payment{}, err
	}
	payment, err := s.o.Repository.Payment(ctx, paymentID)
	return team, invoice, payment, missing(err)
}

// Settle says what became of a payment that was awaited: received, or failed. A gateway's callback ends here too.
func (s *Service) Settle(ctx context.Context, paymentID uuid.UUID, received bool) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, payment, err := s.heldPayment(ctx, paymentID)
		if err != nil {
			return err
		}
		if payment.Provider != CashProvider {
			return httpx.Conflict("The payment provider says what becomes of this.")
		}
		if payment.Kind != Received || payment.Status != PaymentPending {
			return httpx.Conflict("This payment is not awaited.")
		}
		status, action := PaymentFailed, "billing.payment_failed"
		if received {
			status, action = PaymentPaid, "billing.payment_received"
			if payment.AmountMinor > invoice.Outstanding() {
				return httpx.Conflict("Less than this is owed on the invoice now. Cancel the payment and record what was received.")
			}
		}
		if err := s.o.Repository.SetPaymentStatus(ctx, paymentID, status, ""); err != nil {
			return err
		}
		if err := s.record(ctx, action, "payment", paymentID, invoice.TeamID,
			map[string]any{"invoice": *invoice.Number, "amountMinor": payment.AmountMinor, "currency": payment.Currency}); err != nil {
			return err
		}
		if received {
			return s.receive(ctx, team, invoice, payment.AmountMinor)
		}
		return s.tell(ctx, team, NewsPaymentFailed, invoicePath(invoice),
			map[string]string{"Number": *invoice.Number, "Amount": Format(payment.AmountMinor, payment.Currency)})
	})
}

// CancelPayment withdraws a record made in error, saying why. The record stays, no longer counted.
func (s *Service) CancelPayment(ctx context.Context, paymentID uuid.UUID, reason string) error {
	reason, ok := trimmed(reason, 300)
	if !ok || reason == "" {
		return httpx.InvalidField("reason", "Say why, in at most 300 characters.")
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, payment, err := s.heldPayment(ctx, paymentID)
		if err != nil {
			return err
		}
		if payment.Status == PaymentCancelled || payment.Status == PaymentFailed {
			return httpx.Conflict("This record is not counted already.")
		}
		// Cancelling corrects the books; money that moved through a provider moved.
		if payment.Provider != CashProvider {
			return httpx.Conflict("This money moved online, so its record stays. Refund it instead.")
		}
		// Withdrawing a refund would leave money held against an invoice that asks for none.
		if invoice.Status == Void {
			return httpx.Conflict("This invoice is cancelled: its records are closed.")
		}
		counted := payment.Status != PaymentPending
		paid, refunded := invoice.PaidMinor, invoice.RefundedMinor
		if payment.Kind == Received {
			has, err := s.o.Repository.HasRefunds(ctx, paymentID)
			if err != nil {
				return err
			}
			if has {
				return httpx.Conflict("Money was refunded from this payment. Cancel those refunds first.")
			}
			if counted {
				paid -= payment.AmountMinor
				returning, err := s.o.Repository.AwaitedRefunds(ctx, invoice.ID)
				if err != nil {
					return err
				}
				if paid < refunded+invoice.ConvertedMinor+returning {
					return httpx.Conflict("Some of this money has become the team's credit, so its record stays.")
				}
			}
		} else {
			refunded -= payment.AmountMinor
		}
		if err := s.o.Repository.SetPaymentStatus(ctx, paymentID, PaymentCancelled, reason); err != nil {
			return err
		}
		if payment.Kind == Returned {
			// What it refunded is no longer all returned.
			if err := s.o.Repository.SetPaymentStatus(ctx, *payment.RefundsPaymentID, PaymentPaid, ""); err != nil {
				return err
			}
		}
		if counted {
			if err := s.move(ctx, invoice, paid, refunded); err != nil {
				return err
			}
		}
		if err := s.record(ctx, "billing.payment_cancelled", "payment", paymentID, invoice.TeamID,
			map[string]any{"invoice": *invoice.Number, "kind": payment.Kind, "amountMinor": payment.AmountMinor, "reason": reason}); err != nil {
			return err
		}
		return s.tell(ctx, team, NewsPaymentCancelled, invoicePath(invoice),
			map[string]string{"Number": *invoice.Number, "Amount": Format(payment.AmountMinor, payment.Currency)})
	})
}

// NewRefund is money given back from a payment.
type NewRefund struct {
	AmountMinor int64
	PaidOn      time.Time
	Reference   string
	Notes       string
	Key         uuid.UUID
}

// Refund records money given back from a payment received, up to what has not been given back already.
func (s *Service) Refund(ctx context.Context, paymentID uuid.UUID, in NewRefund) (uuid.UUID, error) {
	who, err := actor(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if problems := s.check(in.AmountMinor, in.PaidOn, in.Key, &in.Reference, &in.Notes); len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	var id uuid.UUID
	online := false
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, payment, err := s.heldPayment(ctx, paymentID)
		if err != nil {
			return err
		}
		if before, err := s.repeated(ctx, in.Key, invoice.ID, Returned, in.AmountMinor, &paymentID); err != nil || before != nil {
			if before != nil {
				id = before.ID
			}
			return err
		}
		if payment.Kind != Received || payment.Status != PaymentPaid {
			return httpx.Conflict("Only a payment that was received can be refunded.")
		}
		// What is on its way back counts as given back already.
		already, err := s.o.Repository.ReservedRefunds(ctx, paymentID)
		if err != nil {
			return err
		}
		ofInvoice, err := s.refundable(ctx, invoice)
		if err != nil {
			return err
		}
		left := payment.AmountMinor - already
		if in.AmountMinor > left {
			return httpx.InvalidField("amountMinor", "Only "+Format(left, payment.Currency)+" of this payment can be refunded.")
		}
		if in.AmountMinor > ofInvoice {
			return httpx.InvalidField("amountMinor", "Only "+Format(max(ofInvoice, 0), payment.Currency)+
				" can be refunded: the rest of the money has become the team's credit.")
		}
		if payment.Provider != CashProvider && payment.Provider == s.ProviderName() {
			// Recorded as awaited here, and asked of the provider once this is saved.
			online = true
			if id, err = uuid.NewV7(); err != nil {
				return err
			}
			next := s.now().Add(retrySoon)
			refund := Payment{
				ID: id, InvoiceID: invoice.ID, TeamID: invoice.TeamID, Kind: Returned, RefundsPaymentID: &paymentID,
				Provider: payment.Provider, Status: PaymentPending, AmountMinor: in.AmountMinor, Currency: payment.Currency,
				Reference: in.Reference, PaidOn: s.today(), Notes: in.Notes, IdempotencyKey: in.Key,
			}
			if err := s.insert(ctx, refund, who, nil); err != nil {
				return err
			}
			if err := s.o.Repository.SetPaymentCheck(ctx, id, &next, ""); err != nil {
				return err
			}
			return s.record(ctx, "billing.refund_requested", "payment", id, invoice.TeamID, map[string]any{
				"invoice": *invoice.Number, "refunds": paymentID, "amountMinor": in.AmountMinor, "currency": payment.Currency,
			})
		}
		provider, err := s.provider(payment.Provider)
		if err != nil {
			return err
		}
		outcome, err := provider.Return(ctx, Charge{
			InvoiceNumber: *invoice.Number, AmountMinor: in.AmountMinor, Currency: payment.Currency, Reference: in.Reference,
		}, payment)
		if err != nil {
			return err
		}
		// A provider that only starts a refund would need it settled, which nothing does yet.
		if outcome.Status != PaymentPaid {
			return errors.New("the payment provider did not return the money at once")
		}
		if outcome.Reference != "" {
			in.Reference = outcome.Reference
		}
		if id, err = uuid.NewV7(); err != nil {
			return err
		}
		refund := Payment{
			ID: id, InvoiceID: invoice.ID, TeamID: invoice.TeamID, Kind: Returned, RefundsPaymentID: &paymentID,
			Provider: payment.Provider, Status: PaymentPaid, AmountMinor: in.AmountMinor, Currency: payment.Currency,
			Reference: in.Reference, PaidOn: in.PaidOn, Notes: in.Notes, IdempotencyKey: in.Key,
		}
		if err := s.insert(ctx, refund, who, outcome.Data); err != nil {
			return err
		}
		if in.AmountMinor == left {
			if err := s.o.Repository.SetPaymentStatus(ctx, paymentID, PaymentRefunded, ""); err != nil {
				return err
			}
		}
		if err := s.move(ctx, invoice, invoice.PaidMinor, invoice.RefundedMinor+in.AmountMinor); err != nil {
			return err
		}
		if err := s.record(ctx, "billing.payment_refunded", "payment", id, invoice.TeamID, map[string]any{
			"invoice": *invoice.Number, "refunds": paymentID, "amountMinor": in.AmountMinor, "currency": payment.Currency,
		}); err != nil {
			return err
		}
		return s.tell(ctx, team, NewsPaymentRefunded, invoicePath(invoice),
			map[string]string{"Number": *invoice.Number, "Amount": Format(in.AmountMinor, payment.Currency)})
	})
	if err == nil && online {
		if failed := s.sendRefund(ctx, id); failed != nil {
			// It stays awaited, and the worker asks again.
			s.o.Logger.WarnContext(ctx, "could not ask for a refund yet", "payment_id", id, "error", failed)
		}
	}
	return id, err
}

func (s *Service) provider(name string) (Provider, error) {
	for _, p := range s.o.Providers {
		if p.Name() == name {
			return p, nil
		}
	}
	return nil, httpx.Conflict("The provider this payment was made through is not set up.")
}

// Payment returns one record.
func (s *Service) Payment(ctx context.Context, id uuid.UUID) (Payment, error) {
	list, _, err := s.o.Repository.Payments(ctx, ListQuery{Limit: 1, PaymentID: &id})
	if err != nil {
		return Payment{}, err
	}
	if len(list) == 0 {
		return Payment{}, httpx.NotFound()
	}
	return list[0], nil
}

// Payments lists records of money.
func (s *Service) Payments(ctx context.Context, query ListQuery) ([]Payment, int, error) {
	return s.o.Repository.Payments(ctx, query)
}
