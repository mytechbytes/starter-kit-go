// Automatic payment: a team saves a card on the payment provider's page and agrees that it may be charged. When a plan
// is billed afterwards, the card is asked for what is owed. A charge is a checkout of its own kind, so an invoice has
// one thing under way at a time and money counts once, by the same rules as a page the team pays on. What the provider
// says is asked of it; nothing is believed from a browser, and callbacks only say when to ask.

package billing

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/billing/gateway"
	"starterkit/internal/platform/httpx"
)

const (
	// proofMinor is taken as a card is saved, and given back: one rupee.
	proofMinor = 100
	// mandateLife is how long the page to save a card on can be used.
	mandateLife = 24 * time.Hour
	// mandateCheck is how often a card not yet confirmed is asked about, and cardCheck one in use.
	mandateCheck = 5 * time.Minute
	cardCheck    = 24 * time.Hour
	// A charge under way is asked about every chargeCheck; the provider takes about a day and a half.
	chargeCheck = time.Hour
	// A request for money that was cut off may be made again after askAgain, if the order still shows no payment.
	askAgain = 15 * time.Minute
	// asking marks a charge whose money is being asked for, so that one asker at a time does it.
	asking = "asking"
	// A charge that fails is tried again a day later, up to chargeAttempts times in all.
	chargeAttempts = 3
	chargeRetry    = 24 * time.Hour
	// mostMandate is the highest ceiling a team can set: a million rupees at once.
	mostMandate = 100_000_000
)

// MethodStatus is where a saved way of paying stands.
type MethodStatus string

const (
	MethodCreating MethodStatus = "creating"
	MethodPending  MethodStatus = "pending"
	MethodActive   MethodStatus = "active"
	MethodRemoving MethodStatus = "removing"
	MethodFailed   MethodStatus = "failed"
	MethodRemoved  MethodStatus = "removed"
)

// waiting reports whether the team has yet to agree.
func (s MethodStatus) waiting() bool { return s == MethodCreating || s == MethodPending }

// Method is a card a team has saved, or is saving, with the provider.
type Method struct {
	ID       uuid.UUID
	TeamID   uuid.UUID
	Provider string
	Status   MethodStatus
	// LinkID names the page the card is saved on, CustomerID and CardID the payer and card, all as the provider does.
	LinkID     *string
	URL        string
	CustomerID string
	CardID     string
	Label      string
	// MaxMinor is the most that may be taken at once.
	MaxMinor      int64
	Currency      string
	PayerName     string
	PayerEmail    string
	Contact       string
	ProofID       string
	ProofReturned bool
	Note          string
	ExpiresAt     time.Time
	StartedBy     *uuid.UUID
	CheckedAt     *time.Time
	CheckAt       *time.Time
	CreatedAt     time.Time
}

// recurring is the provider, where automatic payment is set up.
func (s *Service) recurring() (gateway.Recurring, bool) {
	if !s.o.Autopay {
		return nil, false
	}
	r, ok := s.o.Gateway.(gateway.Recurring)
	return r, ok
}

// AutopayAvailable reports whether teams can save a card.
func (s *Service) AutopayAvailable() bool { _, ok := s.recurring(); return ok }

var errNoAutopay = httpx.Conflict("Automatic payment is not set up.")

// Autopay returns the card a team pays with, and the one it is saving, each nil where there is none. A card that
// failed is returned as waiting, to say why, until another is begun.
func (s *Service) Autopay(ctx context.Context, teamID uuid.UUID) (active, waiting *Method, err error) {
	methods, err := s.o.Repository.Methods(ctx, teamID)
	if err != nil {
		return nil, nil, err
	}
	for i, m := range methods { // newest first
		switch {
		case m.Status == MethodActive && active == nil:
			active = &methods[i]
		case i == 0 && (m.Status.waiting() || m.Status == MethodFailed):
			waiting = &methods[i]
		}
	}
	return active, waiting, nil
}

var contactForm = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

// NewMandate is what a team gives to save a card.
type NewMandate struct {
	Contact  string
	MaxMinor int64
}

