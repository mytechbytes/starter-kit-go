// Money taken online, through a payment provider's own pages. The application asks the provider for a page on which one
// invoice can be paid, and believes only what the provider itself says of it: its signed callbacks, and its answers when
// asked. Money received is put on the books once, however often or late the news of it arrives; money an invoice cannot
// take is set aside for an administrator to give back.
//
// A call to the provider is never made while a transaction holds an invoice: what is wanted is written first, the call
// made, and its answer written after. Whatever is cut off in between is taken up by Reconcile.

package billing

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/billing/gateway"
	"starterkit/internal/platform/httpx"
)

// CashProvider names records an administrator makes. Every other provider's money moves online.
const CashProvider = "cash"

const (
	// checkoutLife is how long a page can be paid; one with less than reuseMargin left is replaced.
	checkoutLife = 24 * time.Hour
	reuseMargin  = time.Hour
	// creatingLimit is how long the provider has to make a page before the attempt is written off.
	creatingLimit = 2 * time.Minute
	// An open page is asked about after firstCheck and then every laterCheck, in case a callback never arrives.
	firstCheck = 10 * time.Minute
	laterCheck = 30 * time.Minute
	// retrySoon is the wait after the provider could not be reached.
	retrySoon = 2 * time.Minute
	// checkPause is the least time between two questions about a page on someone's behalf.
	checkPause     = 3 * time.Second
	reconcileBatch = 50
)

// CheckoutStatus is where an attempt to pay online stands.
type CheckoutStatus string

const (
	CheckoutCreating  CheckoutStatus = "creating"
	CheckoutOpen      CheckoutStatus = "open"
	CheckoutPaid      CheckoutStatus = "paid"
	CheckoutExpired   CheckoutStatus = "expired"
	CheckoutCancelled CheckoutStatus = "cancelled"
	CheckoutFailed    CheckoutStatus = "failed"
	// CheckoutUnapplied holds money the invoice could not take; Returning and Returned are it on its way back.
	CheckoutUnapplied CheckoutStatus = "unapplied"
	CheckoutReturning CheckoutStatus = "returning"
	CheckoutReturned  CheckoutStatus = "returned"
)

// waiting reports whether nothing has come of it yet.
func (s CheckoutStatus) waiting() bool { return s == CheckoutCreating || s == CheckoutOpen }

// CheckoutKind tells a page the team pays on from a charge to a card it saved.
type CheckoutKind string

const (
	Linked  CheckoutKind = "link"
	Charged CheckoutKind = "charge"
)

// Checkout is an attempt to take an invoice's money online, and what came of it: a page at a provider on which it can
// be paid, or a charge to a saved card.
type Checkout struct {
	Kind CheckoutKind
	// MethodID, Attempt and AskedPaymentID are a charge's: the card, which try it is, and the payment asked for.
	MethodID       *uuid.UUID
	Attempt        int
	AskedPaymentID string
	ID             uuid.UUID
	InvoiceID      uuid.UUID
	TeamID         uuid.UUID
	Provider       string
	Status         CheckoutStatus
	AmountMinor    int64
	Currency       string
	// LinkID is the provider's name for the page, or for a charge's order, once it has made one.
	LinkID    *string
	URL       string
	ExpiresAt time.Time
	// What the provider says it received.
	ProviderPaymentID *string
	ReceivedMinor     *int64
	ReceivedCurrency  *string
	ReceivedAt        *time.Time
	// Note says why money received is not on the invoice, or could not be given back.
	Note      string
	PaymentID *uuid.UUID
	StartedBy *uuid.UUID
	// CancelWanted means the provider is still to be told the page can no longer be paid.
	CancelWanted bool
	CheckedAt    *time.Time
	CheckAt      time.Time
	CreatedAt    time.Time
}

// Unapplied is money received that is on no invoice.
type Unapplied struct {
	Checkout
	InvoiceNumber string
	TeamName      string
}

// ErrCheckoutOpen means the invoice has a page waiting to be paid.
var ErrCheckoutOpen = errors.New("this invoice is being paid")

// Payers names whoever pays, for the provider's receipt.
type Payers interface {
	Payer(ctx context.Context, userID uuid.UUID) (name, email string, err error)
}

