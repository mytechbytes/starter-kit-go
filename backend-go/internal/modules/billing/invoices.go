package billing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/platform/httpx"
)

// Limits on an invoice.
const (
	maxItems    = 100
	maxQuantity = 100_000
)

// DraftInput is an invoice as someone writes it.
type DraftInput struct {
	Currency string
	Items    []Item
	// TaxRateBps and TaxLabel, if nil, are the installation's.
	TaxRateBps *int
	TaxLabel   *string
	// DueOn, if nil, is set when the invoice is issued.
	DueOn *time.Time
	Notes string
}

// compose checks what was written and adds it up.
func (s *Service) compose(ctx context.Context, in DraftInput) (Invoice, []Item, error) {
	problems := map[string]string{}
	if _, ok := CurrencyOf(in.Currency); !ok {
		problems["currency"] = "Choose a currency from the list."
	}
	if len(in.Items) == 0 || len(in.Items) > maxItems {
		problems["items"] = fmt.Sprintf("Add from 1 to %d lines.", maxItems)
	}
	var subtotal int64
	items := make([]Item, 0, len(in.Items))
	for i, item := range in.Items {
		at := func(field string) string { return fmt.Sprintf("items.%d.%s", i, field) }
		item.Description = strings.TrimSpace(item.Description)
		if n := len([]rune(item.Description)); n == 0 || n > 200 {
			problems[at("description")] = "Describe the line in at most 200 characters."
		}
		if item.Quantity < 1 || item.Quantity > maxQuantity {
			problems[at("quantity")] = "Enter a whole number from 1 to 100,000."
		}
		if item.UnitMinor < 0 || item.UnitMinor > MaxAmount {
			problems[at("unitAmountMinor")] = "Enter a price of zero or more."
		} else if item.Quantity >= 1 && item.UnitMinor > MaxAmount/int64(item.Quantity) {
			// Divided rather than multiplied, so that nothing can overflow on the way.
			problems[at("unitAmountMinor")] = "This line comes to more than can be billed."
		} else {
			item.AmountMinor = int64(item.Quantity) * item.UnitMinor
			subtotal += item.AmountMinor // at most maxItems times MaxAmount
		}
		items = append(items, item)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return Invoice{}, nil, err
	}
	label, rate := settings.Tax.Label, settings.Tax.RateBps
	if in.TaxLabel != nil {
		label = strings.TrimSpace(*in.TaxLabel)
	}
	if in.TaxRateBps != nil {
		rate = *in.TaxRateBps
	}
	if len([]rune(label)) > 30 {
		problems["taxLabel"] = "Use at most 30 characters."
	}
	if rate < 0 || rate > 10_000 {
		problems["taxRateBps"] = "Choose a rate from 0 to 100 percent."
	}
	notes, ok := trimmed(in.Notes, 1000)
	if !ok {
		problems["notes"] = "Use at most 1,000 characters."
	}
	if in.DueOn != nil && (in.DueOn.Before(s.today()) || in.DueOn.After(s.today().AddDate(2, 0, 0))) {
		problems["dueOn"] = "Choose a day from today, within two years."
	}
	invoice := Invoice{
		Currency: in.Currency, SubtotalMinor: subtotal, TaxLabel: label, TaxRateBps: rate, DueOn: in.DueOn, Notes: notes,
	}
	if len(problems) == 0 && subtotal+Tax(subtotal, rate) > MaxAmount {
		problems["items"] = "The total is more than can be billed."
	}
	if len(problems) > 0 {
		return Invoice{}, nil, httpx.Invalid(problems)
	}
	return invoice, items, nil
}

// taxed puts the tax on a draft, as it would be were it issued now.
func (s *Service) taxed(ctx context.Context, invoice *Invoice) error {
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	details, err := s.Details(ctx, invoice.TeamID)
	if err != nil {
		return err
	}
	assess(settings, details, invoice, false)
	return nil
}