// StartAutopay makes the page on which a team saves a card, replacing any it had begun. A card in use stays until the
// new one is confirmed.
func (s *Service) StartAutopay(ctx context.Context, teamID uuid.UUID, in NewMandate) (Method, error) {
	who, err := actor(ctx)
	if err != nil {
		return Method{}, err
	}
	provider, ok := s.recurring()
	if !ok {
		return Method{}, errNoAutopay
	}
	problems := map[string]string{}
	in.Contact = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(in.Contact))
	if !contactForm.MatchString(in.Contact) {
		problems["contact"] = "Enter a mobile number of 8 to 15 digits."
	}
	if in.MaxMinor < proofMinor || in.MaxMinor > mostMandate {
		problems["maxAmountMinor"] = "Choose from INR 1.00 to INR 10,00,000.00."
	}
	if len(problems) > 0 {
		return Method{}, httpx.Invalid(problems)
	}
	name, email, err := s.o.Payers.Payer(ctx, who)
	if err != nil {
		return Method{}, err
	}
	if email == "" {
		return Method{}, httpx.Conflict("Add an email address to your account first: the payment provider needs one.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Method{}, err
	}
	now := s.now()
	check := now.Add(creatingLimit)
	method := Method{
		ID: id, TeamID: teamID, Provider: provider.Name(), Status: MethodCreating, MaxMinor: in.MaxMinor, Currency: "INR",
		PayerName: name, PayerEmail: email, Contact: in.Contact, ExpiresAt: now.Add(mandateLife), StartedBy: &who,
		CheckAt: &check, CreatedAt: now,
	}
	var teamName string
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.LockTeam(ctx, teamID)
		if err != nil {
			return missing(err)
		}
		if team.Archived || team.Deleted {
			return httpx.Conflict("This team is archived.")
		}
		teamName = team.Name
		methods, err := s.o.Repository.Methods(ctx, teamID)
		if err != nil {
			return err
		}
		for _, m := range methods {
			if !m.Status.waiting() {
				continue
			}
			if m.Status == MethodCreating && now.Sub(m.CreatedAt) < creatingLimit {
				return httpx.Conflict("A card is being set up. Try again in a moment.")
			}
			if err := s.o.Repository.SaveMethod(ctx, discarded(m, now)); err != nil {
				return err
			}
		}
		if err := s.o.Repository.InsertMethod(ctx, method); err != nil {
			return err
		}
		return s.record(ctx, "billing.autopay_started", "payment_method", id, teamID, map[string]any{"maxAmountMinor": in.MaxMinor})
	})
	if err != nil {
		return Method{}, err
	}
	mandate, failed := provider.CreateMandate(ctx, gateway.MandateRequest{
		Reference: id.String(), Name: name, Email: email, Contact: in.Contact, Description: "Automatic payment for " + teamName,
		ProofMinor: proofMinor, MaxMinor: in.MaxMinor, Currency: method.Currency, ExpiresAt: method.ExpiresAt,
	})
	ctx = context.WithoutCancel(ctx)
	err = s.changeMethod(ctx, id, func(_ context.Context, _ Team, m *Method) error {
		if m.Status != MethodCreating {
			return nil
		}
		if failed != nil {
			m.Status, m.Note, m.CheckAt = MethodFailed, "the provider did not make a page", nil
		} else {
			next := s.now().Add(mandateCheck)
			m.Status, m.LinkID, m.URL, m.CustomerID, m.CheckAt = MethodPending, &mandate.ID, mandate.URL, mandate.CustomerID, &next
		}
		method = *m
		return nil
	})
	if failed != nil {
		s.o.Logger.ErrorContext(ctx, "could not make a page to save a card", "error", failed)
		return Method{}, errors.Join(httpx.New(http.StatusBadGateway, httpx.CodeProviderAway,
			"The payment provider could not start this payment. Try again shortly."), err)
	}
	return method, err
}

