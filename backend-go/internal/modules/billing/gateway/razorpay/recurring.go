// Saved cards, through Razorpay's recurring payments with a registration link, so that the card is entered on
// Razorpay's own page. Written against https://razorpay.com/docs/api/payments/recurring-payments/ and
// https://razorpay.com/docs/api/orders/. The account has to be enabled for recurring payments, which Razorpay does on
// request; only rupees can be charged.

package razorpay

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"starterkit/internal/modules/billing/gateway"
)

// ChargesIn implements gateway.Recurring.
func (*Gateway) ChargesIn(currency string) bool { return currency == "INR" }

// CreateMandate implements gateway.Recurring. Razorpay is asked to send nothing: the application sends the payer
// there itself.
func (g *Gateway) CreateMandate(ctx context.Context, in gateway.MandateRequest) (gateway.Mandate, error) {
	var out struct {
		ID         string `json:"id"`
		CustomerID string `json:"customer_id"`
		ShortURL   string `json:"short_url"`
	}
	err := g.call(ctx, http.MethodPost, "/v1/subscription_registration/auth_links", nil, map[string]any{
		"customer": map[string]string{"name": in.Name, "email": in.Email, "contact": in.Contact},
		"type":     "link", "amount": in.ProofMinor, "currency": in.Currency, "description": in.Description,
		"subscription_registration": map[string]any{"method": "card", "max_amount": in.MaxMinor, "frequency": "as_presented"},
		"receipt":                   in.Reference, "email_notify": false, "sms_notify": false, "expire_by": in.ExpiresAt.Unix(),
	}, &out)
	if err != nil {
		return gateway.Mandate{}, err
	}
	page, bad := url.Parse(out.ShortURL)
	if out.ID == "" || out.CustomerID == "" || bad != nil || (page.Scheme != "https" && page.Scheme != "http") {
		return gateway.Mandate{}, errors.New("razorpay made a registration link without what is needed of it")
	}
	return gateway.Mandate{ID: out.ID, CustomerID: out.CustomerID, URL: out.ShortURL}, nil
}

// Mandate implements gateway.Recurring: a registration link is an invoice of Razorpay's.
func (g *Gateway) Mandate(ctx context.Context, id string) (gateway.MandateState, error) {
	var out struct {
		Status    string `json:"status"`
		PaymentID string `json:"payment_id"`
	}
	if err := g.call(ctx, http.MethodGet, "/v1/invoices/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return gateway.MandateState{}, err
	}
	state := gateway.MandateState{Status: gateway.Open, PaymentID: out.PaymentID}
	switch out.Status {
	case "paid":
		state.Status = gateway.Paid
	case "expired":
		state.Status = gateway.Expired
	case "cancelled", "deleted":
		state.Status = gateway.Cancelled
	}
	return state, nil
}

// PaymentCard implements gateway.Recurring.
func (g *Gateway) PaymentCard(ctx context.Context, paymentID string) (string, error) {
	var out struct {
		TokenID string `json:"token_id"`
	}
	err := g.call(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(paymentID), nil, nil, &out)
	return out.TokenID, err
}

func cardPath(customerID, cardID string) string {
	return "/v1/customers/" + url.PathEscape(customerID) + "/tokens/" + url.PathEscape(cardID)
}

// Card implements gateway.Recurring.
func (g *Gateway) Card(ctx context.Context, customerID, cardID string) (gateway.Card, error) {
	var out struct {
		Card struct {
			Network string `json:"network"`
			Last4   string `json:"last4"`
		} `json:"card"`
		Recurring struct {
			Status string `json:"status"`
		} `json:"recurring_details"`
	}
	if err := g.call(ctx, http.MethodGet, cardPath(customerID, cardID), nil, nil, &out); err != nil {
		return gateway.Card{}, err
	}
	card := gateway.Card{Status: gateway.CardAwaited}
	switch out.Recurring.Status {
	case "confirmed":
		card.Status = gateway.CardReady
	case "rejected", "cancelled", "paused":
		card.Status = gateway.CardRefused
	}
	if last := out.Card.Last4; len(last) == 4 && strings.Trim(last, "0123456789") == "" {
		card.Label = strings.TrimSpace(out.Card.Network + " •••• " + last)
	}
	return card, nil
}

// ForgetCard implements gateway.Recurring.
func (g *Gateway) ForgetCard(ctx context.Context, customerID, cardID string) error {
	return g.call(ctx, http.MethodDelete, cardPath(customerID, cardID), nil, nil, nil)
}

// CreateOrder implements gateway.Recurring. The money is captured as soon as it is authorised.
func (g *Gateway) CreateOrder(ctx context.Context, in gateway.ChargeRequest) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := g.call(ctx, http.MethodPost, "/v1/orders", nil, map[string]any{
		"amount": in.AmountMinor, "currency": in.Currency, "payment_capture": true, "receipt": in.Reference,
	}, &out)
	if err == nil && out.ID == "" {
		err = errors.New("razorpay made an order without naming it")
	}
	return out.ID, err
}

// Charge implements gateway.Recurring. Razorpay debits the card some 36 hours later, having told its owner.
func (g *Gateway) Charge(ctx context.Context, orderID string, in gateway.ChargeRequest) (string, error) {
	var out struct {
		PaymentID string `json:"razorpay_payment_id"`
	}
	err := g.call(ctx, http.MethodPost, "/v1/payments/create/recurring", nil, map[string]any{
		"email": in.Email, "contact": in.Contact, "amount": in.AmountMinor, "currency": in.Currency, "order_id": orderID,
		"customer_id": in.CustomerID, "token": in.CardID, "recurring": true, "description": in.Description,
	}, &out)
	if err == nil && out.PaymentID == "" {
		err = errors.New("razorpay answered a charge without naming the payment")
	}
	return out.PaymentID, err
}

// OrderPayments implements gateway.Recurring.
func (g *Gateway) OrderPayments(ctx context.Context, orderID string) ([]gateway.OrderPayment, error) {
	var out struct {
		Items []struct {
			ID       string `json:"id"`
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
			Status   string `json:"status"`
			Reason   string `json:"error_description"`
		} `json:"items"`
	}
	if err := g.call(ctx, http.MethodGet, "/v1/orders/"+url.PathEscape(orderID)+"/payments", nil, nil, &out); err != nil {
		return nil, err
	}
	payments := make([]gateway.OrderPayment, len(out.Items))
	for i, p := range out.Items {
		payments[i] = gateway.OrderPayment{
			Money: gateway.Money{ID: p.ID, AmountMinor: p.Amount, Currency: p.Currency},
			// A payment refunded since was received.
			Captured: p.Status == "captured" || p.Status == "refunded", Failed: p.Status == "failed", Reason: p.Reason,
		}
	}
	return payments, nil
}
