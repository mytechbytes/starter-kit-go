package billing

import "github.com/google/uuid"

// Totals is what happened to payments in one currency, for the administrators' dashboard.
type Totals struct {
	Currency string
	// Received is all that was ever received, less what was given back; Awaited is promised and not yet in; Refunded is
	// what was given back.
	ReceivedMinor, AwaitedMinor, RefundedMinor int64
}

// FoundInvoice is an invoice found by a search. A draft has no number.
type FoundInvoice struct {
	ID         uuid.UUID
	Number     *string
	TeamID     uuid.UUID
	TeamName   string
	Status     string
	TotalMinor int64
	Currency   string
}
