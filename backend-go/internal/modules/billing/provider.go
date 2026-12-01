package billing

import "context"

// Charge is money to be taken or given back.
type Charge struct {
	InvoiceNumber string
	AmountMinor   int64
	Currency      string
	// Reference is what the payer or the person recording it calls the payment.
	Reference string
	// Awaited says the money is promised and not yet in hand.
	Awaited bool
}

// Outcome is how a charge or a return stands after a provider has dealt with it.
type Outcome struct {
	Status PaymentStatus
	// Reference replaces the charge's, if the provider gives its own.
	Reference string
	// Data is what the provider wants kept with the payment, as JSON.
	Data []byte
}

// Provider takes and returns money. A gateway such as Stripe, Razorpay or PayPal is added as one of these: it starts
// the payment, answers PaymentPending, and later settles it from its own callback through Service.Settle.
type Provider interface {
	Name() string
	Take(context.Context, Charge) (Outcome, error)
	Return(context.Context, Charge, Payment) (Outcome, error)
}

// Cash is money handed over, or sent by means the application does not see, and recorded by an administrator.
type Cash struct{}

// Name implements Provider.
func (Cash) Name() string { return "cash" }

// Take implements Provider: the record says what happened.
func (Cash) Take(_ context.Context, c Charge) (Outcome, error) {
	if c.Awaited {
		return Outcome{Status: PaymentPending}, nil
	}
	return Outcome{Status: PaymentPaid}, nil
}

// Return implements Provider: the money has been handed back when it is recorded.
func (Cash) Return(context.Context, Charge, Payment) (Outcome, error) {
	return Outcome{Status: PaymentPaid}, nil
}
