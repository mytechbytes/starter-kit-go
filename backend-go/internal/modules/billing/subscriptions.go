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

// backdate is how far before today a subscription may begin.
const backdate = 31

// billable returns a team, held, that may be billed anew.
func (s *Service) billable(ctx context.Context, teamID uuid.UUID) (Team, error) {
	team, err := s.o.Repository.LockTeam(ctx, teamID)
	switch {
	case errors.Is(err, ErrNotFound):
		return team, httpx.InvalidField("teamId", "Choose a team.")
	case err != nil:
		return team, err
	case team.Deleted:
		return team, httpx.InvalidField("teamId", "This team has been deleted.")
	case team.Archived:
		return team, httpx.InvalidField("teamId", "This team is archived.")
	}
	return team, nil
}

// NewSubscription says how a team is put on a plan.
type NewSubscription struct {
	// StartsOn, if nil, is today.
	StartsOn *time.Time
	// Coupon is the code of a discount to give, if any.
	Coupon string
	// WithoutTrial bills from the start a team that could have had the plan's free trial.
	WithoutTrial bool
}

// Subscribe puts a team on a plan, from today or a recent day, in place of any plan it is on. The first period is
// billed at once, unless the plan is free or begins with a free trial: a team on no plan, that has never had a trial,
// gets the plan's. What is left of a period billed for a plan replaced is credited.
func (s *Service) Subscribe(ctx context.Context, teamID, planID uuid.UUID, in NewSubscription) (uuid.UUID, error) {
	who, err := actor(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	start := s.today()
	if in.StartsOn != nil {
		start = *in.StartsOn
		if start.After(s.today()) || start.Before(s.today().AddDate(0, 0, -backdate)) {
			return uuid.Nil, httpx.InvalidField("startsOn", fmt.Sprintf("Choose today or one of the %d days before.", backdate))
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.billable(ctx, teamID)
		if err != nil {
			return err
		}
		plan, err := s.o.Repository.Plan(ctx, planID)
		if errors.Is(err, ErrNotFound) || (err == nil && !plan.Active) {
			return httpx.InvalidField("planId", "Choose a plan that is on offer.")
		}
		if err != nil {
			return err
		}
		running, err := s.o.Repository.RunningSubscription(ctx, teamID)
		replacing := err == nil
		switch {
		case err == nil && running.PlanID == planID:
			return httpx.Conflict("This team is on this plan already.")
		case err == nil:
			if _, err := s.o.Repository.CancelSubscription(ctx, running.ID); err != nil {
				return err
			}
			if err := s.record(ctx, "billing.subscription_cancelled", "subscription", running.ID, teamID,
				map[string]any{"replacedBy": id}); err != nil {
				return err
			}
		case !errors.Is(err, ErrNotFound):
			return err
		}
		subscription := Subscription{
			ID: id, TeamID: teamID, PlanID: planID, PlanName: plan.Name, Status: Running, PriceMinor: plan.PriceMinor,
			Currency: plan.Currency, Interval: plan.Interval, StartedOn: start, PeriodStart: start,
			PeriodEnd: periodEnd(plan.Interval, start, start),
		}
		if plan.TrialDays > 0 && !replacing && !in.WithoutTrial {
			had, err := s.o.Repository.HadTrial(ctx, teamID)
			if err != nil {
				return err
			}
			if !had {
				// The trial is the first period, free; what is paid for is counted from the day it ends.
				ends := start.AddDate(0, 0, plan.TrialDays)
				subscription.TrialEndsOn, subscription.StartedOn, subscription.PeriodEnd = &ends, ends, &ends
			}
		}
		if strings.TrimSpace(in.Coupon) != "" {
			if err := s.redeem(ctx, in.Coupon, plan, &subscription); err != nil {
				return err
			}
		}
		if replacing {
			// What is left of the period already billed becomes credit before the new plan is billed.
			if err := s.creditUnused(ctx, team, running, start); err != nil {
				return err
			}
		}
		if err := s.o.Repository.InsertSubscription(ctx, subscription, &who); err != nil {
			return err
		}
		if err := s.record(ctx, "billing.subscription_started", "subscription", id, teamID,
			map[string]any{"plan": plan.Code, "priceMinor": plan.PriceMinor, "currency": plan.Currency,
				"coupon": subscription.CouponCode, "trial": subscription.TrialEndsOn != nil}); err != nil {
			return err
		}
		price := Format(plan.PriceMinor, plan.Currency)
		if plan.Interval != Once {
			price += " a " + string(plan.Interval)
		}
		event, data := NewsSubscriptionStarted, map[string]string{"Plan": plan.Name, "Price": price}
		if subscription.TrialEndsOn != nil {
			event, data["Until"] = NewsTrialStarted, notifications.On(*subscription.TrialEndsOn)
		}
		if err := s.tell(ctx, team, event, billingPath(teamID), data); err != nil {
			return err
		}
		// A trial is not billed. One that began long enough ago to be over is moved on by the billing run.
		if subscription.TrialEndsOn != nil {
			return nil
		}
		return s.billPeriod(ctx, team, &subscription)
	})
	return id, err
}

// billPeriod issues the invoice for a subscription's current period, once, if it costs anything. A discount that
// lasts a number of invoices is used up by one.
func (s *Service) billPeriod(ctx context.Context, team Team, sub *Subscription) error {
	if sub.PriceMinor == 0 {
		return nil
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	description := sub.PlanName + " plan"
	if sub.PeriodEnd != nil {
		description += ", " + day(sub.PeriodStart) + " to " + day(sub.PeriodEnd.AddDate(0, 0, -1))
	}
	items := []Item{{Description: description, Quantity: 1, UnitMinor: sub.PriceMinor, AmountMinor: sub.PriceMinor}}
	invoice := Invoice{
		TeamID: team.ID, SubscriptionID: &sub.ID, PeriodStart: &sub.PeriodStart, PeriodEnd: sub.PeriodEnd, Currency: sub.Currency,
		SubtotalMinor: sub.PriceMinor, TaxLabel: settings.Tax.Label, TaxRateBps: settings.Tax.RateBps,
	}
	if invoice.DiscountMinor = discount(*sub); invoice.DiscountMinor > 0 {
		invoice.DiscountLabel = "Coupon " + sub.CouponCode
	}
	details, err := s.Details(ctx, team.ID)
	if err != nil {
		return err
	}
	assess(settings, details, &invoice, false)
	if invoice.ID, err = uuid.NewV7(); err != nil {
		return err
	}
	if err := s.o.Repository.InsertDraft(ctx, invoice, items, actorIfAny(ctx)); errors.Is(err, ErrPeriodBilled) {
		return nil
	} else if err != nil {
		return err
	}
	if invoice.DiscountMinor > 0 && sub.DiscountLeft != nil {
		left := *sub.DiscountLeft - 1
		if err := s.o.Repository.SetDiscountLeft(ctx, sub.ID, left); err != nil {
			return err
		}
		sub.DiscountLeft = &left
	}
	invoice.Status = Draft
	return s.issue(ctx, team, invoice, settings)
}

// CancelSubscription ends a team's plan now. Invoices already issued stay owed.
func (s *Service) CancelSubscription(ctx context.Context, id uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		sub, err := s.o.Repository.Subscription(ctx, id)
		if err != nil {
			return missing(err)
		}
		team, err := s.o.Repository.LockTeam(ctx, sub.TeamID)
		if err != nil {
			return err
		}
		return s.end(ctx, team, sub)
	})
}

