package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/billing"
	"starterkit/internal/platform/database"
)

const couponRows = `SELECT c.id, c.code, c.description, COALESCE(c.percent_bps, 0), COALESCE(c.amount_minor, 0),
       COALESCE(c.currency, ''), c.periods, c.max_uses, c.valid_until, c.is_active,
       (SELECT count(*) FROM subscriptions s WHERE s.coupon_id = c.id), c.created_at
FROM coupons c`

func scanCoupon(row pgx.CollectableRow) (billing.Coupon, error) {
	var c billing.Coupon
	return c, row.Scan(&c.ID, &c.Code, &c.Description, &c.PercentBps, &c.AmountMinor, &c.Currency, &c.Periods, &c.MaxUses,
		&c.ValidUntil, &c.Active, &c.Uses, &c.CreatedAt)
}

func (r *Repository) coupon(ctx context.Context, rest string, args ...any) (billing.Coupon, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, couponRows+rest, args...)
	if err != nil {
		return billing.Coupon{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanCoupon)
	return c, absent(err)
}

// Coupons implements billing.Repository: those on offer first.
func (r *Repository) Coupons(ctx context.Context) ([]billing.Coupon, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, couponRows+" ORDER BY c.is_active DESC, c.code")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCoupon)
}

// Coupon implements billing.Repository.
func (r *Repository) Coupon(ctx context.Context, id uuid.UUID) (billing.Coupon, error) {
	return r.coupon(ctx, " WHERE c.id = $1", id)
}

// LockCoupon implements billing.Repository. The row is held until the transaction ends, so that its uses are counted
// one at a time.
func (r *Repository) LockCoupon(ctx context.Context, code string) (billing.Coupon, error) {
	var id uuid.UUID
	if err := r.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM coupons WHERE code = $1 FOR UPDATE", code).Scan(&id); err != nil {
		return billing.Coupon{}, absent(err)
	}
	return r.Coupon(ctx, id)
}

func nothing[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

// InsertCoupon implements billing.Repository.
func (r *Repository) InsertCoupon(ctx context.Context, c billing.Coupon) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `INSERT INTO coupons
		(id, code, description, percent_bps, amount_minor, currency, periods, max_uses, valid_until, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		c.ID, c.Code, c.Description, nothing(c.PercentBps), nothing(c.AmountMinor), nothing(c.Currency), c.Periods, c.MaxUses,
		c.ValidUntil, c.Active)
	if database.IsUniqueViolation(err, "coupons_code_key") {
		return billing.ErrCodeTaken
	}
	return err
}

// UpdateCoupon implements billing.Repository.
func (r *Repository) UpdateCoupon(ctx context.Context, id uuid.UUID, description string, maxUses *int, validUntil *time.Time, active bool) error {
	_, err := r.db.Conn(ctx).Exec(ctx,
		`UPDATE coupons SET description = $2, max_uses = $3, valid_until = $4, is_active = $5 WHERE id = $1`,
		id, description, maxUses, validUntil, active)
	return err
}

// HadTrial implements billing.Repository.
func (r *Repository) HadTrial(ctx context.Context, teamID uuid.UUID) (bool, error) {
	return r.queries(ctx).HadTrial(ctx, teamID)
}

// SetDiscountLeft implements billing.Repository.
func (r *Repository) SetDiscountLeft(ctx context.Context, id uuid.UUID, left int) error {
	return r.queries(ctx).SetDiscountLeft(ctx, SetDiscountLeftParams{ID: id, DiscountLeft: narrow(&left)})
}

// TrialsEnding implements billing.Repository.
func (r *Repository) TrialsEnding(ctx context.Context, today, until time.Time, limit int) ([]billing.Due, error) {
	rows, err := r.queries(ctx).TrialsEnding(ctx, TrialsEndingParams{Today: today, Until: until, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]billing.Due, len(rows))
	for i, row := range rows {
		out[i] = billing.Due{ID: row.ID, TeamID: row.TeamID}
	}
	return out, nil
}

// MarkTrialTold implements billing.Repository.
func (r *Repository) MarkTrialTold(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).MarkTrialTold(ctx, id)
	return n == 1, err
}