// changeMethod holds a method's team and the method, and saves what work makes of it.
func (s *Service) changeMethod(ctx context.Context, id uuid.UUID, work func(context.Context, Team, *Method) error) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		found, err := s.o.Repository.Method(ctx, id)
		if err != nil {
			return missing(err)
		}
		team, err := s.o.Repository.LockTeam(ctx, found.TeamID)
		if err != nil {
			return err
		}
		method, err := s.o.Repository.Method(ctx, id)
		if err != nil {
			return err
		}
		if err := work(ctx, team, &method); err != nil {
			return err
		}
		return s.o.Repository.SaveMethod(ctx, method)
	})
}

// CheckAutopay asks the provider about the card a team is saving, as when the payer comes back from its page.
func (s *Service) CheckAutopay(ctx context.Context, teamID uuid.UUID) error {
	_, waiting, err := s.Autopay(ctx, teamID)
	if err != nil || waiting == nil || !waiting.Status.waiting() {
		return err
	}
	if waiting.CheckedAt != nil && s.now().Sub(*waiting.CheckedAt) < checkPause {
		return nil
	}
	if err := s.lookAtMethod(ctx, waiting.ID); err != nil {
		s.o.Logger.WarnContext(ctx, "could not ask about a saved card", "method_id", waiting.ID, "error", err)
	}
	return nil
}

// RemoveAutopay stops charging a team's card, and has the provider forget it.
func (s *Service) RemoveAutopay(ctx context.Context, teamID uuid.UUID) error {
	var going []uuid.UUID
	err := s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.o.Repository.LockTeam(ctx, teamID); err != nil {
			return missing(err)
		}
		var err error
		if going, err = s.forget(ctx, teamID); err != nil {
			return err
		}
		if len(going) == 0 {
			return httpx.Conflict("This team has no automatic payment to remove.")
		}
		return s.record(ctx, "billing.autopay_removed", "team", teamID, teamID, nil)
	})
	if err != nil {
		return err
	}
	for _, id := range going {
		if err := s.lookAtMethod(ctx, id); err != nil {
			// It is asked again by the worker.
			s.o.Logger.WarnContext(ctx, "could not remove a saved card yet", "method_id", id, "error", err)
		}
	}
	return nil
}

