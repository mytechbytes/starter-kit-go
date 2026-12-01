// Package gateway is what the application needs of a payment provider that takes money on pages of its own: a link to
// pay by, what became of it, refunds, and the provider's signed news of both. Card and bank details never reach the
// application.
package gateway

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Gateway is a payment provider. Amounts are whole numbers of a currency's smallest unit.
type Gateway interface {
	// Name is kept with every record made through it.
	Name() string
	// Payable reports whether it can take an amount.
	Payable(amountMinor int64, currency string) bool
	// CreateLink makes a page on which one payment of the amount can be made.
	CreateLink(context.Context, LinkRequest) (Link, error)
	// Link says what became of one.
	Link(ctx context.Context, id string) (LinkState, error)
	// CancelLink stops one from being paid. One that was paid or has expired is refused.
	CancelLink(ctx context.Context, id string) error
	// Refunds lists what was given back, or is being, from a payment.
	Refunds(ctx context.Context, paymentID string) ([]Refund, error)
	// Refund starts giving money back. Asked again with the same reference it does not give it twice.
	Refund(context.Context, RefundRequest) (Refund, error)
	// Callback checks that what was posted comes from the provider, and reads it. ErrSignature if it does not.
	Callback(header http.Header, body []byte) (Event, error)
}

// ErrSignature means a callback was not signed by the provider.
var ErrSignature = errors.New("the callback's signature does not hold")

// Rejected is the provider's refusal: asking the same again would be refused again. Any other error leaves it unknown
// whether the request had its effect.
type Rejected struct{ Reason string }

func (r Rejected) Error() string { return "the payment provider refused: " + r.Reason }

// LinkRequest asks for a page to pay on.
type LinkRequest struct {
	// Reference is the application's own name for the request, given back with the news of it. At most 40 characters.
	Reference   string
	AmountMinor int64
	Currency    string
	Description string
	// Name and Email are the payer's.
	Name, Email string
	// ReturnURL is where the payer is sent once they have paid.
	ReturnURL string
	ExpiresAt time.Time
}

// Link is a page to pay on.
type Link struct{ ID, URL string }

// LinkStatus is where a link stands.
type LinkStatus string

const (
	Open      LinkStatus = "open"
	Paid      LinkStatus = "paid"
	Expired   LinkStatus = "expired"
	Cancelled LinkStatus = "cancelled"
)

// Money is a payment the provider received.
type Money struct {
	ID          string
	AmountMinor int64
	Currency    string
}

// LinkState is a link's standing, with what was paid on it.
type LinkState struct {
	Status   LinkStatus
	Payments []Money
}

// RefundRequest asks for money to be given back.
type RefundRequest struct {
	PaymentID   string
	AmountMinor int64
	// Reference names the refund: the same one is made once.
	Reference string
}

// RefundStatus is where a refund stands.
type RefundStatus string

const (
	Pending   RefundStatus = "pending"
	Processed RefundStatus = "processed"
	Failed    RefundStatus = "failed"
)

// Refund is money given back, or on its way.
type Refund struct {
	ID, PaymentID string
	// Reference is empty for a refund made at the provider's own screens.
	Reference   string
	AmountMinor int64
	Currency    string
	Status      RefundStatus
}

// EventKind is what a callback tells of.
type EventKind string

const (
	LinkPaid      EventKind = "link_paid"
	LinkExpired   EventKind = "link_expired"
	LinkCancelled EventKind = "link_cancelled"
	RefundChanged EventKind = "refund_changed"
	// MandateChanged and ChargeChanged are news of a saved card, or of an order charged to one. What they say is not
	// taken from them: the provider is asked.
	MandateChanged EventKind = "mandate_changed"
	ChargeChanged  EventKind = "charge_changed"
	// Other news is of no interest.
	Other EventKind = "other"
)

// Event is a callback, read.
type Event struct {
	Kind EventKind
	// LinkID and Reference name the link it is about; Payment is the money, for one that was paid.
	LinkID, Reference string
	Payment           Money
	Refund            Refund
	// MandateID or CardID name what a MandateChanged is about, and OrderID a ChargeChanged.
	MandateID, CardID, OrderID string
}
