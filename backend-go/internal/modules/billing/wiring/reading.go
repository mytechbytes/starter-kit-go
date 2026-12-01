package wiring

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/admin"
	"starterkit/internal/modules/billing"
	billingpg "starterkit/internal/modules/billing/postgres"
	"starterkit/internal/platform/database"
)

type totalsResponse struct {
	Currency      string `json:"currency"`
	ReceivedMinor int64  `json:"receivedMinor"`
	AwaitedMinor  int64  `json:"awaitedMinor"`
	RefundedMinor int64  `json:"refundedMinor"`
}

// figures is billing's part of the dashboard: the money, for those who may see payments, while billing is on.
func figures(db *database.DB, on func(context.Context) (bool, error)) []admin.Figure {
	reading := billingpg.Reading{DB: db}
	return []admin.Figure{{Key: "payments", Needs: billing.ReadAllPayments, Read: func(ctx context.Context) (any, error) {
		if enabled, err := on(ctx); err != nil || !enabled {
			return nil, err
		}
		totals, err := reading.Totals(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]totalsResponse, len(totals))
		for i, t := range totals {
			out[i] = totalsResponse(t)
		}
		return out, nil
	}}}
}

type invoiceResponse struct {
	ID         uuid.UUID `json:"id"`
	Number     *string   `json:"number"`
	TeamID     uuid.UUID `json:"teamId"`
	TeamName   string    `json:"teamName"`
	Status     string    `json:"status"`
	TotalMinor int64     `json:"totalMinor"`
	Currency   string    `json:"currency"`
	// Administration says the invoice is opened in administration, and not as one's own team's.
	Administration bool `json:"administration"`
}

func listed(found []billing.FoundInvoice, err error, administration bool) ([]any, error) {
	if err != nil {
		return nil, err
	}
	out := make([]any, len(found))
	for i, v := range found {
		out[i] = invoiceResponse{
			ID: v.ID, Number: v.Number, TeamID: v.TeamID, TeamName: v.TeamName, Status: v.Status, TotalMinor: v.TotalMinor,
			Currency: v.Currency, Administration: administration,
		}
	}
	return out, nil
}

// searches is what billing lets be searched for.
func searches(db *database.DB, on func(context.Context) (bool, error)) []module.Search {
	reading := billingpg.Reading{DB: db}
	return []module.Search{{
		Key: "invoices", All: billing.ReadAllInvoices, InTeam: billing.ReadInvoices, On: on,
		Everywhere: func(ctx context.Context, words string, most int) ([]any, error) {
			found, err := reading.Invoices(ctx, words, most)
			return listed(found, err, true)
		},
		Among: func(ctx context.Context, words string, teams []uuid.UUID, most int) ([]any, error) {
			found, err := reading.IssuedAmong(ctx, words, teams, most)
			return listed(found, err, false)
		},
	}}
}
