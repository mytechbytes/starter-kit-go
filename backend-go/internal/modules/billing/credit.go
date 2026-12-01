// Credit notes. When a team moves to another plan in the middle of a period, what is left of the period it was billed
// for is taken back: first from what is still owed on that invoice, and the rest, which was paid, kept as credit that
// the team's next invoices use. Nothing about the old invoice is rewritten.

package billing

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// CreditNote takes back part of what an invoice asked.
type CreditNote struct {
	ID            uuid.UUID
	Number        string
	TeamID        uuid.UUID
	InvoiceID     uuid.UUID
	InvoiceNumber string
	Currency      string
	SubtotalMinor int64
	TaxLabel      string
	TaxRateBps    int
	TaxMinor      int64
	TotalMinor    int64
	// ForgivenMinor is no longer owed on its invoice; BalanceMinor became credit, of which UsedMinor has been used.
	ForgivenMinor int64
	BalanceMinor  int64
	UsedMinor     int64
	Reason        string
	IssuedAt      time.Time
	BilledTo      Party
	BilledFrom    Party
	TaxLines      []TaxLine
	PlaceOfSupply string
	TaxCode       string
}

// Remaining is the credit still to be used.
func (n CreditNote) Remaining() int64 { return n.BalanceMinor - n.UsedMinor }

// Application is credit brought to an invoice from a credit note.
type Application struct {
	ID               uuid.UUID
	CreditNoteID     uuid.UUID
	CreditNoteNumber string
	InvoiceID        uuid.UUID
	TeamID           uuid.UUID
	AmountMinor      int64
}

// Credit is what a team has to use, in one currency.
type Credit struct {
	Currency    string
	AmountMinor int64
}

// share is amount × part ÷ whole, to the nearest smallest unit, halves up. whole must be above zero.
func share(amount, part, whole int64) int64 {
	n := new(big.Int).Mul(big.NewInt(amount), big.NewInt(part))
	n.Mul(n, big.NewInt(2)).Add(n, big.NewInt(whole))
	return n.Div(n, big.NewInt(2*whole)).Int64()
}

// days counts the days from one date to a later one.
func days(from, to time.Time) int64 { return int64(to.Sub(from).Hours() / 24) }

// creditUnused takes back what is left, from the day given, of the period a subscription was billed for. It runs in the
// transaction that replaces the subscription, with the team held.
func (s *Service) creditUnused(ctx context.Context, team Team, sub Subscription, from time.Time) error {
	if sub.PeriodEnd == nil || sub.InTrial(from) {
		return nil
	}
	if from.Before(sub.PeriodStart) {
		from = sub.PeriodStart
	}
	unused, whole := days(from, *sub.PeriodEnd), days(sub.PeriodStart, *sub.PeriodEnd)
	if unused <= 0 || whole <= 0 {
		return nil
	}
	found, err := s.o.Repository.PeriodInvoice(ctx, sub.ID, sub.PeriodStart)
	if errors.Is(err, ErrNotFound) {
		return nil // a free plan, or an invoice since cancelled: nothing was asked
	}
	if err != nil {
		return err
	}
	if _, err := s.o.Repository.LockInvoice(ctx, found); err != nil {
		return err
	}
	invoice, err := s.o.Repository.Invoice(ctx, found)
	if err != nil {
		return err
	}
	awaited, err := s.o.Repository.PendingAmount(ctx, invoice.ID)
	if err != nil {
		return err
	}
	returning, err := s.o.Repository.AwaitedRefunds(ctx, invoice.ID)
	if err != nil {
		return err
	}
	noted, err := s.o.Repository.NotedAgainst(ctx, invoice.ID)
	if err != nil {
		return err
	}
	// What can be taken: what is owed and not awaited, and what was paid and is still held.
	open := max(invoice.Outstanding()-awaited, 0)
	held := max(invoice.PaidMinor-invoice.RefundedMinor-invoice.ConvertedMinor-returning, 0)
	value := min(share(invoice.TotalMinor, unused, whole), open+held, invoice.TotalMinor-noted)
	if value <= 0 {
		return nil
	}
	forgiven := min(value, open)
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	today := s.today()
	next, err := s.o.Repository.NextCreditNoteNumber(ctx, today.Year())
	if err != nil {
		return err
	}
	tax := share(invoice.TaxMinor, value, invoice.TotalMinor)
	note := CreditNote{
		Number: fmt.Sprintf("CN-%d-%06d", today.Year(), next), TeamID: invoice.TeamID, InvoiceID: invoice.ID,
		InvoiceNumber: number(invoice), Currency: invoice.Currency, SubtotalMinor: value - tax, TaxLabel: invoice.TaxLabel,
		TaxRateBps: invoice.TaxRateBps, TaxMinor: tax, TotalMinor: value, ForgivenMinor: forgiven, BalanceMinor: value - forgiven,
		Reason:   sub.PlanName + " plan not used from " + day(from) + " to " + day(sub.PeriodEnd.AddDate(0, 0, -1)),
		IssuedAt: s.now(), BilledTo: invoice.BilledTo, BilledFrom: invoice.BilledFrom,
	}
	note.TaxLines, note.PlaceOfSupply, note.TaxCode = shareLines(invoice.TaxLines, tax, invoice.TaxMinor), invoice.PlaceOfSupply, invoice.TaxCode
	if note.BilledFrom.Name == "" {
		note.BilledFrom = settings.Seller
	}
	if note.ID, err = uuid.NewV7(); err != nil {
		return err
	}
	if err := s.o.Repository.InsertCreditNote(ctx, note, actorIfAny(ctx)); err != nil {
		return err
	}
	invoice.CreditedMinor += forgiven
	invoice.ConvertedMinor += note.BalanceMinor
	if err := s.settle(ctx, invoice); err != nil {
		return err
	}
	if err := s.record(ctx, "billing.credit_note_issued", "credit_note", note.ID, note.TeamID, map[string]any{
		"number": note.Number, "invoice": note.InvoiceNumber, "totalMinor": value, "currency": note.Currency,
	}); err != nil {
		return err
	}
	return s.tell(ctx, team, NewsCreditNoteIssued, invoicePath(invoice), map[string]string{
		"Number": note.Number, "Invoice": note.InvoiceNumber, "Amount": Format(value, note.Currency),
	})
}

