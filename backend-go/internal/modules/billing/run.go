package billing

import (
	"context"
	"errors"
	"fmt"

	"starterkit/internal/modules/notifications"
)

// The most one run looks at, and the most periods it catches up for one subscription. A team is told its trial is
// ending trialNotice days ahead.
const (
	runBatch    = 500
	maxCaught   = 36
	trialNotice = 3
)

// Run does what falls due with time: it bills the periods that have begun and tells of invoices that are overdue. The
// worker runs it; running it again does nothing twice. A subscription or invoice that fails does not hold up the rest.
func (s *Service) Run(ctx context.Context) error {
	// While billing is switched off nothing new is billed or chased. What fell due is billed once it is on again.
	if s.o.Features != nil {
		on, err := s.o.Features.Enabled(ctx, Flag)
		if err != nil || !on {
			return err
		}
	}
	today := s.today()
	var failures []error
	due, err := s.o.Repository.DueSubscriptions(ctx, today, runBatch)
	if err != nil {
		return err
	}
	for _, d := range due {
		if err := s.renew(ctx, d); err != nil {
			failures = append(failures, fmt.Errorf("renew subscription %s: %w", d.ID, err))
		}
	}
	ending, err := s.o.Repository.TrialsEnding(ctx, today, today.AddDate(0, 0, trialNotice), runBatch)
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	for _, d := range ending {
		if err := s.remind(ctx, d); err != nil {
			failures = append(failures, fmt.Errorf("trial of subscription %s: %w", d.ID, err))
		}
	}
	overdue, err := s.o.Repository.OverdueUntold(ctx, today, runBatch)
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	for _, d := range overdue {
		if err := s.warn(ctx, d); err != nil {
			failures = append(failures, fmt.Errorf("overdue invoice %s: %w", d.ID, err))
		}
	}
	return errors.Join(failures...)
}

// renew moves a subscription on to the period that holds today, billing each period on the way.
func (s *Service) renew(ctx context.Context, d Due) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.LockTeam(ctx, d.TeamID)
		if err != nil || team.Deleted || team.Archived {
			return err
		}
		// Read again now that the team is held: another run, or a person, may have been first.
		sub, err := s.o.Repository.Subscription(ctx, d.ID)
		if err != nil {
			return err
		}
		for range maxCaught {
			if sub.Status != Running || sub.PeriodEnd == nil || sub.PeriodEnd.After(s.today()) {
				return nil
			}
			sub.PeriodStart = *sub.PeriodEnd
			sub.PeriodEnd = periodEnd(sub.Interval, sub.StartedOn, sub.PeriodStart)
			if err := s.o.Repository.SetPeriod(ctx, sub.ID, sub.PeriodStart, sub.PeriodEnd); err != nil {
				return err
			}
			if err := s.billPeriod(ctx, team, &sub); err != nil {
				return err
			}
		}
		return nil
	})
}

// remind tells a team, once, that its free trial ends soon.
func (s *Service) remind(ctx context.Context, d Due) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.LockTeam(ctx, d.TeamID)
		if err != nil {
			return err
		}
		first, err := s.o.Repository.MarkTrialTold(ctx, d.ID)
		if err != nil || !first {
			return err
		}
		sub, err := s.o.Repository.Subscription(ctx, d.ID)
		if err != nil || sub.TrialEndsOn == nil {
			return err
		}
		return s.tell(ctx, team, NewsTrialEnding, billingPath(d.TeamID), map[string]string{
			"Plan": sub.PlanName, "Price": Format(sub.PriceMinor-discount(sub), sub.Currency), "Until": notifications.On(*sub.TrialEndsOn),
		})
	})
}

// warn tells a team, once, that an invoice is past its day.
func (s *Service) warn(ctx context.Context, d Due) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, invoice, err := s.held(ctx, d.ID)
		if err != nil {
			return err
		}
		if !invoice.Overdue(s.today()) {
			return nil
		}
		first, err := s.o.Repository.MarkOverdueTold(ctx, d.ID)
		if err != nil || !first {
			return err
		}
		return s.tell(ctx, team, NewsInvoiceOverdue, invoicePath(invoice), map[string]string{
			"Number": *invoice.Number, "Amount": Format(invoice.Outstanding(), invoice.Currency), "Due": notifications.On(*invoice.DueOn),
		})
	})
}