// CreateDraft writes an invoice to a team. Nobody is asked for anything until it is issued.
func (s *Service) CreateDraft(ctx context.Context, teamID uuid.UUID, in DraftInput) (uuid.UUID, error) {
	who, err := actor(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	invoice, items, err := s.compose(ctx, in)
	if err != nil {
		return uuid.Nil, err
	}
	if invoice.ID, err = uuid.NewV7(); err != nil {
		return uuid.Nil, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.LockTeam(ctx, teamID)
		switch {
		case errors.Is(err, ErrNotFound) || (err == nil && team.Deleted):
			return httpx.InvalidField("teamId", "Choose a team.")
		case err != nil:
			return err
		}
		invoice.TeamID = teamID
		if err := s.taxed(ctx, &invoice); err != nil {
			return err
		}
		if err := s.o.Repository.InsertDraft(ctx, invoice, items, &who); err != nil {
			return err
		}
		return s.record(ctx, "billing.invoice_created", "invoice", invoice.ID, teamID,
			map[string]any{"totalMinor": invoice.TotalMinor, "currency": invoice.Currency})
	})
	return invoice.ID, err
}

// held locks an invoice's team and then the invoice: always in that order, so that two changes cannot wait for each
// other.
func (s *Service) held(ctx context.Context, invoiceID uuid.UUID) (Team, Invoice, error) {
	found, err := s.o.Repository.Invoice(ctx, invoiceID)
	if err != nil {
		return Team{}, Invoice{}, missing(err)
	}
	team, err := s.o.Repository.LockTeam(ctx, found.TeamID)
	if err != nil {
		return Team{}, Invoice{}, err
	}
	invoice, err := s.o.Repository.LockInvoice(ctx, invoiceID)
	return team, invoice, missing(err)
}

// UpdateDraft rewrites a draft. An issued invoice cannot be changed: cancel it and write another.
func (s *Service) UpdateDraft(ctx context.Context, invoiceID uuid.UUID, in DraftInput) error {
	invoice, items, err := s.compose(ctx, in)
	if err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		_, current, err := s.held(ctx, invoiceID)
		if err != nil {
			return err
		}
		if current.Status != Draft {
			return httpx.Conflict("Only a draft can be changed. Cancel this invoice and write another.")
		}
		invoice.ID, invoice.TeamID = invoiceID, current.TeamID
		if err := s.taxed(ctx, &invoice); err != nil {
			return err
		}
		if err := s.o.Repository.UpdateDraft(ctx, invoice, items); err != nil {
			return err
		}
		return s.record(ctx, "billing.invoice_updated", "invoice", invoiceID, current.TeamID,
			map[string]any{"totalMinor": invoice.TotalMinor, "currency": invoice.Currency})
	})
}

// Issue numbers a draft and sends it to the team. From then on it asks what it asks.
func (s *Service) Issue(ctx context.Context, invoiceID uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, current, err := s.held(ctx, invoiceID)
		if err != nil {
			return err
		}
		switch {
		case current.Status != Draft:
			return httpx.Conflict("This invoice has been issued or cancelled already.")
		case team.Deleted:
			return httpx.Conflict("The team has been deleted.")
		case current.TotalMinor == 0:
			return httpx.Conflict("An invoice for nothing cannot be issued.")
		}
		invoice, err := s.o.Repository.Invoice(ctx, invoiceID)
		if err != nil {
			return err
		}
		settings, err := s.Settings(ctx)
		if err != nil {
			return err
		}
		return s.issue(ctx, team, invoice, settings)
	})
}

