package billing

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

var planCode = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// PlanInput is a plan's form: the whole of it. The code is chosen once.
type PlanInput struct {
	Code        string
	Name        string
	Description string
	PriceMinor  int64
	Currency    string
	Interval    Interval
	Features    []string
	Limits      Limits
	TrialDays   int
	Active      bool
}

func checkPlan(in *PlanInput) map[string]string {
	problems := map[string]string{}
	var ok bool
	if in.Name, ok = trimmed(in.Name, 60); !ok || in.Name == "" {
		problems["name"] = "Enter a name of at most 60 characters."
	}
	if in.Description, ok = trimmed(in.Description, 500); !ok {
		problems["description"] = "Use at most 500 characters."
	}
	if in.PriceMinor < 0 || in.PriceMinor > MaxAmount {
		problems["priceMinor"] = "Enter a price of zero or more."
	}
	if _, ok := CurrencyOf(in.Currency); !ok {
		problems["currency"] = "Choose a currency from the list."
	}
	if !oneOf(in.Interval, Monthly, Yearly, Once) {
		problems["interval"] = "Choose how often it is paid for."
	}
	switch {
	case in.TrialDays < 0 || in.TrialDays > 365:
		problems["trialDays"] = "Choose from 0 to 365 days."
	case in.TrialDays > 0 && (in.PriceMinor == 0 || in.Interval == Once):
		problems["trialDays"] = "A trial is for a plan that is paid for again and again."
	}
	features := []string{}
	for _, f := range in.Features {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		if len([]rune(f)) > 100 {
			problems["features"] = "Use at most 100 characters for each."
		}
		features = append(features, f)
	}
	if len(features) > 20 {
		problems["features"] = "List at most 20."
	}
	in.Features = features
	if in.Limits == nil {
		in.Limits = Limits{}
	}
	checkLimits(in.Limits, "limits", problems)
	return problems
}

// Plans lists every plan, those on offer first.
func (s *Service) Plans(ctx context.Context) ([]Plan, error) { return s.o.Repository.Plans(ctx) }

// CreatePlan adds a plan.
func (s *Service) CreatePlan(ctx context.Context, in PlanInput) (uuid.UUID, error) {
	problems := checkPlan(&in)
	if in.Code = strings.TrimSpace(in.Code); !planCode.MatchString(in.Code) || len(in.Code) > 40 {
		problems["code"] = "Use small letters, numbers and single dashes."
	}
	if len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		plan := planFrom(id, in)
		if err := s.o.Repository.InsertPlan(ctx, plan); errors.Is(err, ErrCodeTaken) {
			return httpx.InvalidField("code", "Another plan has this code.")
		} else if err != nil {
			return err
		}
		return s.record(ctx, "billing.plan_created", "plan", id, uuid.Nil, map[string]any{"code": in.Code, "priceMinor": in.PriceMinor, "currency": in.Currency})
	})
	return id, err
}

// UpdatePlan changes a plan. Those subscribed keep the price they agreed.
func (s *Service) UpdatePlan(ctx context.Context, id uuid.UUID, in PlanInput) error {
	if problems := checkPlan(&in); len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		old, err := s.o.Repository.Plan(ctx, id)
		if err != nil {
			return missing(err)
		}
		in.Code = old.Code
		if err := s.o.Repository.UpdatePlan(ctx, planFrom(id, in)); err != nil {
			return err
		}
		return s.record(ctx, "billing.plan_updated", "plan", id, uuid.Nil,
			map[string]any{"priceMinor": in.PriceMinor, "currency": in.Currency, "active": in.Active})
	})
}

// Plan returns one plan.
func (s *Service) Plan(ctx context.Context, id uuid.UUID) (Plan, error) {
	plan, err := s.o.Repository.Plan(ctx, id)
	return plan, missing(err)
}

func planFrom(id uuid.UUID, in PlanInput) Plan {
	return Plan{
		ID: id, Code: in.Code, Name: in.Name, Description: in.Description, PriceMinor: in.PriceMinor, Currency: in.Currency,
		Interval: in.Interval, Features: in.Features, Limits: in.Limits, Active: in.Active, TrialDays: in.TrialDays,
	}
}