// ProviderName is the online provider that is set up, or "".
func (s *Service) ProviderName() string {
	if s.o.Gateway == nil {
		return ""
	}
	return s.o.Gateway.Name()
}

// Payable reports whether what is left on an invoice can be paid online.
func (s *Service) Payable(invoice Invoice) bool {
	due := invoice.Outstanding() - invoice.PendingMinor
	return s.o.Gateway != nil && invoice.Number != nil && due > 0 && s.o.Gateway.Payable(due, invoice.Currency)
}

var errNoOnline = httpx.Conflict("Online payment is not set up.")

func (s *Service) now() time.Time { return s.o.Now().UTC() }

// away is the refusal when the provider cannot do what was asked of it. Why is for the log.
func (s *Service) away(ctx context.Context, what string, err error) error {
	s.o.Logger.ErrorContext(ctx, what, "error", err)
	return httpx.New(http.StatusBadGateway, httpx.CodeProviderAway, "The payment provider could not start this payment. Try again shortly.")
}

// Pay returns a page on which what is left on a team's invoice can be paid: the one already waiting, if it still asks
// for that, or a new one.
func (s *Service) Pay(ctx context.Context, teamID, invoiceID uuid.UUID) (Checkout, error) {
	who, err := actor(ctx)
	if err != nil {
		return Checkout{}, err
	}
	if s.o.Gateway == nil {
		return Checkout{}, errNoOnline
	}
	var checkout Checkout
	var number, teamName string
	reused := false
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, err := s.held(ctx, invoiceID)
		if err != nil {
			return err
		}
		// Another team's invoice, and a draft, are not there to be seen.
		if invoice.TeamID != teamID || invoice.Number == nil {
			return httpx.NotFound()
		}
		if invoice.Outstanding() == 0 {
			return httpx.Conflict("Nothing is owed on this invoice.")
		}
		if invoice.PendingMinor, err = s.o.Repository.PendingAmount(ctx, invoiceID); err != nil {
			return err
		}
		due := invoice.Outstanding() - invoice.PendingMinor
		if due <= 0 {
			return httpx.Conflict("Payments already awaited cover what is owed.")
		}
		if !s.o.Gateway.Payable(due, invoice.Currency) {
			return httpx.Conflict("This amount cannot be paid online.")
		}
		number, teamName = *invoice.Number, team.Name
		now := s.now()
		open, err := s.o.Repository.OpenCheckout(ctx, invoiceID)
		switch {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return err
		case open.Kind == Charged && (open.Attempt == 1 || open.LinkID != nil):
			return httpx.Conflict("This invoice is being charged to the saved card.")
		case open.Kind == Charged:
			// Another try is waiting for its day: paying now takes its place.
			open.Status, open.Note = CheckoutCancelled, "paid another way"
			if err := s.o.Repository.SaveCheckout(ctx, open); err != nil {
				return err
			}
		case open.Status == CheckoutCreating && now.Sub(open.CreatedAt) < creatingLimit:
			return httpx.Conflict("A payment is being started. Try again in a moment.")
		case open.Status == CheckoutOpen && open.AmountMinor == due && open.Provider == s.o.Gateway.Name() && open.ExpiresAt.After(now.Add(reuseMargin)):
			checkout, reused = open, true
			return nil
		default:
			s.retire(&open, now)
			if err := s.o.Repository.SaveCheckout(ctx, open); err != nil {
				return err
			}
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		checkout = Checkout{
			Kind: Linked, ID: id, InvoiceID: invoiceID, TeamID: teamID, Provider: s.o.Gateway.Name(), Status: CheckoutCreating,
			AmountMinor: due, Currency: invoice.Currency, ExpiresAt: now.Add(checkoutLife), StartedBy: &who,
			CheckAt: now.Add(creatingLimit), CreatedAt: now,
		}
		if err := s.o.Repository.InsertCheckout(ctx, checkout); err != nil {
			return err
		}
		return s.record(ctx, "billing.checkout_started", "checkout", id, teamID,
			map[string]any{"invoice": number, "amountMinor": due, "currency": invoice.Currency})
	})
	if err != nil || reused {
		return checkout, err
	}
	name, email, err := s.o.Payers.Payer(ctx, who)
	if err != nil {
		return Checkout{}, err
	}
	link, failed := s.o.Gateway.CreateLink(ctx, gateway.LinkRequest{
		Reference: checkout.ID.String(), AmountMinor: checkout.AmountMinor, Currency: checkout.Currency,
		Description: "Invoice " + number + " — " + teamName, Name: name, Email: email,
		ReturnURL: s.o.AppOrigin + billingPath(teamID) + "/invoices/" + invoiceID.String() + "?checkout=" + checkout.ID.String(),
		ExpiresAt: checkout.ExpiresAt,
	})
	// The answer is kept even if whoever asked has gone meanwhile.
	ctx = context.WithoutCancel(ctx)
	err = s.change(ctx, checkout.ID, func(ctx context.Context, _ Team, _ Invoice, c *Checkout) error {
		now := s.now()
		switch {
		case failed != nil:
			if c.Status == CheckoutCreating {
				c.Status, c.Note = CheckoutFailed, "the provider did not make a page"
			}
		default:
			c.LinkID, c.URL = &link.ID, link.URL
			if c.Status == CheckoutCreating {
				c.Status, c.CheckAt = CheckoutOpen, now.Add(firstCheck)
			} else if c.Status == CheckoutCancelled {
				c.CancelWanted, c.CheckAt = true, now
			}
		}
		checkout = *c
		return nil
	})
	if failed != nil {
		return Checkout{}, errors.Join(s.away(ctx, "could not make a payment page", failed), err)
	}
	return checkout, err
}

