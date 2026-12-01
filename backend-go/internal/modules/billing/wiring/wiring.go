// Package wiring makes billing a module of the application.
package wiring

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/billing"
	"starterkit/internal/modules/billing/gateway"
	"starterkit/internal/modules/billing/gateway/razorpay"
	billingpg "starterkit/internal/modules/billing/postgres"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/users"
	"starterkit/internal/shared/programs"
)

const (
	// How often the worker bills what has fallen due.
	billEvery = 15 * time.Minute
	// How often it looks after payments being made online.
	paymentsEvery = time.Minute
	// How many plans a feature flag is offered to choose from.
	mostPlans = 200
)

// Module is billing: plans, invoices and payments.
func Module() module.Module {
	return module.Module{
		Name:       "billing",
		Migrations: billing.Migrations(),
		Words:      billing.Translations(),
		OpenAPI:    billing.OpenAPI,
		Group:      "Billing",
		Activity: map[string]string{
			"billing.settings_changed":         "changed billing settings",
			"billing.coupon_created":           "added a coupon",
			"billing.coupon_updated":           "changed a coupon",
			"billing.credit_note_issued":       "issued a credit note",
			"billing.credit_applied":           "used credit on an invoice",
			"billing.details_updated":          "changed billing details",
			"billing.autopay_started":          "began setting up automatic payment",
			"billing.autopay_on":               "turned on automatic payment",
			"billing.autopay_removed":          "stopped automatic payment",
			"billing.autopay_failed":           "found a saved card unusable",
			"billing.charge_failed":            "could not charge a saved card",
			"billing.plan_created":             "added a plan",
			"billing.plan_updated":             "changed a plan",
			"billing.subscription_started":     "put a team on a plan",
			"billing.subscription_cancelled":   "ended a team's plan",
			"billing.invoice_created":          "drafted an invoice",
			"billing.invoice_updated":          "changed a draft invoice",
			"billing.invoice_issued":           "issued an invoice",
			"billing.invoice_cancelled":        "cancelled an invoice",
			"billing.payment_recorded":         "recorded a payment",
			"billing.payment_received":         "marked a payment as received",
			"billing.payment_failed":           "marked a payment as failed",
			"billing.payment_cancelled":        "cancelled a record of payment",
			"billing.payment_refunded":         "recorded a refund",
			"billing.checkout_started":         "started an online payment",
			"billing.payment_unapplied":        "set aside money that fits no invoice",
			"billing.payment_return_requested": "asked to give money back",
			"billing.payment_returned":         "gave money back",
			"billing.refund_requested":         "asked for a refund",
			"billing.refund_failed":            "found that a refund failed",
		},
		Flags: []features.Definition{{
			Key: billing.Flag, Name: "Billing",
			Description: "Plans, invoices and payments, for teams and administrators. While off, nothing new is billed.",
		}},
		Programs:        opened,
		AuditCategories: []string{string(billing.Category)},
		TargetNames: map[string]string{
			"plan":    "SELECT name FROM plans WHERE id = a.target_id",
			"invoice": "SELECT number FROM invoices WHERE id = a.target_id",
		},
		TeamPlan: `SELECT pl.name FROM subscriptions s JOIN plans pl ON pl.id = s.plan_id
			WHERE s.team_id = t.id AND s.status = 'active'`,
		Make: build,
	}
}

// opened is what programs may be told of billing, and may read.
var opened = programs.Offered{
	Events: []programs.Event{
		{Name: "billing.subscription_started", Needs: string(billing.ReadSubscription)},
		{Name: "billing.subscription_cancelled", Needs: string(billing.ReadSubscription)},
		{Name: "billing.invoice_issued", Needs: string(billing.ReadInvoices)},
		{Name: "billing.invoice_cancelled", Needs: string(billing.ReadInvoices)},
		{Name: "billing.payment_recorded", Needs: string(billing.ReadPayments)},
		{Name: "billing.payment_received", Needs: string(billing.ReadPayments)},
		{Name: "billing.payment_failed", Needs: string(billing.ReadPayments)},
		{Name: "billing.payment_refunded", Needs: string(billing.ReadPayments)},
		{Name: "billing.payment_cancelled", Needs: string(billing.ReadPayments)},
	},
	Details: []string{
		"number", "invoice", "totalMinor", "amountMinor", "priceMinor", "currency", "status", "plan", "refunds",
	},
	Permissions: []string{string(billing.ReadSubscription), string(billing.ReadInvoices), string(billing.ReadPayments)},
	Addresses: []string{
		"GET /api/v1/teams/{teamId}/billing",
		"GET /api/v1/teams/{teamId}/billing/invoices",
		"GET /api/v1/teams/{teamId}/billing/invoices/{invoiceId}",
		"GET /api/v1/teams/{teamId}/billing/invoices/{invoiceId}/pdf",
		"GET /api/v1/teams/{teamId}/billing/payments",
	},
}