// useCredit brings a team's credit, oldest first, to an invoice just issued, and returns the invoice as it then stands.
func (s *Service) useCredit(ctx context.Context, invoice Invoice) (Invoice, error) {
	if invoice.Outstanding() == 0 {
		return invoice, nil
	}
	notes, err := s.o.Repository.NotesWithCredit(ctx, invoice.TeamID, invoice.Currency)
	if err != nil {
		return invoice, err
	}
	for _, note := range notes {
		amount := min(note.Remaining(), invoice.Outstanding())
		if amount <= 0 {
			continue
		}
		id, err := uuid.NewV7()
		if err != nil {
			return invoice, err
		}
		if err := s.o.Repository.InsertApplication(ctx, Application{
			ID: id, CreditNoteID: note.ID, InvoiceID: invoice.ID, TeamID: invoice.TeamID, AmountMinor: amount,
		}); err != nil {
			return invoice, err
		}
		invoice.CreditedMinor += amount
		if err := s.record(ctx, "billing.credit_applied", "invoice", invoice.ID, invoice.TeamID, map[string]any{
			"invoice": number(invoice), "creditNote": note.Number, "amountMinor": amount, "currency": invoice.Currency,
		}); err != nil {
			return invoice, err
		}
		invoice.Status = StandingOf(invoice.TotalMinor, invoice.PaidMinor, invoice.RefundedMinor, invoice.CreditedMinor)
		if invoice.Outstanding() == 0 {
			break
		}
	}
	return invoice, s.settle(ctx, invoice)
}

// CreditNotes returns those made against an invoice.
func (s *Service) CreditNotes(ctx context.Context, invoiceID uuid.UUID) ([]CreditNote, error) {
	return s.o.Repository.CreditNotes(ctx, invoiceID)
}

// Applications returns the credit brought to an invoice.
func (s *Service) Applications(ctx context.Context, invoiceID uuid.UUID) ([]Application, error) {
	return s.o.Repository.Applications(ctx, invoiceID)
}

// CreditNote returns one. With a team given, another team's is not found.
func (s *Service) CreditNote(ctx context.Context, teamID *uuid.UUID, id uuid.UUID) (CreditNote, error) {
	note, err := s.o.Repository.CreditNote(ctx, id)
	if err == nil && teamID != nil && note.TeamID != *teamID {
		return CreditNote{}, httpx.NotFound()
	}
	return note, missing(err)
}

// Credits sums what a team has to use, by currency.
func (s *Service) Credits(ctx context.Context, teamID uuid.UUID) ([]Credit, error) {
	return s.o.Repository.Credits(ctx, teamID)
}