// retire gives up a page that nobody should pay any more, and notes that the provider is to be told.
func (s *Service) retire(c *Checkout, now time.Time) {
	if c.Status == CheckoutCreating {
		c.Status = CheckoutFailed
		return
	}
	c.Status, c.CancelWanted, c.CheckAt = CheckoutCancelled, c.LinkID != nil, now
}

// change holds a checkout's invoice and the checkout, and saves what work makes of it.
func (s *Service) change(ctx context.Context, id uuid.UUID, work func(context.Context, Team, Invoice, *Checkout) error) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		found, err := s.o.Repository.Checkout(ctx, id)
		if err != nil {
			return missing(err)
		}
		team, invoice, err := s.held(ctx, found.InvoiceID)
		if err != nil {
			return err
		}
		checkout, err := s.o.Repository.LockCheckout(ctx, id)
		if err != nil {
			return missing(err)
		}
		if err := work(ctx, team, invoice, &checkout); err != nil {
			return err
		}
		return s.o.Repository.SaveCheckout(ctx, checkout)
	})
}

// Check asks the provider what became of a team's checkout, as when the payer comes back from its page, and answers
// with how it stands. Where the provider cannot be asked just now, it stands as it did.
func (s *Service) Check(ctx context.Context, teamID, id uuid.UUID) (Checkout, error) {
	checkout, err := s.o.Repository.Checkout(ctx, id)
	if err != nil || checkout.TeamID != teamID {
		if err == nil {
			err = ErrNotFound
		}
		return Checkout{}, missing(err)
	}
	if s.mayAsk(checkout) && (checkout.CheckedAt == nil || s.now().Sub(*checkout.CheckedAt) >= checkPause) {
		if err := s.ask(ctx, checkout); err != nil {
			s.o.Logger.WarnContext(ctx, "could not ask about a payment", "checkout_id", id, "error", err)
		}
		checkout, err = s.o.Repository.Checkout(ctx, id)
	}
	return checkout, err
}

// mayAsk reports whether there is something the provider can still tell of a checkout.
func (s *Service) mayAsk(c Checkout) bool {
	return s.o.Gateway != nil && c.Provider == s.o.Gateway.Name() && c.LinkID != nil && c.ProviderPaymentID == nil
}

// ask asks the provider about a checkout's page and takes in what it says.
func (s *Service) ask(ctx context.Context, checkout Checkout) error {
	if checkout.Kind == Charged {
		return s.pursue(ctx, checkout.ID)
	}
	state, failed := s.o.Gateway.Link(ctx, *checkout.LinkID)
	switch {
	case failed == nil && len(state.Payments) > 0:
		for _, money := range state.Payments {
			if err := s.take(ctx, checkout.ID, money); err != nil {
				return err
			}
		}
		return nil
	case failed == nil && state.Status == gateway.Expired:
		return s.close(ctx, checkout.ID, CheckoutExpired)
	case failed == nil && state.Status == gateway.Cancelled:
		return s.close(ctx, checkout.ID, CheckoutCancelled)
	}
	return errors.Join(failed, s.change(ctx, checkout.ID, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
		now := s.now()
		c.CheckedAt, c.CheckAt = &now, now.Add(laterCheck)
		if failed != nil {
			c.CheckAt = now.Add(retrySoon)
		}
		return nil
	}))
}

