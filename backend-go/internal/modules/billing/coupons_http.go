package billing

import (
	"net/http"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

type couponRequest struct {
	Code        string `json:"code"`
	Description string `json:"description"`
	PercentBps  int    `json:"percentBps"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
	Periods     *int   `json:"periods"`
	MaxUses     *int   `json:"maxUses"`
	ValidUntil  string `json:"validUntil"`
	Active      bool   `json:"active"`
}

func (c couponRequest) input() (CouponInput, error) {
	until, err := readDate("validUntil", c.ValidUntil)
	return CouponInput{
		Code: c.Code, Description: c.Description, PercentBps: c.PercentBps, AmountMinor: c.AmountMinor, Currency: c.Currency,
		Periods: c.Periods, MaxUses: c.MaxUses, ValidUntil: until, Active: c.Active,
	}, err
}

func couponResponse(c Coupon) CouponResponse {
	return CouponResponse{
		ID: c.ID, Code: c.Code, Description: c.Description, PercentBps: c.PercentBps, AmountMinor: c.AmountMinor,
		Currency: c.Currency, Periods: c.Periods, MaxUses: c.MaxUses, ValidUntil: maybeDate(c.ValidUntil), Active: c.Active,
		Uses: c.Uses, CreatedAt: c.CreatedAt,
	}
}

func (h Handler) coupons(w http.ResponseWriter, r *http.Request) error {
	found, err := h.Service.Coupons(r.Context())
	if err != nil {
		return err
	}
	items := make([]CouponResponse, len(found))
	for i, c := range found {
		items[i] = couponResponse(c)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h Handler) answerCoupon(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) error {
	coupon, err := h.Service.Coupon(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, couponResponse(coupon))
	return nil
}

func (h Handler) createCoupon(w http.ResponseWriter, r *http.Request) error {
	var request couponRequest
	if err := httpx.Decode(r, &request); err != nil {
		return err
	}
	input, err := request.input()
	if err != nil {
		return err
	}
	id, err := h.Service.CreateCoupon(r.Context(), input)
	if err != nil {
		return err
	}
	return h.answerCoupon(w, r, http.StatusCreated, id)
}

func (h Handler) updateCoupon(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "couponId")
	if err != nil {
		return err
	}
	var request couponRequest
	if err := httpx.Decode(r, &request); err != nil {
		return err
	}
	input, err := request.input()
	if err != nil {
		return err
	}
	if err := h.Service.UpdateCoupon(r.Context(), id, input); err != nil {
		return err
	}
	return h.answerCoupon(w, r, http.StatusOK, id)
}