// issue fixes a held draft: its number, day, due day and both parties.
func (s *Service) issue(ctx context.Context, team Team, invoice Invoice, settings Settings) error {
	today := s.today()
	number, err := s.o.Repository.NextInvoiceNumber(ctx, today.Year())
	if err != nil {
		return err
	}
	written := fmt.Sprintf("INV-%d-%06d", today.Year(), number)
	issued := s.o.Now().UTC()
	// A day chosen for a draft that has since passed gives way to the usual.
	if invoice.DueOn == nil || invoice.DueOn.Before(today) {
		due := today.AddDate(0, 0, settings.DueDays)
		invoice.DueOn = &due
	}
	seller := settings.Seller
	if seller.Name == "" {
		if seller.Name, err = s.o.Workspace.WorkspaceName(ctx); err != nil {
			return err
		}
	}
	invoice.Number, invoice.IssuedAt = &written, &issued
	invoice.Status = StandingOf(invoice.TotalMinor, 0, 0, 0)
	details, err := s.Details(ctx, team.ID)
	if err != nil {
		return err
	}
	invoice.BilledTo = Party{
		Name: blank(details.LegalName, team.Name), Contact: team.OwnerName, Email: team.OwnerEmail, Address: details.Address,
		TaxID: details.TaxID, Country: details.Country, State: details.State,
	}
	invoice.BilledFrom = seller
	// GST is worked out for the day of issue, from where the parties are then. A single rate stays as the draft has it.
	if settings.Tax.Mode == TaxGST {
		assess(settings, details, &invoice, true)
	}
	if err := s.o.Repository.Issue(ctx, invoice); err != nil {
		return err
	}
	if err := s.record(ctx, "billing.invoice_issued", "invoice", invoice.ID, team.ID,
		map[string]any{"number": written, "totalMinor": invoice.TotalMinor, "currency": invoice.Currency}); err != nil {
		return err
	}
	if invoice, err = s.useCredit(ctx, invoice); err != nil {
		return err
	}
	if err := s.queueCharge(ctx, team, invoice); err != nil {
		return err
	}
	// What is asked for now, after any credit.
	return s.tell(ctx, team, NewsInvoiceIssued, invoicePath(invoice), map[string]string{
		"Number": written, "Amount": Format(invoice.TotalMinor-invoice.CreditedMinor, invoice.Currency),
		"Due": notifications.On(*invoice.DueOn),
	})
}

// CancelInvoice withdraws an invoice nothing is held against: money received must first be refunded, or the record of
// it cancelled.
func (s *Service) CancelInvoice(ctx context.Context, invoiceID uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, err := s.held(ctx, invoiceID)
		if err != nil {
			return err
		}
		if invoice.Status == Void {
			return httpx.Conflict("This invoice is cancelled already.")
		}
		pending, err := s.o.Repository.PendingAmount(ctx, invoiceID)
		if err != nil {
			return err
		}
		if invoice.PaidMinor != invoice.RefundedMinor || pending > 0 {
			return httpx.Conflict("Money is held or awaited against this invoice. Refund or cancel its payments first.")
		}
		noted, err := s.o.Repository.NotedAgainst(ctx, invoiceID)
		if err != nil {
			return err
		}
		if noted > 0 {
			return httpx.Conflict("A credit note was made against this invoice, so it stays.")
		}
		// Credit brought to it goes back to the team.
		if invoice.CreditedMinor > 0 {
			if err := s.o.Repository.ReleaseCredit(ctx, invoiceID); err != nil {
				return err
			}
			invoice.CreditedMinor = 0
			if err := s.settle(ctx, invoice); err != nil {
				return err
			}
		}
		if err := s.o.Repository.CancelInvoice(ctx, invoiceID); err != nil {
			return err
		}
		if err := s.record(ctx, "billing.invoice_cancelled", "invoice", invoiceID, invoice.TeamID, nil); err != nil {
			return err
		}
		if invoice.Number == nil || team.Deleted {
			return nil
		}
		return s.tell(ctx, team, NewsInvoiceCancelled, invoicePath(invoice), map[string]string{"Number": *invoice.Number})
	})
}

// Detail is an invoice with its lines.
type Detail struct {
	Invoice
	Items []Item
}

// Invoice returns an invoice, whichever team's it is: for administrators.
func (s *Service) Invoice(ctx context.Context, id uuid.UUID) (Detail, error) {
	invoice, err := s.o.Repository.Invoice(ctx, id)
	if err != nil {
		return Detail{}, missing(err)
	}
	items, err := s.o.Repository.Items(ctx, id)
	return Detail{Invoice: invoice, Items: items}, err
}

// TeamInvoice returns an issued invoice of one team. Another team's, and a draft, are not found.
func (s *Service) TeamInvoice(ctx context.Context, teamID, id uuid.UUID) (Detail, error) {
	detail, err := s.Invoice(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	if detail.TeamID != teamID || detail.Number == nil {
		return Detail{}, httpx.NotFound()
	}
	return detail, nil
}

// Invoices lists invoices.
func (s *Service) Invoices(ctx context.Context, query ListQuery) ([]Invoice, int, error) {
	query.Today = s.today()
	return s.o.Repository.Invoices(ctx, query)
}

// Balances sums what is owed and what came in over the last thirty days, or since a day, by currency.
func (s *Service) Balances(ctx context.Context, teamID *uuid.UUID, since time.Time) ([]Balance, error) {
	return s.o.Repository.Balances(ctx, teamID, s.today(), since)
}