// close notes that a page can no longer be paid. One that money came of stays as it is.
func (s *Service) close(ctx context.Context, id uuid.UUID, status CheckoutStatus) error {
	return s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
		if c.Status.waiting() {
			c.Status = status
		}
		c.CancelWanted = false
		now := s.now()
		c.CheckedAt = &now
		return nil
	})
}

// moneyKey is the idempotency key of what a provider did: the same for every telling of it.
func moneyKey(provider, id string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(provider+":"+id))
}

// take puts money the provider received against the checkout's invoice, once. What the invoice cannot take is set
// aside.
func (s *Service) take(ctx context.Context, id uuid.UUID, money gateway.Money) error {
	return s.change(ctx, id, func(ctx context.Context, team Team, invoice Invoice, c *Checkout) error {
		before, err := s.o.Repository.CheckoutByMoney(ctx, c.Provider, money.ID)
		if err == nil {
			// Told again.
			if before.ID == c.ID {
				c.CancelWanted = false
			}
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		now := s.now()
		if c.ProviderPaymentID != nil {
			// A second payment on a page that takes one. It is kept apart, to be given back.
			other := *c
			if other.ID, err = uuid.NewV7(); err != nil {
				return err
			}
			other.Status, other.LinkID, other.URL, other.PaymentID = CheckoutUnapplied, nil, "", nil
			other.ProviderPaymentID, other.ReceivedMinor, other.ReceivedCurrency, other.ReceivedAt = &money.ID, &money.AmountMinor, &money.Currency, &now
			other.Note, other.CancelWanted, other.CheckAt = "this page was paid twice", false, now
			if err := s.o.Repository.InsertCheckout(ctx, other); err != nil {
				return err
			}
			return s.setAside(ctx, invoice, other)
		}
		c.ProviderPaymentID, c.ReceivedMinor, c.ReceivedCurrency, c.ReceivedAt = &money.ID, &money.AmountMinor, &money.Currency, &now
		c.CancelWanted, c.CheckedAt = false, &now
		// Whatever was noted before no longer matters: the money is here.
		c.Note = ""
		switch {
		case invoice.Status == Void:
			c.Note = "the invoice was cancelled"
		case money.Currency != invoice.Currency:
			c.Note = "it is in another currency than the invoice"
		case money.AmountMinor > invoice.Outstanding():
			c.Note = "less than this was owed on the invoice"
		}
		if c.Note != "" {
			c.Status = CheckoutUnapplied
			return s.setAside(ctx, invoice, *c)
		}
		paymentID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		payment := Payment{
			ID: paymentID, InvoiceID: invoice.ID, TeamID: invoice.TeamID, Kind: Received, Provider: c.Provider,
			Status: PaymentPaid, AmountMinor: money.AmountMinor, Currency: invoice.Currency, Reference: money.ID,
			PaidOn: s.today(), IdempotencyKey: moneyKey(c.Provider, money.ID),
		}
		if err := s.o.Repository.InsertPayment(ctx, payment, nil, nil); err != nil {
			return err
		}
		c.Status, c.PaymentID = CheckoutPaid, &paymentID
		if err := s.record(ctx, "billing.payment_received", "payment", paymentID, invoice.TeamID, map[string]any{
			"invoice": *invoice.Number, "amountMinor": money.AmountMinor, "currency": money.Currency, "online": true,
		}); err != nil {
			return err
		}
		return s.receive(ctx, team, invoice, money.AmountMinor)
	})
}

func (s *Service) setAside(ctx context.Context, invoice Invoice, c Checkout) error {
	return s.record(ctx, "billing.payment_unapplied", "checkout", c.ID, invoice.TeamID, map[string]any{
		"invoice": number(invoice), "amountMinor": *c.ReceivedMinor, "currency": *c.ReceivedCurrency, "why": c.Note,
	})
}

func number(i Invoice) string {
	if i.Number == nil {
		return ""
	}
	return *i.Number
}

// Callback takes in news the provider posts. It must be signed. News of what is not ours, or known already, is
// accepted and changes nothing, so that the provider does not keep sending it.
func (s *Service) Callback(ctx context.Context, header http.Header, body []byte) error {
	if s.o.Gateway == nil {
		return httpx.NotFound()
	}
	event, err := s.o.Gateway.Callback(header, body)
	if errors.Is(err, gateway.ErrSignature) {
		return httpx.BadRequest("The signature does not hold.")
	}
	if err != nil {
		return httpx.BadRequest("The request could not be read.")
	}
	switch event.Kind {
	case gateway.LinkPaid, gateway.LinkExpired, gateway.LinkCancelled:
		checkout, err := s.about(ctx, event)
		if errors.Is(err, ErrNotFound) {
			s.o.Logger.WarnContext(ctx, "news of a payment page this installation does not know", "kind", event.Kind)
			return nil
		}
		if err != nil {
			return err
		}
		switch event.Kind {
		case gateway.LinkPaid:
			return s.take(ctx, checkout.ID, event.Payment)
		case gateway.LinkExpired:
			return s.close(ctx, checkout.ID, CheckoutExpired)
		}
		return s.close(ctx, checkout.ID, CheckoutCancelled)
	case gateway.RefundChanged:
		return s.refundNews(ctx, event.Refund)
	case gateway.MandateChanged:
		return s.mandateNews(ctx, event)
	case gateway.ChargeChanged:
		return s.chargeNews(ctx, event.OrderID)
	}
	return nil
}

// about finds the checkout news is of: by the provider's name for the page, or by ours, for a page whose making was
// never confirmed.
func (s *Service) about(ctx context.Context, event gateway.Event) (Checkout, error) {
	checkout, err := s.o.Repository.CheckoutByLink(ctx, s.o.Gateway.Name(), event.LinkID)
	if !errors.Is(err, ErrNotFound) {
		return checkout, err
	}
	id, bad := uuid.Parse(event.Reference)
	if bad != nil {
		return Checkout{}, ErrNotFound
	}
	checkout, err = s.o.Repository.Checkout(ctx, id)
	if err == nil && (checkout.Provider != s.o.Gateway.Name() || checkout.LinkID != nil) {
		return Checkout{}, ErrNotFound
	}
	return checkout, err
}

// refundNews takes in what the provider says of money going back.
func (s *Service) refundNews(ctx context.Context, news gateway.Refund) error {
	provider := s.o.Gateway.Name()
	if id, bad := uuid.Parse(news.Reference); bad == nil {
		payment, err := s.o.Repository.Payment(ctx, id)
		switch {
		case err == nil && payment.Provider == provider && payment.Kind == Returned:
			return s.settleRefund(ctx, id, news)
		case err != nil && !errors.Is(err, ErrNotFound):
			return err
		}
		checkout, err := s.o.Repository.Checkout(ctx, id)
		switch {
		case err == nil && checkout.Provider == provider && checkout.ProviderPaymentID != nil && *checkout.ProviderPaymentID == news.PaymentID:
			return s.settleReturn(ctx, id, news)
		case err != nil && !errors.Is(err, ErrNotFound):
			return err
		}
	}
	// Not asked for here: someone made it at the provider's own screens. It counts once it has happened.
	if news.Status != gateway.Processed {
		return nil
	}
	checkout, err := s.o.Repository.CheckoutByMoney(ctx, provider, news.PaymentID)
	switch {
	case err == nil && (checkout.Status == CheckoutUnapplied || checkout.Status == CheckoutReturning):
		if news.AmountMinor < *checkout.ReceivedMinor {
			s.o.Logger.WarnContext(ctx, "part of unapplied money was given back at the provider", "checkout_id", checkout.ID)
			return nil
		}
		return s.settleReturn(ctx, checkout.ID, news)
	case err != nil && !errors.Is(err, ErrNotFound):
		return err
	}
	known, err := s.o.Repository.ProviderRecord(ctx, provider, news.ID, Returned)
	switch {
	case err == nil:
		return s.settleRefund(ctx, known.ID, news)
	case !errors.Is(err, ErrNotFound):
		return err
	}
	payment, err := s.o.Repository.ProviderRecord(ctx, provider, news.PaymentID, Received)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.recordOutsideRefund(ctx, payment.ID, news)
}

// recordOutsideRefund puts on the books money given back without the application asking.
func (s *Service) recordOutsideRefund(ctx context.Context, paymentID uuid.UUID, news gateway.Refund) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, payment, err := s.heldPayment(ctx, paymentID)
		if err != nil {
			return err
		}
		key := moneyKey(payment.Provider, news.ID)
		if _, err := s.o.Repository.PaymentByKey(ctx, key); !errors.Is(err, ErrNotFound) {
			return err
		}
		// One asked for here, known by the provider's name for it.
		if _, err := s.o.Repository.ProviderRecord(ctx, payment.Provider, news.ID, Returned); !errors.Is(err, ErrNotFound) {
			return err
		}
		reserved, err := s.o.Repository.ReservedRefunds(ctx, paymentID)
		if err != nil {
			return err
		}
		ofInvoice, err := s.refundable(ctx, invoice)
		if err != nil {
			return err
		}
		if (payment.Status != PaymentPaid) || news.Currency != payment.Currency || news.AmountMinor > min(payment.AmountMinor-reserved, ofInvoice) {
			s.o.Logger.ErrorContext(ctx, "a refund made at the provider does not fit the books", "payment_id", paymentID, "refund", news.ID)
			return nil
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		refund := Payment{
			ID: id, InvoiceID: invoice.ID, TeamID: invoice.TeamID, Kind: Returned, RefundsPaymentID: &paymentID,
			Provider: payment.Provider, Status: PaymentPaid, AmountMinor: news.AmountMinor, Currency: payment.Currency,
			Reference: news.ID, PaidOn: s.today(), IdempotencyKey: key,
		}
		if err := s.o.Repository.InsertPayment(ctx, refund, nil, nil); err != nil {
			return err
		}
		return s.givenBack(ctx, team, invoice, payment, refund)
	})
}

