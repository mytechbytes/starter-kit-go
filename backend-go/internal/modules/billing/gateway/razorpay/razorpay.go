// Package razorpay takes payments through Razorpay's Payment Links: pages Razorpay hosts. Written against its API as
// documented at https://razorpay.com/docs/api/.
package razorpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"starterkit/internal/modules/billing/gateway"
)

// SignatureHeader signs a callback: HMAC-SHA256 of the body as sent, keyed with the webhook's secret, in hexadecimal.
const SignatureHeader = "X-Razorpay-Signature"

const (
	timeout = 15 * time.Second
	// maxAnswer is far more than any answer asked for here.
	maxAnswer = 1 << 20
)

// Options are the account's credentials.
type Options struct {
	// URL is the API's address, without a path: https://api.razorpay.com.
	URL                      string
	KeyID, KeySecret, Secret string
	Client                   *http.Client
}

// Gateway is a Razorpay account.
type Gateway struct{ o Options }

// New returns a Gateway.
func New(o Options) *Gateway {
	if o.Client == nil {
		// The key goes with every request, so a redirect is not followed.
		o.Client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	o.URL = strings.TrimRight(o.URL, "/")
	return &Gateway{o}
}

// Name implements gateway.Gateway.
func (*Gateway) Name() string { return "razorpay" }

// thousandths are the currencies of three decimals, whose last digit Razorpay requires to be zero.
var thousandths = map[string]bool{"BHD": true, "KWD": true, "OMR": true}

// Payable implements gateway.Gateway: at least a rupee's worth of smallest units for rupees, and otherwise any amount
// the currency allows. What the account has not been enabled for, Razorpay refuses when asked.
func (*Gateway) Payable(amountMinor int64, currency string) bool {
	switch {
	case amountMinor <= 0:
		return false
	case currency == "INR":
		return amountMinor >= 100
	case thousandths[currency]:
		return amountMinor%10 == 0
	}
	return true
}

type failure struct {
	Error struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"error"`
}

// call makes one request. A refusal of the request itself is a gateway.Rejected; anything else that goes wrong leaves
// its effect unknown, a wrong key included: that is put right and asked again.
func (g *Gateway) call(ctx context.Context, method, path string, headers map[string]string, in, out any) error {
	var body io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, g.o.URL+path, body)
	if err != nil {
		return err
	}
	request.SetBasicAuth(g.o.KeyID, g.o.KeySecret)
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := g.o.Client.Do(request)
	if err != nil {
		return fmt.Errorf("razorpay: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("razorpay: %w", err)
	}
	if response.StatusCode/100 != 2 {
		var refused failure
		_ = json.Unmarshal(answer, &refused)
		reason := refused.Error.Description
		if reason == "" {
			reason = fmt.Sprintf("answered %d", response.StatusCode)
		}
		if response.StatusCode == http.StatusBadRequest {
			return gateway.Rejected{Reason: reason}
		}
		return fmt.Errorf("razorpay answered %d: %s", response.StatusCode, reason)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("razorpay sent what cannot be read: %w", err)
	}
	return nil
}

type linkAnswer struct {
	ID       string `json:"id"`
	ShortURL string `json:"short_url"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
	// Payments is null until something is captured.
	Payments []struct {
		PaymentID string `json:"payment_id"`
		Amount    int64  `json:"amount"`
		Status    string `json:"status"`
	} `json:"payments"`
}

// CreateLink implements gateway.Gateway. Razorpay is asked to send nothing: the application tells people itself.
func (g *Gateway) CreateLink(ctx context.Context, in gateway.LinkRequest) (gateway.Link, error) {
	customer := map[string]string{}
	if in.Name != "" {
		customer["name"] = in.Name
	}
	if in.Email != "" {
		customer["email"] = in.Email
	}
	var out linkAnswer
	err := g.call(ctx, http.MethodPost, "/v1/payment_links", nil, map[string]any{
		"amount": in.AmountMinor, "currency": in.Currency, "accept_partial": false, "reference_id": in.Reference,
		"description": in.Description, "customer": customer, "notify": map[string]bool{"sms": false, "email": false},
		"reminder_enable": false, "expire_by": in.ExpiresAt.Unix(), "callback_url": in.ReturnURL, "callback_method": "get",
	}, &out)
	if err != nil {
		return gateway.Link{}, err
	}
	if page, err := url.Parse(out.ShortURL); out.ID == "" || err != nil || (page.Scheme != "https" && page.Scheme != "http") {
		return gateway.Link{}, errors.New("razorpay made a link without an address")
	}
	return gateway.Link{ID: out.ID, URL: out.ShortURL}, nil
}

// Link implements gateway.Gateway.
func (g *Gateway) Link(ctx context.Context, id string) (gateway.LinkState, error) {
	var out linkAnswer
	if err := g.call(ctx, http.MethodGet, "/v1/payment_links/"+url.PathEscape(id), nil, nil, &out); err != nil {
		return gateway.LinkState{}, err
	}
	state := gateway.LinkState{Status: gateway.Open}
	switch out.Status {
	case "paid":
		state.Status = gateway.Paid
	case "expired":
		state.Status = gateway.Expired
	case "cancelled":
		state.Status = gateway.Cancelled
	}
	for _, p := range out.Payments {
		if p.Status == "captured" {
			state.Payments = append(state.Payments, gateway.Money{ID: p.PaymentID, AmountMinor: p.Amount, Currency: out.Currency})
		}
	}
	return state, nil
}

// CancelLink implements gateway.Gateway.
func (g *Gateway) CancelLink(ctx context.Context, id string) error {
	return g.call(ctx, http.MethodPost, "/v1/payment_links/"+url.PathEscape(id)+"/cancel", nil, nil, nil)
}

type refundEntity struct {
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	Receipt   string `json:"receipt"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Status    string `json:"status"`
}

func (e refundEntity) refund() gateway.Refund {
	status := gateway.Pending
	switch e.Status {
	case "processed":
		status = gateway.Processed
	case "failed":
		status = gateway.Failed
	}
	return gateway.Refund{ID: e.ID, PaymentID: e.PaymentID, Reference: e.Receipt, AmountMinor: e.Amount, Currency: e.Currency, Status: status}
}

// Refunds implements gateway.Gateway. The newest hundred are looked at, which is far more than one payment has.
func (g *Gateway) Refunds(ctx context.Context, paymentID string) ([]gateway.Refund, error) {
	var out struct {
		Items []refundEntity `json:"items"`
	}
	if err := g.call(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(paymentID)+"/refunds?count=100", nil, nil, &out); err != nil {
		return nil, err
	}
	refunds := make([]gateway.Refund, len(out.Items))
	for i, item := range out.Items {
		refunds[i] = item.refund()
	}
	return refunds, nil
}

// Refund implements gateway.Gateway. The reference is sent as the receipt, which Razorpay takes once for a payment,
// and as the idempotency key where Razorpay offers one.
func (g *Gateway) Refund(ctx context.Context, in gateway.RefundRequest) (gateway.Refund, error) {
	var out refundEntity
	err := g.call(ctx, http.MethodPost, "/v1/payments/"+url.PathEscape(in.PaymentID)+"/refund",
		map[string]string{"X-Refund-Idempotency": in.Reference},
		map[string]any{"amount": in.AmountMinor, "speed": "normal", "receipt": in.Reference}, &out)
	if err != nil {
		return gateway.Refund{}, err
	}
	if out.ID == "" {
		return gateway.Refund{}, errors.New("razorpay answered a refund without naming it")
	}
	return out.refund(), nil
}

// Sign signs a callback's body as Razorpay does.
func Sign(secret string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// Callback implements gateway.Gateway.
func (g *Gateway) Callback(header http.Header, body []byte) (gateway.Event, error) {
	signature, err := hex.DecodeString(header.Get(SignatureHeader))
	want, _ := hex.DecodeString(Sign(g.o.Secret, body))
	if err != nil || g.o.Secret == "" || !hmac.Equal(signature, want) {
		return gateway.Event{}, gateway.ErrSignature
	}
	var in struct {
		Event   string `json:"event"`
		Payload struct {
			Link struct {
				Entity struct {
					ID        string `json:"id"`
					Reference string `json:"reference_id"`
				} `json:"entity"`
			} `json:"payment_link"`
			Payment struct {
				Entity struct {
					ID       string `json:"id"`
					Amount   int64  `json:"amount"`
					Currency string `json:"currency"`
					Status   string `json:"status"`
					OrderID  string `json:"order_id"`
				} `json:"entity"`
			} `json:"payment"`
			Refund struct {
				Entity refundEntity `json:"entity"`
			} `json:"refund"`
			Token struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"token"`
			Invoice struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"invoice"`
			Order struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"order"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return gateway.Event{}, fmt.Errorf("razorpay sent what cannot be read: %w", err)
	}
	link, payment := in.Payload.Link.Entity, in.Payload.Payment.Entity
	event := gateway.Event{Kind: gateway.Other, LinkID: link.ID, Reference: link.Reference}
	switch in.Event {
	case "payment_link.paid":
		if link.ID != "" && payment.ID != "" && payment.Status == "captured" {
			event.Kind = gateway.LinkPaid
			event.Payment = gateway.Money{ID: payment.ID, AmountMinor: payment.Amount, Currency: payment.Currency}
		}
	case "payment_link.expired":
		event.Kind = gateway.LinkExpired
	case "payment_link.cancelled":
		event.Kind = gateway.LinkCancelled
	case "token.confirmed", "token.rejected", "token.paused", "token.cancelled":
		if id := in.Payload.Token.Entity.ID; id != "" {
			event.Kind, event.CardID = gateway.MandateChanged, id
		}
	case "invoice.paid", "invoice.expired":
		if id := in.Payload.Invoice.Entity.ID; id != "" {
			event.Kind, event.MandateID = gateway.MandateChanged, id
		}
	case "payment.captured", "payment.failed", "order.paid":
		order := payment.OrderID
		if order == "" {
			order = in.Payload.Order.Entity.ID
		}
		if order != "" {
			event.Kind, event.OrderID = gateway.ChargeChanged, order
		}
	case "refund.created", "refund.processed", "refund.failed":
		if refund := in.Payload.Refund.Entity; refund.ID != "" && refund.PaymentID != "" {
			event.Kind, event.Refund = gateway.RefundChanged, refund.refund()
			if in.Event == "refund.failed" {
				event.Refund.Status = gateway.Failed
			}
		}
	}
	return event, nil
}