// forget marks every card of a held team to be forgotten, withdraws charges not yet asked for, and returns the cards
// the provider has to be told about.
func (s *Service) forget(ctx context.Context, teamID uuid.UUID) ([]uuid.UUID, error) {
	methods, err := s.o.Repository.Methods(ctx, teamID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var going []uuid.UUID
	for _, m := range methods {
		if m.Status == MethodRemoving {
			continue
		}
		m = discarded(m, now)
		if err := s.o.Repository.SaveMethod(ctx, m); err != nil {
			return nil, err
		}
		going = append(going, m.ID)
	}
	return going, s.o.Repository.WithdrawCharges(ctx, teamID)
}

// discarded is a method no longer wanted. One the provider holds something of, a card or a page still open to save
// one on, is to be cleared there first.
func discarded(m Method, now time.Time) Method {
	if m.Status == MethodActive || (m.Status == MethodPending && m.LinkID != nil) {
		m.Status, m.URL, m.CheckAt = MethodRemoving, "", &now
		return m
	}
	m.Status, m.URL, m.CheckAt = MethodRemoved, "", nil
	return m
}

// clear has the provider forget a discarded method: it gives back what proved the card, forgets the card, and watches
// a page left open until it can no longer be used.
func (s *Service) clear(ctx context.Context, provider gateway.Recurring, method *Method) (done bool, err error) {
	if method.CardID == "" && method.LinkID != nil {
		state, err := provider.Mandate(ctx, *method.LinkID)
		switch {
		case err != nil:
			return false, err
		case state.Status == gateway.Paid && state.PaymentID != "":
			// Someone saved a card on the page after all.
			card, err := provider.PaymentCard(ctx, state.PaymentID)
			if err != nil || card == "" {
				return false, err
			}
			method.CardID, method.ProofID = card, state.PaymentID
		case state.Status == gateway.Open && s.now().Before(method.ExpiresAt):
			return false, nil
		}
	}
	if method.ProofID != "" && !method.ProofReturned {
		if _, err := s.refundOf(ctx, method.ProofID, proofMinor, method.ID); err != nil {
			return false, err
		}
		method.ProofReturned = true
	}
	if method.CardID == "" {
		return true, nil
	}
	var refused gateway.Rejected
	// A refusal means there is nothing to forget.
	if err := provider.ForgetCard(ctx, method.CustomerID, method.CardID); err != nil && !errors.As(err, &refused) {
		return false, err
	}
	return true, nil
}

// lookAtMethod does what a saved card is due: finds out whether it was agreed to, gives back what proved it, notices
// that it can no longer be charged, or has the provider forget it.
func (s *Service) lookAtMethod(ctx context.Context, id uuid.UUID) error {
	method, err := s.o.Repository.Method(ctx, id)
	if err != nil {
		return err
	}
	provider, ok := s.recurring()
	if !ok || method.Provider != provider.Name() {
		return nil
	}
	// later puts the next look off, whatever came of this one.
	later := func(after time.Duration, failed error) error {
		return errors.Join(failed, s.changeMethod(ctx, id, func(_ context.Context, _ Team, m *Method) error {
			if m.Status == method.Status {
				now := s.now()
				next := now.Add(after)
				m.CheckedAt, m.CheckAt = &now, &next
			}
			return nil
		}))
	}
	// fail gives up a card, saying why.
	fail := func(why string) error {
		return s.changeMethod(ctx, id, func(ctx context.Context, team Team, m *Method) error {
			if m.Status != method.Status {
				return nil
			}
			was := m.Status
			m.Status, m.Note, m.CheckAt = MethodFailed, why, nil
			if err := s.o.Repository.WithdrawCharges(ctx, m.TeamID); err != nil {
				return err
			}
			if err := s.record(ctx, "billing.autopay_failed", "payment_method", id, m.TeamID, map[string]any{"why": why}); err != nil {
				return err
			}
			if was != MethodActive {
				return nil
			}
			return s.tell(ctx, team, NewsAutopayEnded, billingPath(m.TeamID), map[string]string{"Card": m.Label})
		})
	}
	switch method.Status {
	case MethodCreating:
		return fail("the provider did not make a page")
	case MethodPending:
		state, err := provider.Mandate(ctx, *method.LinkID)
		switch {
		case err != nil:
			return later(retrySoon, err)
		case state.Status == gateway.Expired || state.Status == gateway.Cancelled:
			return fail("the page to save the card ran out")
		case state.Status != gateway.Paid || state.PaymentID == "":
			if s.now().After(method.ExpiresAt.Add(mandateLife)) {
				return fail("the page to save the card ran out")
			}
			return later(mandateCheck, nil)
		}
		cardID, err := provider.PaymentCard(ctx, state.PaymentID)
		if err != nil {
			return later(retrySoon, err)
		}
		if cardID == "" {
			return later(mandateCheck, nil)
		}
		card, err := provider.Card(ctx, method.CustomerID, cardID)
		if err != nil {
			return later(retrySoon, err)
		}
		if card.Status == gateway.CardRefused {
			return fail("the bank did not agree to automatic payment")
		}
		err = s.changeMethod(ctx, id, func(ctx context.Context, team Team, m *Method) error {
			if m.Status != MethodPending {
				return nil
			}
			now := s.now()
			m.CardID, m.ProofID, m.CheckedAt, m.Label = cardID, state.PaymentID, &now, blank(card.Label, "Card")
			if card.Status != gateway.CardReady {
				next := now.Add(mandateCheck)
				m.CheckAt = &next
				return nil
			}
			// The card it replaces is forgotten.
			others, err := s.o.Repository.Methods(ctx, m.TeamID)
			if err != nil {
				return err
			}
			for _, old := range others {
				if old.ID != m.ID && old.Status == MethodActive {
					old.Status, old.CheckAt = MethodRemoving, &now
					if err := s.o.Repository.SaveMethod(ctx, old); err != nil {
						return err
					}
				}
			}
			m.Status, m.URL, m.CheckAt = MethodActive, "", &now
			if err := s.record(ctx, "billing.autopay_on", "payment_method", id, m.TeamID, map[string]any{"card": m.Label}); err != nil {
				return err
			}
			return s.tell(ctx, team, NewsAutopayOn, billingPath(m.TeamID),
				map[string]string{"Card": m.Label, "Amount": Format(m.MaxMinor, m.Currency)})
		})
		return err
	case MethodActive:
		if method.ProofID != "" && !method.ProofReturned {
			// Asked with the method's own name, so it is given back once.
			refund, err := s.refundOf(ctx, method.ProofID, proofMinor, method.ID)
			if err != nil {
				return later(retrySoon, err)
			}
			if refund.Status == gateway.Failed {
				s.o.Logger.ErrorContext(ctx, "could not give back what proved a card", "method_id", id, "payment", method.ProofID)
			}
			return s.changeMethod(ctx, id, func(_ context.Context, _ Team, m *Method) error {
				now := s.now()
				next := now.Add(cardCheck)
				m.ProofReturned, m.CheckedAt, m.CheckAt = true, &now, &next
				return nil
			})
		}
		card, err := provider.Card(ctx, method.CustomerID, method.CardID)
		if err != nil {
			return later(retrySoon, err)
		}
		if card.Status == gateway.CardRefused {
			return fail("the card can no longer be charged")
		}
		return later(cardCheck, nil)
	case MethodRemoving:
		cleared := method
		done, err := s.clear(ctx, provider, &cleared)
		if err != nil {
			return later(retrySoon, err)
		}
		if !done {
			return later(mandateCheck, nil)
		}
		return s.changeMethod(ctx, id, func(_ context.Context, _ Team, m *Method) error {
			if m.Status == MethodRemoving {
				m.CardID, m.ProofID, m.ProofReturned = cleared.CardID, cleared.ProofID, cleared.ProofReturned
				m.Status, m.CheckAt = MethodRemoved, nil
			}
			return nil
		})
	}
	return nil
}

// queueCharge asks for an invoice's money from the team's saved card, if it has one that may be asked. It runs in the
// transaction that issued the invoice, with the team held; the worker does the asking.
func (s *Service) queueCharge(ctx context.Context, team Team, invoice Invoice) error {
	provider, ok := s.recurring()
	if !ok || invoice.SubscriptionID == nil || invoice.Outstanding() == 0 || !provider.ChargesIn(invoice.Currency) {
		return nil
	}
	methods, err := s.o.Repository.Methods(ctx, invoice.TeamID)
	if err != nil {
		return err
	}
	for _, m := range methods {
		if m.Status != MethodActive || m.Provider != provider.Name() || m.Currency != invoice.Currency {
			continue
		}
		due := invoice.Outstanding()
		if !provider.Payable(due, invoice.Currency) {
			return nil
		}
		if due > m.MaxMinor {
			return s.tell(ctx, team, NewsAutopayOverLimit, invoicePath(invoice), map[string]string{
				"Number": number(invoice), "Amount": Format(due, invoice.Currency),
			})
		}
		return s.insertCharge(ctx, invoice, m, due, 1, s.now())
	}
	return nil
}

// insertCharge queues a charge, unless the invoice has a page waiting to be paid: the team is seeing to it. It runs
// in a transaction that holds the invoice's team, so nothing else is queued meanwhile.
func (s *Service) insertCharge(ctx context.Context, invoice Invoice, m Method, amount int64, attempt int, at time.Time) error {
	if _, err := s.o.Repository.OpenCheckout(ctx, invoice.ID); !errors.Is(err, ErrNotFound) {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return s.o.Repository.InsertCheckout(ctx, Checkout{
		ID: id, InvoiceID: invoice.ID, TeamID: invoice.TeamID, Provider: m.Provider, Kind: Charged, MethodID: &m.ID,
		Attempt: attempt, Status: CheckoutCreating, AmountMinor: amount, Currency: invoice.Currency,
		ExpiresAt: at.Add(7 * 24 * time.Hour), CheckAt: at, CreatedAt: s.now(),
	})
}

// chargeRequest is what is asked of the provider for a charge.
func chargeRequest(c Checkout, m Method, invoiceNumber string) gateway.ChargeRequest {
	return gateway.ChargeRequest{
		Reference: c.ID.String(), AmountMinor: c.AmountMinor, Currency: c.Currency, CustomerID: m.CustomerID, CardID: m.CardID,
		Name: m.PayerName, Email: m.PayerEmail, Contact: m.Contact, Description: "Invoice " + invoiceNumber,
	}
}

// pursue takes a charge as far as it can go now: makes its order, asks for the money, and takes in what came of it.
// Money is asked for only while the order has no payment that may still succeed, and by one caller at a time, so
// neither two workers nor a cut connection charge anybody twice.
func (s *Service) pursue(ctx context.Context, id uuid.UUID) error {
	checkout, err := s.o.Repository.Checkout(ctx, id)
	if err != nil || !checkout.Status.waiting() {
		return err
	}
	provider, ok := s.recurring()
	if !ok || checkout.Provider != provider.Name() {
		return nil
	}
	method, err := s.o.Repository.Method(ctx, *checkout.MethodID)
	if err != nil {
		return err
	}
	later := func(after time.Duration, failed error) error {
		return errors.Join(failed, s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			now := s.now()
			c.CheckedAt, c.CheckAt = &now, now.Add(after)
			return nil
		}))
	}
	invoice, err := s.o.Repository.Invoice(ctx, checkout.InvoiceID)
	if err != nil {
		return err
	}
	// What has not been asked for is not asked for once it should not be.
	stale := func() (bool, error) {
		pending, err := s.o.Repository.PendingAmount(ctx, invoice.ID)
		if err != nil {
			return false, err
		}
		if method.Status == MethodActive && invoice.Outstanding()-pending >= checkout.AmountMinor {
			return false, nil
		}
		return true, s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			if c.Status.waiting() && c.AskedPaymentID == "" {
				c.Status, c.Note = CheckoutCancelled, "no longer to be charged"
			}
			return nil
		})
	}
	if checkout.LinkID == nil {
		if is, err := stale(); is || err != nil {
			return err
		}
		order, err := provider.CreateOrder(ctx, chargeRequest(checkout, method, number(invoice)))
		var refused gateway.Rejected
		if errors.As(err, &refused) {
			return s.chargeFailed(ctx, id, refused.Reason)
		}
		if err != nil {
			return later(retrySoon, err)
		}
		if err := s.change(context.WithoutCancel(ctx), id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			if c.Status == CheckoutCreating {
				c.LinkID, c.Status = &order, CheckoutOpen
				checkout = *c
			}
			return nil
		}); err != nil || checkout.LinkID == nil {
			return err
		}
	}
	payments, err := provider.OrderPayments(ctx, *checkout.LinkID)
	if err != nil {
		return later(retrySoon, err)
	}
	failure, trying := "", false
	for _, p := range payments {
		switch {
		case p.Captured:
			return s.take(ctx, id, p.Money)
		case p.Failed:
			failure = p.Reason
		default:
			trying = true
		}
	}
	switch {
	case trying:
		return later(chargeCheck, nil)
	case len(payments) > 0:
		return s.chargeFailed(ctx, id, failure)
	case checkout.AskedPaymentID != "" && checkout.AskedPaymentID != asking:
		// Asked a moment ago, and not listed yet.
		return later(chargeCheck, nil)
	}
	if checkout.AskedPaymentID == "" {
		if is, err := stale(); is || err != nil {
			return err
		}
	}
	claimed, err := s.claim(ctx, id)
	if err != nil || !claimed {
		return err
	}
	payment, err := provider.Charge(ctx, *checkout.LinkID, chargeRequest(checkout, method, number(invoice)))
	var refused gateway.Rejected
	if errors.As(err, &refused) {
		return s.chargeFailed(ctx, id, refused.Reason)
	}
	if err != nil {
		// Whether the money was asked for is not known. The claim stays, and the order is looked at again soon.
		return errors.Join(err, s.change(context.WithoutCancel(ctx), id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
			c.CheckAt = s.now().Add(retrySoon)
			return nil
		}))
	}
	return s.change(context.WithoutCancel(ctx), id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
		now := s.now()
		c.AskedPaymentID, c.CheckedAt, c.CheckAt = payment, &now, now.Add(chargeCheck)
		return nil
	})
}