// givenBack counts a refund that has happened, already recorded as paid, and says so.
func (s *Service) givenBack(ctx context.Context, team Team, invoice Invoice, payment, refund Payment) error {
	returned, err := s.o.Repository.RefundedOf(ctx, payment.ID)
	if err != nil {
		return err
	}
	if returned == payment.AmountMinor {
		if err := s.o.Repository.SetPaymentStatus(ctx, payment.ID, PaymentRefunded, ""); err != nil {
			return err
		}
	}
	if err := s.move(ctx, invoice, invoice.PaidMinor, invoice.RefundedMinor+refund.AmountMinor); err != nil {
		return err
	}
	if err := s.record(ctx, "billing.payment_refunded", "payment", refund.ID, invoice.TeamID, map[string]any{
		"invoice": number(invoice), "refunds": payment.ID, "amountMinor": refund.AmountMinor, "currency": refund.Currency,
	}); err != nil {
		return err
	}
	return s.tell(ctx, team, NewsPaymentRefunded, invoicePath(invoice),
		map[string]string{"Number": number(invoice), "Amount": Format(refund.AmountMinor, refund.Currency)})
}

// settleRefund says what became of a refund the application asked for.
func (s *Service) settleRefund(ctx context.Context, id uuid.UUID, news gateway.Refund) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, refund, err := s.heldPayment(ctx, id)
		if err != nil || refund.Status != PaymentPending || refund.Kind != Returned {
			return err
		}
		payment, err := s.o.Repository.Payment(ctx, *refund.RefundsPaymentID)
		if err != nil {
			return err
		}
		if news.PaymentID != payment.Reference {
			return nil
		}
		switch news.Status {
		case gateway.Pending:
			next := s.now().Add(laterCheck)
			return s.o.Repository.SetPaymentCheck(ctx, id, &next, news.ID)
		case gateway.Failed:
			if err := s.o.Repository.SetPaymentStatus(ctx, id, PaymentFailed, "The payment provider could not make this refund."); err != nil {
				return err
			}
			if err := s.o.Repository.SetPaymentCheck(ctx, id, nil, news.ID); err != nil {
				return err
			}
			return s.record(ctx, "billing.refund_failed", "payment", id, invoice.TeamID,
				map[string]any{"invoice": number(invoice), "amountMinor": refund.AmountMinor, "currency": refund.Currency})
		}
		if err := s.o.Repository.SetPaymentStatus(ctx, id, PaymentPaid, ""); err != nil {
			return err
		}
		if err := s.o.Repository.SetPaymentCheck(ctx, id, nil, news.ID); err != nil {
			return err
		}
		return s.givenBack(ctx, team, invoice, payment, refund)
	})
}