func build(core module.Core) (module.Parts, error) {
	// Money is taken online only where an account is set up.
	var online gateway.Gateway
	account := core.Config.Razorpay
	if account != nil {
		online = razorpay.New(razorpay.Options{URL: account.URL, KeyID: account.KeyID, KeySecret: account.KeySecret, Secret: account.WebhookSecret})
	}
	store := billingpg.NewRepository(core.DB)
	service := billing.NewService(billing.Options{
		Counts: counts{core.Usage},
		TX:     core.DB, Repository: store, Notices: core.Notifier, Readers: core.Authorizer, Workspace: core.Workspace,
		Auditor: core.Audit, Features: core.Features, Gateway: online, Payers: payers{core.Users},
		AppOrigin: core.Config.AppOrigin, Autopay: account != nil && account.Recurring, Logger: core.Logger,
	})
	handler := func(with module.Routing) billing.Handler {
		return billing.Handler{
			Service: service, Responder: with.Responder, Guard: with.Guard, AppOrigin: core.Config.AppOrigin,
			Languages: core.Readers,
		}
	}
	on := func(ctx context.Context) (bool, error) { return core.Features.Enabled(ctx, billing.Flag) }
	return module.Parts{
		// A payment provider's news of money is taken in whether or not billing is switched on.
		CrossSite: func(r chi.Router, with module.Routing) { handler(with).PublicRoutes(r) },
		Routes: func(r chi.Router, with module.Routing) {
			r.Group(func(r chi.Router) {
				r.Use(with.WhileOn(billing.Flag))
				handler(with).Routes(r, auth.RequireSignedIn(with.Responder))
			})
		},
		Jobs: []module.Job{
			{Name: "billing", Failure: "billing run failed", Every: billEvery, Run: service.Run},
			{Name: "payments", Failure: "could not look after online payments", Every: paymentsEvery, Run: service.Reconcile},
		},
		Plans:    Keeper{service},
		Figures:  figures(core.DB, on),
		Searches: searches(core.DB, on),
		Sample:   sample(service),
	}, nil
}

// Keeper is billing as the keeper of plans.
type Keeper struct{ *billing.Service }

// Choices implements features.TeamPlans: every plan by name.
func (k Keeper) Choices(ctx context.Context) ([]features.Choice, error) {
	plans, err := k.Plans(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(plans, func(a, b billing.Plan) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID.String(), b.ID.String()))
	})
	out := []features.Choice{}
	for _, p := range plans[:min(len(plans), mostPlans)] {
		out = append(out, features.Choice{ID: p.ID, Name: p.Name})
	}
	return out, nil
}

// counts says how much a team has of what its plan can limit.
type counts struct {
	usage func(context.Context, uuid.UUID) (module.Usage, error)
}

// Count implements billing.Counts.
func (c counts) Count(ctx context.Context, teamID uuid.UUID) (map[string]int, error) {
	has, err := c.usage(ctx, teamID)
	if err != nil {
		return nil, err
	}
	// What no module keeps, a team has none of.
	out := map[string]int{
		billing.LimitMembers: has.Seats, billing.LimitAPIKeys: 0, billing.LimitWebhooks: 0,
		billing.LimitRoles: has.OwnRoles, billing.LimitStorage: billing.Megabytes(has.Bytes),
	}
	for what, count := range has.Counts {
		out[what] = count
	}
	return out, nil
}

// payers names whoever pays, for the payment provider's receipt.
type payers struct{ users *users.Service }

// Payer implements billing.Payers.
func (p payers) Payer(ctx context.Context, userID uuid.UUID) (string, string, error) {
	account, err := p.users.Get(ctx, userID)
	if errors.Is(err, users.ErrNotFound) {
		return "", "", nil
	}
	if err != nil || account.Email == nil {
		return account.DisplayName, "", err
	}
	return account.DisplayName, *account.Email, nil
}
