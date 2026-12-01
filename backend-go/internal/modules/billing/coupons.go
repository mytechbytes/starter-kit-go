// Coupons are discounts an administrator gives when putting a team on a plan. What was given is copied into the
// subscription, so a coupon changed or withdrawn later takes nothing from anyone.

package billing

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

var couponCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,29}$`)

// The most a coupon can say.
const (
	maxCouponPeriods = 120
	maxCouponUses    = 100_000
)

// Coupon is a discount on offer.
type Coupon struct {
	ID          uuid.UUID
	Code        string
	Description string
	// One of PercentBps, hundredths of a percent, and AmountMinor, in Currency.
	PercentBps  int
	AmountMinor int64
	Currency    string
	// Periods is how many invoices of a subscription it takes something off, and MaxUses how many subscriptions may use
	// it; nil for no limit.
	Periods    *int
	MaxUses    *int
	ValidUntil *time.Time
	Active     bool
	Uses       int
	CreatedAt  time.Time
}

// CouponInput is a coupon's form. The code and what it takes off are chosen once.
type CouponInput struct {
	Code        string
	Description string
	PercentBps  int
	AmountMinor int64
	Currency    string
	Periods     *int
	MaxUses     *int
	ValidUntil  *time.Time
	Active      bool
}

// Coupons lists every coupon.
func (s *Service) Coupons(ctx context.Context) ([]Coupon, error) { return s.o.Repository.Coupons(ctx) }

// Coupon returns one.
func (s *Service) Coupon(ctx context.Context, id uuid.UUID) (Coupon, error) {
	c, err := s.o.Repository.Coupon(ctx, id)
	return c, missing(err)
}

func checkCouponTerms(in *CouponInput, problems map[string]string) {
	var ok bool
	if in.Description, ok = trimmed(in.Description, 200); !ok {
		problems["description"] = "Use at most 200 characters."
	}
	if in.MaxUses != nil && (*in.MaxUses < 1 || *in.MaxUses > maxCouponUses) {
		problems["maxUses"] = "Enter a number from 1 to 100,000."
	}
}

// CreateCoupon adds a coupon.
func (s *Service) CreateCoupon(ctx context.Context, in CouponInput) (uuid.UUID, error) {
	problems := map[string]string{}
	checkCouponTerms(&in, problems)
	if in.Code = strings.ToUpper(strings.TrimSpace(in.Code)); !couponCode.MatchString(in.Code) {
		problems["code"] = "Use 2 to 30 letters, numbers and dashes."
	}
	switch {
	case (in.PercentBps == 0) == (in.AmountMinor == 0):
		problems["percentBps"] = "Give either a percentage or an amount."
	case in.PercentBps != 0:
		if in.PercentBps < 1 || in.PercentBps > 10_000 {
			problems["percentBps"] = "Choose more than 0 and at most 100 percent."
		}
		in.Currency = ""
	default:
		if in.AmountMinor < 1 || in.AmountMinor > MaxAmount {
			problems["amountMinor"] = "Enter an amount above zero."
		}
		if _, ok := CurrencyOf(in.Currency); !ok {
			problems["currency"] = "Choose a currency from the list."
		}
	}
	if in.Periods != nil && (*in.Periods < 1 || *in.Periods > maxCouponPeriods) {
		problems["periods"] = fmt.Sprintf("Enter a number from 1 to %d.", maxCouponPeriods)
	}
	if in.ValidUntil != nil && in.ValidUntil.Before(s.today()) {
		problems["validUntil"] = "Choose a day from today."
	}
	if len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		coupon := Coupon{
			ID: id, Code: in.Code, Description: in.Description, PercentBps: in.PercentBps, AmountMinor: in.AmountMinor,
			Currency: in.Currency, Periods: in.Periods, MaxUses: in.MaxUses, ValidUntil: in.ValidUntil, Active: in.Active,
		}
		if err := s.o.Repository.InsertCoupon(ctx, coupon); errors.Is(err, ErrCodeTaken) {
			return httpx.InvalidField("code", "Another coupon has this code.")
		} else if err != nil {
			return err
		}
		return s.record(ctx, "billing.coupon_created", "coupon", id, uuid.Nil, map[string]any{"code": in.Code})
	})
	return id, err
}

// UpdateCoupon changes how long and how often a coupon can be used.
func (s *Service) UpdateCoupon(ctx context.Context, id uuid.UUID, in CouponInput) error {
	problems := map[string]string{}
	checkCouponTerms(&in, problems)
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		old, err := s.o.Repository.Coupon(ctx, id)
		if err != nil {
			return missing(err)
		}
		if err := s.o.Repository.UpdateCoupon(ctx, id, in.Description, in.MaxUses, in.ValidUntil, in.Active); err != nil {
			return err
		}
		return s.record(ctx, "billing.coupon_updated", "coupon", id, uuid.Nil, map[string]any{"code": old.Code, "active": in.Active})
	})
}

// redeem puts the coupon of a code on a subscription to a plan, if it can be used on it. It runs in the transaction
// that makes the subscription.
func (s *Service) redeem(ctx context.Context, code string, plan Plan, into *Subscription) error {
	refuse := func(why string) error { return httpx.InvalidField("couponCode", why) }
	coupon, err := s.o.Repository.LockCoupon(ctx, strings.ToUpper(strings.TrimSpace(code)))
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && !coupon.Active):
		return refuse("There is no such coupon on offer.")
	case err != nil:
		return err
	case coupon.ValidUntil != nil && coupon.ValidUntil.Before(s.today()):
		return refuse("This coupon has expired.")
	case coupon.MaxUses != nil && coupon.Uses >= *coupon.MaxUses:
		return refuse("This coupon has been used as often as it can be.")
	case plan.PriceMinor == 0:
		return refuse("This plan is free already.")
	case coupon.AmountMinor > 0 && coupon.Currency != plan.Currency:
		return refuse("This coupon is in " + coupon.Currency + ", and the plan is not.")
	}
	into.CouponID, into.CouponCode = &coupon.ID, coupon.Code
	into.DiscountBps, into.DiscountMinor, into.DiscountLeft = coupon.PercentBps, coupon.AmountMinor, coupon.Periods
	return nil
}

// discount is what a subscription's coupon takes off its next invoice.
func discount(sub Subscription) int64 {
	if sub.CouponCode == "" || (sub.DiscountLeft != nil && *sub.DiscountLeft == 0) {
		return 0
	}
	if sub.DiscountBps > 0 {
		return Tax(sub.PriceMinor, sub.DiscountBps) // the same share, rounded the same way
	}
	return min(sub.DiscountMinor, sub.PriceMinor)
}