// sendRefund asks the provider to make a refund that is recorded as awaited, unless it has it already.
func (s *Service) sendRefund(ctx context.Context, id uuid.UUID) error {
	refund, err := s.o.Repository.Payment(ctx, id)
	if err != nil || s.o.Gateway == nil || refund.Status != PaymentPending || refund.Provider != s.o.Gateway.Name() || refund.RefundsPaymentID == nil {
		return err
	}
	payment, err := s.o.Repository.Payment(ctx, *refund.RefundsPaymentID)
	if err != nil {
		return err
	}
	later := func(failed error) error {
		next := s.now().Add(retrySoon)
		return errors.Join(failed, s.o.Repository.SetPaymentCheck(ctx, id, &next, ""))
	}
	news, err := s.refundOf(ctx, payment.Reference, refund.AmountMinor, id)
	if err != nil {
		return later(err)
	}
	ctx = context.WithoutCancel(ctx)
	return s.settleRefund(ctx, id, news)
}

// refundOf returns the provider's refund of a reference, making it if there is none. A refusal is a failed refund.
func (s *Service) refundOf(ctx context.Context, paymentID string, amount int64, reference uuid.UUID) (gateway.Refund, error) {
	known, err := s.o.Gateway.Refunds(ctx, paymentID)
	if err != nil {
		return gateway.Refund{}, err
	}
	for _, refund := range known {
		if refund.Reference == reference.String() {
			return refund, nil
		}
	}
	made, err := s.o.Gateway.Refund(ctx, gateway.RefundRequest{PaymentID: paymentID, AmountMinor: amount, Reference: reference.String()})
	var refused gateway.Rejected
	// "Duplicate" means it was asked for already, and is to be found again.
	if errors.As(err, &refused) && !strings.Contains(strings.ToLower(refused.Reason), "duplicate") {
		s.o.Logger.WarnContext(ctx, "the payment provider refused a refund", "error", err)
		return gateway.Refund{PaymentID: paymentID, Status: gateway.Failed}, nil
	}
	return made, err
}