// claim takes on asking for a charge's money, and reports whether the caller is the one to do it.
func (s *Service) claim(ctx context.Context, id uuid.UUID) (bool, error) {
	claimed := false
	err := s.change(ctx, id, func(_ context.Context, _ Team, _ Invoice, c *Checkout) error {
		now := s.now()
		free := c.AskedPaymentID == "" || (c.AskedPaymentID == asking && c.CheckedAt != nil && now.Sub(*c.CheckedAt) >= askAgain)
		if c.Status == CheckoutOpen && free {
			c.AskedPaymentID, c.CheckedAt, c.CheckAt, claimed = asking, &now, now.Add(retrySoon), true
			return nil
		}
		c.CheckAt = now.Add(retrySoon)
		return nil
	})
	return claimed, err
}

// chargeFailed gives up a charge, tells the team, and arranges another try while there are some left.
func (s *Service) chargeFailed(ctx context.Context, id uuid.UUID, why string) error {
	s.o.Logger.WarnContext(ctx, "an automatic charge failed", "checkout_id", id, "reason", why)
	var again *Checkout
	var held Invoice
	err := s.change(ctx, id, func(ctx context.Context, team Team, invoice Invoice, c *Checkout) error {
		if !c.Status.waiting() {
			return nil
		}
		c.Status, c.Note = CheckoutFailed, "the charge did not go through"
		if err := s.record(ctx, "billing.charge_failed", "checkout", id, c.TeamID, map[string]any{
			"invoice": number(invoice), "amountMinor": c.AmountMinor, "currency": c.Currency, "attempt": c.Attempt,
		}); err != nil {
			return err
		}
		if c.Attempt < chargeAttempts && invoice.Outstanding() > 0 {
			failed := *c
			again, held = &failed, invoice
		}
		return s.tell(ctx, team, NewsAutopayFailed, invoicePath(invoice), map[string]string{
			"Number": number(invoice), "Amount": Format(c.AmountMinor, c.Currency),
		})
	})
	if err != nil || again == nil {
		return err
	}
	// Once the failure is saved, the invoice is free for another.
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if _, _, err := s.held(ctx, held.ID); err != nil {
			return err
		}
		method, err := s.o.Repository.Method(ctx, *again.MethodID)
		if err != nil || method.Status != MethodActive {
			return err
		}
		return s.insertCharge(ctx, held, method, again.AmountMinor, again.Attempt+1, s.now().Add(chargeRetry))
	})
}

// mandateNews takes in a callback about a saved card, by asking the provider.
func (s *Service) mandateNews(ctx context.Context, event gateway.Event) error {
	provider, ok := s.recurring()
	if !ok {
		return nil
	}
	id, err := s.o.Repository.MethodBy(ctx, provider.Name(), event.MandateID, event.CardID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.lookAtMethod(ctx, id); err != nil {
		s.o.Logger.WarnContext(ctx, "could not ask about a saved card", "method_id", id, "error", err)
	}
	return nil
}

// chargeNews takes in a callback about an order, by asking the provider.
func (s *Service) chargeNews(ctx context.Context, orderID string) error {
	provider, ok := s.recurring()
	if !ok {
		return nil
	}
	checkout, err := s.o.Repository.CheckoutByLink(ctx, provider.Name(), orderID)
	if errors.Is(err, ErrNotFound) || (err == nil && checkout.Kind != Charged) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.pursue(ctx, checkout.ID); err != nil {
		s.o.Logger.WarnContext(ctx, "could not ask about a charge", "checkout_id", checkout.ID, "error", err)
	}
	return nil
}