// end cancels a running subscription of a team that is held.
func (s *Service) end(ctx context.Context, team Team, sub Subscription) error {
	was, err := s.o.Repository.CancelSubscription(ctx, sub.ID)
	if err != nil {
		return err
	}
	if !was {
		return httpx.Conflict("This subscription has ended already.")
	}
	if err := s.record(ctx, "billing.subscription_cancelled", "subscription", sub.ID, sub.TeamID, nil); err != nil {
		return err
	}
	return s.tell(ctx, team, NewsSubscriptionEnded, billingPath(sub.TeamID), map[string]string{"Plan": sub.PlanName})
}

// TeamEnded ends the plan of a team that is being archived or deleted, so that it is not billed for what nobody uses.
// It must run in the transaction that does so. Nobody is told: the team's own change is the news.
func (s *Service) TeamEnded(ctx context.Context, teamID uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		// A team that is ending pays nothing more by itself. The worker has the provider forget its card.
		if _, err := s.forget(ctx, teamID); err != nil {
			return err
		}
		sub, err := s.o.Repository.RunningSubscription(ctx, teamID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := s.o.Repository.CancelSubscription(ctx, sub.ID); err != nil {
			return err
		}
		return s.record(ctx, "billing.subscription_cancelled", "subscription", sub.ID, teamID, map[string]any{"teamEnded": true})
	})
}

// Subscriptions lists subscriptions across teams.
func (s *Service) Subscriptions(ctx context.Context, query ListQuery) ([]SubscriptionRow, int, error) {
	return s.o.Repository.Subscriptions(ctx, query)
}

// Customers lists teams to bill.
func (s *Service) Customers(ctx context.Context, query ListQuery) ([]Customer, int, error) {
	return s.o.Repository.Customers(ctx, query)
}

// Running returns the plan a team is on, or nil.
func (s *Service) Running(ctx context.Context, teamID uuid.UUID) (*Subscription, error) {
	sub, err := s.o.Repository.RunningSubscription(ctx, teamID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sub, nil
}