// Return gives back money that is on no invoice.
func (s *Service) Return(ctx context.Context, id uuid.UUID) error {
	if s.o.Gateway == nil {
		return errNoOnline
	}
	err := s.change(ctx, id, func(ctx context.Context, _ Team, invoice Invoice, c *Checkout) error {
		if c.Status != CheckoutUnapplied || c.Provider != s.o.Gateway.Name() {
			return httpx.Conflict("This money is not waiting to be given back.")
		}
		now := s.now()
		c.Status, c.Note, c.CheckAt = CheckoutReturning, "", now
		return s.record(ctx, "billing.payment_return_requested", "checkout", id, c.TeamID,
			map[string]any{"invoice": number(invoice), "amountMinor": *c.ReceivedMinor, "currency": *c.ReceivedCurrency})
	})
	if err != nil {
		return err
	}
	if err := s.sendReturn(ctx, id); err != nil {
		// It is asked again by the worker.
		s.o.Logger.WarnContext(ctx, "could not give money back yet", "checkout_id", id, "error", err)
	}
	return nil
}

func (s *Service) sendReturn(ctx context.Context, id uuid.UUID) error {
	checkout, err := s.o.Repository.Checkout(ctx, id)
	if err != nil || s.o.Gateway == nil || checkout.Status != CheckoutReturning || checkout.Provider != s.o.Gateway.Name() {
		return err
	}
	news, err := s.refundOf(ctx, *checkout.ProviderPaymentID, *checkout.ReceivedMinor, id)
	if err != nil {
		return errors.Join(err, s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			c.CheckAt = s.now().Add(retrySoon)
			return nil
		}))
	}
	return s.settleReturn(context.WithoutCancel(ctx), id, news)
}

