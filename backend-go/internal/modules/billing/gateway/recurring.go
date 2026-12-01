package gateway

import (
	"context"
	"time"
)

// Recurring is a provider that can take money from a card its owner has saved with it, without them being there. Not
// every account of a provider may.
type Recurring interface {
	Gateway
	// ChargesIn reports whether saved cards can be charged in a currency.
	ChargesIn(currency string) bool
	// CreateMandate makes a page on which a payer saves a card and agrees that it may be charged.
	CreateMandate(context.Context, MandateRequest) (Mandate, error)
	// Mandate says what became of one; once paid, PaymentID names the payment that proved the card.
	Mandate(ctx context.Context, id string) (MandateState, error)
	// PaymentCard returns the provider's name for the card a payment saved; "" where it saved none yet.
	PaymentCard(ctx context.Context, paymentID string) (string, error)
	// Card says how a saved card stands.
	Card(ctx context.Context, customerID, cardID string) (Card, error)
	// ForgetCard removes a saved card. One already gone is no error.
	ForgetCard(ctx context.Context, customerID, cardID string) error
	// CreateOrder makes what a charge is made against.
	CreateOrder(context.Context, ChargeRequest) (string, error)
	// Charge asks for the money of an order from a saved card, and names the payment. The money moves later, if at all:
	// OrderPayments says.
	Charge(ctx context.Context, orderID string, request ChargeRequest) (string, error)
	// OrderPayments lists the payments tried against an order.
	OrderPayments(ctx context.Context, orderID string) ([]OrderPayment, error)
}

// MandateRequest asks for a page to save a card on.
type MandateRequest struct {
	// Reference is the application's own name for the request. At most 40 characters.
	Reference string
	// Name, Email and Contact, a telephone number, are the payer's.
	Name, Email, Contact string
	Description          string
	// ProofMinor is taken as the card is saved; MaxMinor is the most that may be charged at once afterwards.
	ProofMinor, MaxMinor int64
	Currency             string
	ExpiresAt            time.Time
}

// Mandate is a page to save a card on, and the provider's name for the payer.
type Mandate struct{ ID, CustomerID, URL string }

// MandateState is a mandate's standing.
type MandateState struct {
	Status    LinkStatus
	PaymentID string
}

// CardStatus is whether a saved card can be charged.
type CardStatus string

const (
	CardAwaited CardStatus = "awaited" // the bank has not said yet
	CardReady   CardStatus = "ready"
	CardRefused CardStatus = "refused" // refused, cancelled or paused
)

// Card is a saved card: Label says which in words that are safe to show, such as "Visa ending 1111".
type Card struct {
	Status CardStatus
	Label  string
}

// ChargeRequest asks for money from a saved card.
type ChargeRequest struct {
	// Reference is the application's own name for the charge. At most 40 characters.
	Reference            string
	AmountMinor          int64
	Currency             string
	CustomerID, CardID   string
	Name, Email, Contact string
	Description          string
}

// OrderPayment is a payment tried against an order.
type OrderPayment struct {
	Money
	// Captured says the money was received; Failed that it will not be. Neither says it is still being tried.
	Captured, Failed bool
	Reason           string
}
