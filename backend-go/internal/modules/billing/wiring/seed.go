package wiring

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/billing"
)

// SamplePlans are the plans made for trying the application.
var SamplePlans = []billing.PlanInput{
	{Code: "free", Name: "Free", Description: "For trying things out.", Currency: "USD", Interval: billing.Monthly, Active: true,
		Limits: billing.Limits{billing.LimitMembers: 5}},
	{Code: "team", Name: "Team", Description: "For a team at work.", PriceMinor: 4900, Currency: "USD", Interval: billing.Monthly,
		Active: true, Features: []string{"Custom roles"}, Limits: billing.Limits{billing.LimitMembers: 25}},
	{Code: "business", Name: "Business", Description: "Paid by the year.", PriceMinor: 49900, Currency: "USD",
		Interval: billing.Yearly, Active: true, Features: []string{"Unlimited members", "Priority support"}},
}

// sample adds the sample plans that are missing and, if the first sample team has never had a plan, puts it on one
// with an invoice partly paid. It records as the first sample user and tells nobody.
func sample(running *billing.Service) func(context.Context, module.Sample) error {
	return func(ctx context.Context, on module.Sample) error {
		service := running.Silently()
		return on.DB.InTx(ctx, func(ctx context.Context) error {
			existing, err := service.Plans(ctx)
			if err != nil {
				return err
			}
			plans := map[string]uuid.UUID{}
			for _, p := range existing {
				plans[p.Code] = p.ID
			}
			for _, wanted := range SamplePlans {
				if _, ok := plans[wanted.Code]; ok {
					continue
				}
				if plans[wanted.Code], err = service.CreatePlan(ctx, wanted); err != nil {
					return fmt.Errorf("sample plan %s: %w", wanted.Code, err)
				}
			}
			_, had, err := service.Subscriptions(ctx, billing.ListQuery{TeamID: &on.Team, Sort: "createdAt", Limit: 1})
			if err != nil || had > 0 || !on.TeamInUse {
				return err
			}
			if _, err := service.Subscribe(ctx, on.Team, plans["team"], billing.NewSubscription{}); err != nil {
				return fmt.Errorf("sample subscription: %w", err)
			}
			invoices, _, err := service.Invoices(ctx, billing.ListQuery{TeamID: &on.Team, Status: "pending", Sort: "createdAt", Limit: 1})
			if err != nil || len(invoices) == 0 {
				return err
			}
			key, err := uuid.NewV7()
			if err != nil {
				return err
			}
			_, err = service.Record(ctx, invoices[0].ID, billing.NewPayment{
				AmountMinor: 2000, Currency: invoices[0].Currency, PaidOn: service.Today(), Reference: "SAMPLE-001", Key: key,
			})
			return err
		})
	}
}