func (s *Service) settleReturn(ctx context.Context, id uuid.UUID, news gateway.Refund) error {
	return s.change(ctx, id, func(ctx context.Context, _ Team, invoice Invoice, c *Checkout) error {
		if (c.Status != CheckoutReturning && c.Status != CheckoutUnapplied) || news.PaymentID != *c.ProviderPaymentID {
			return nil
		}
		switch news.Status {
		case gateway.Pending:
			c.Status, c.CheckAt = CheckoutReturning, s.now().Add(laterCheck)
		case gateway.Failed:
			c.Status, c.Note = CheckoutUnapplied, "the provider could not give it back"
		default:
			c.Status, c.Note = CheckoutReturned, ""
			return s.record(ctx, "billing.payment_returned", "checkout", id, c.TeamID,
				map[string]any{"invoice": number(invoice), "amountMinor": *c.ReceivedMinor, "currency": *c.ReceivedCurrency})
		}
		return nil
	})
}

// Unapplied lists money received that is on no invoice.
func (s *Service) Unapplied(ctx context.Context) ([]Unapplied, error) {
	return s.o.Repository.Unapplied(ctx)
}

// Reconcile does what online payments need with time: it withdraws pages that should no longer be paid, asks about
// those not heard of, and carries on with refunds. The worker runs it. It goes on while billing is switched off, since
// money already on its way must still be counted. One thing that fails does not hold up the rest.
func (s *Service) Reconcile(ctx context.Context) error {
	if s.o.Gateway == nil {
		return nil
	}
	var failures []error
	keep := func(err error) {
		if err != nil {
			failures = append(failures, err)
		}
	}
	unpayable, err := s.o.Repository.Unpayable(ctx, reconcileBatch)
	keep(err)
	for _, id := range unpayable {
		keep(s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			if c.Status == CheckoutOpen {
				s.retire(c, s.now())
			}
			return nil
		}))
	}
	due, err := s.o.Repository.DueCheckouts(ctx, s.now(), reconcileBatch)
	keep(err)
	for _, id := range due {
		keep(s.look(ctx, id))
	}
	refunds, err := s.o.Repository.DueRefunds(ctx, s.now(), reconcileBatch)
	keep(err)
	for _, id := range refunds {
		keep(s.sendRefund(ctx, id))
	}
	methods, err := s.o.Repository.DueMethods(ctx, s.now(), reconcileBatch)
	keep(err)
	for _, id := range methods {
		keep(s.lookAtMethod(ctx, id))
	}
	return errors.Join(failures...)
}

// look does what a checkout is due.
func (s *Service) look(ctx context.Context, id uuid.UUID) error {
	checkout, err := s.o.Repository.Checkout(ctx, id)
	if err != nil || checkout.Provider != s.o.Gateway.Name() {
		return err
	}
	switch {
	case checkout.Kind == Charged && checkout.Status.waiting():
		return s.pursue(ctx, id)
	case checkout.Status == CheckoutCreating:
		return s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			if c.Status == CheckoutCreating {
				c.Status, c.Note = CheckoutFailed, "the provider did not make a page"
			}
			return nil
		})
	case checkout.Status == CheckoutReturning:
		return s.sendReturn(ctx, id)
	case checkout.CancelWanted:
		return s.withdraw(ctx, checkout)
	case s.mayAsk(checkout):
		return s.ask(ctx, checkout)
	}
	return nil
}

// withdraw tells the provider that a page can no longer be paid. Only the provider's word that it cannot be paid ends
// the telling: it may refuse for a moment, while it is busy with the page.
func (s *Service) withdraw(ctx context.Context, checkout Checkout) error {
	retry := func(failed error) error {
		return errors.Join(failed, s.change(ctx, checkout.ID, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			c.CheckAt = s.now().Add(retrySoon)
			return nil
		}))
	}
	failed := s.o.Gateway.CancelLink(ctx, *checkout.LinkID)
	if failed == nil {
		return s.close(ctx, checkout.ID, CheckoutCancelled)
	}
	var refused gateway.Rejected
	if !errors.As(failed, &refused) {
		return retry(failed)
	}
	// Paid or expired already, perhaps: find out which, and take in any money.
	state, err := s.o.Gateway.Link(ctx, *checkout.LinkID)
	switch {
	case err != nil:
		return retry(err)
	case len(state.Payments) > 0:
		for _, money := range state.Payments {
			if err := s.take(ctx, checkout.ID, money); err != nil {
				return err
			}
		}
		return nil
	case state.Status != gateway.Open:
		return s.close(ctx, checkout.ID, CheckoutCancelled)
	}
	return retry(nil)
}
