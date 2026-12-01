package billing

import "starterkit/internal/modules/notifications"

// Why billing tells people something.
const (
	NewsSubscriptionStarted notifications.Event = "billing.subscription_started"
	NewsSubscriptionEnded   notifications.Event = "billing.subscription_ended"
	NewsTrialStarted        notifications.Event = "billing.trial_started"
	NewsTrialEnding         notifications.Event = "billing.trial_ending"
	NewsCreditNoteIssued    notifications.Event = "billing.credit_note_issued"
	NewsAutopayOn           notifications.Event = "billing.autopay_on"
	NewsAutopayEnded        notifications.Event = "billing.autopay_ended"
	NewsAutopayFailed       notifications.Event = "billing.autopay_failed"
	NewsAutopayOverLimit    notifications.Event = "billing.autopay_over_limit"
	NewsInvoiceIssued       notifications.Event = "billing.invoice_issued"
	NewsInvoiceOverdue      notifications.Event = "billing.invoice_overdue"
	NewsInvoiceCancelled    notifications.Event = "billing.invoice_cancelled"
	NewsPaymentReceived     notifications.Event = "billing.payment_received"
	NewsPaymentFailed       notifications.Event = "billing.payment_failed"
	NewsPaymentRefunded     notifications.Event = "billing.payment_refunded"
	NewsPaymentCancelled    notifications.Event = "billing.payment_cancelled"
)

// NewsCategory is the kind of news billing's messages are, which people choose about.
const NewsCategory notifications.Category = "billing"

func init() {
	notifications.Add(notifications.CategoryInfo{Key: NewsCategory, Label: "Billing", Description: "Invoices and payments."},
		notifications.AdministrationNews, messages, messagesInHindi)
}

// say is a wording: an email's subject or a notification's title, and what it says.
func say(subject, body string) notifications.Wording {
	return notifications.Wording{Subject: subject, Body: body}
}

// messages is every event of billing, with its built-in wording.
var messages = []notifications.Definition{
	{Event: NewsSubscriptionStarted, Category: NewsCategory, Name: "A plan started", Variables: notifications.TeamVars("Plan", "Team", "Price", "USD 49.00 a month"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("{{.Team}} is on the {{.Plan}} plan", "{{.Price}}."),
			notifications.Email: say("{{.Team}} is on the {{.Plan}} plan", `Hello {{.Name}},

The team {{.Team}} is now on the {{.Plan}} plan, at {{.Price}}:

{{.Link}}`),
		}},
	{Event: NewsTrialStarted, Category: NewsCategory, Name: "A free trial started",
		Variables: notifications.TeamVars("Plan", "Team", "Price", "USD 49.00 a month", "Until", "12 December 2026"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("{{.Team}} is trying the {{.Plan}} plan", "Free until {{.Until}}, then {{.Price}}."),
			notifications.Email: say("The free trial of {{.Team}} has started", `Hello {{.Name}},

The team {{.Team}} is on the {{.Plan}} plan, free until {{.Until}}. After that it costs {{.Price}}:

{{.Link}}`),
		}},
	{Event: NewsTrialEnding, Category: NewsCategory, Name: "A free trial is ending",
		Variables: notifications.TeamVars("Plan", "Team", "Price", "USD 49.00", "Until", "12 December 2026"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("The free trial of {{.Team}} ends on {{.Until}}", "The {{.Plan}} plan then asks {{.Price}}."),
			notifications.Email: say("The free trial of {{.Team}} ends soon", `Hello {{.Name}},

The free trial of the {{.Plan}} plan for the team {{.Team}} ends on {{.Until}}. The first invoice then asks {{.Price}}, before tax:

{{.Link}}`),
		}},
	{Event: NewsSubscriptionEnded, Category: NewsCategory, Name: "A plan ended", Variables: notifications.TeamVars("Plan", "Team"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("The {{.Plan}} plan of {{.Team}} ended", "Invoices already issued stay as they are."),
			notifications.Email: say("The {{.Plan}} plan of {{.Team}} ended", `Hello {{.Name}},

The team {{.Team}} is no longer on the {{.Plan}} plan. Invoices already issued stay as they are:

{{.Link}}`),
		}},
	{Event: NewsInvoiceIssued, Category: NewsCategory, Name: "Invoice issued",
		Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00", "Due", "12 December 2026"), Keep: []string{"Number"},
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Invoice {{.Number}} for {{.Team}}", "{{.Amount}}, due on {{.Due}}."),
			notifications.Email: say("Invoice {{.Number}} for {{.Team}}", `Hello {{.Name}},

Invoice {{.Number}} for the team {{.Team}} is ready: {{.Amount}}, due on {{.Due}}.

View and download it:

{{.Link}}`),
		}},
	{Event: NewsCreditNoteIssued, Category: NewsCategory, Name: "Credit note issued",
		Variables: notifications.TeamVars("Number", "CN-2026-000001", "Invoice", "INV-2026-000001", "Amount", "USD 20.00"), Keep: []string{"Number"},
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Credit note {{.Number}} for {{.Team}}", "{{.Amount}} taken back from invoice {{.Invoice}}."),
			notifications.Email: say("Credit note {{.Number}} for {{.Team}}", `Hello {{.Name}},

Credit note {{.Number}} takes {{.Amount}} back from invoice {{.Invoice}} of the team {{.Team}}. What you had paid of it is used on your next invoices:

{{.Link}}`),
		}},
	{Event: NewsAutopayOn, Category: NewsCategory, Name: "Automatic payment turned on",
		Variables: notifications.TeamVars("Card", "Visa •••• 1111", "Amount", "INR 5,000.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("{{.Team}} pays automatically", "With {{.Card}}, up to {{.Amount}} at a time."),
			notifications.Email: say("Automatic payment is on for {{.Team}}", `Hello {{.Name}},

The plan invoices of the team {{.Team}} will be charged to {{.Card}}, up to {{.Amount}} at a time. You can stop this at any time:

{{.Link}}`),
		}},
	{Event: NewsAutopayEnded, Category: NewsCategory, Name: "A saved card can no longer be charged",
		Variables: notifications.TeamVars("Card", "Visa •••• 1111"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Automatic payment of {{.Team}} stopped", "{{.Card}} can no longer be charged."),
			notifications.Email: say("Automatic payment stopped for {{.Team}}", `Hello {{.Name}},

{{.Card}}, saved for the team {{.Team}}, can no longer be charged. Invoices wait to be paid until another card is saved:

{{.Link}}`),
		}},
	{Event: NewsAutopayFailed, Category: NewsCategory, Name: "An automatic charge failed",
		Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "INR 490.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("The card was not charged for {{.Number}}", "{{.Amount}} did not go through."),
			notifications.Email: say("Automatic payment failed for invoice {{.Number}}", `Hello {{.Name}},

{{.Amount}} for invoice {{.Number}} of the team {{.Team}} could not be charged to the saved card. It may be tried again; you can also pay it now:

{{.Link}}`),
		}},
	{Event: NewsAutopayOverLimit, Category: NewsCategory, Name: "An invoice is above the automatic payment limit",
		Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "INR 9,000.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Invoice {{.Number}} needs paying by hand", "{{.Amount}} is above the limit set for automatic payment."),
			notifications.Email: say("Invoice {{.Number}} is above the automatic payment limit", `Hello {{.Name}},

Invoice {{.Number}} of the team {{.Team}} asks {{.Amount}}, more than may be charged to the saved card at once. Please pay it:

{{.Link}}`),
		}},
	{Event: NewsInvoiceOverdue, Category: NewsCategory, Name: "Invoice overdue",
		Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00", "Due", "12 December 2026"), Keep: []string{"Number"},
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Invoice {{.Number}} is overdue", "{{.Amount}} was due on {{.Due}}."),
			notifications.Email: say("Invoice {{.Number}} for {{.Team}} is overdue", `Hello {{.Name}},

{{.Amount}} of invoice {{.Number}} for the team {{.Team}} was due on {{.Due}}.

If you have paid already, there is nothing to do until it is recorded:

{{.Link}}`),
		}},
	{Event: NewsInvoiceCancelled, Category: NewsCategory, Name: "Invoice cancelled", Variables: notifications.TeamVars("Number", "INV-2026-000001"),
		Keep: []string{"Number"},
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Invoice {{.Number}} was cancelled", "Nothing is owed on it."),
			notifications.Email: say("Invoice {{.Number}} for {{.Team}} was cancelled", `Hello {{.Name}},

Invoice {{.Number}} for the team {{.Team}} was cancelled. Nothing is owed on it:

{{.Link}}`),
		}},
	{Event: NewsPaymentReceived, Category: NewsCategory, Name: "Payment received",
		Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00", "Outstanding", "USD 0.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Payment received for {{.Number}}", "{{.Amount}} received. {{.Outstanding}} is left to pay."),
			notifications.Email: say("Payment received for invoice {{.Number}}", `Hello {{.Name}},

{{.Amount}} was received for invoice {{.Number}} of the team {{.Team}}. {{.Outstanding}} is left to pay:

{{.Link}}`),
		}},
	{Event: NewsPaymentFailed, Category: NewsCategory, Name: "Payment failed", Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("A payment for {{.Number}} failed", "{{.Amount}} was not received."),
			notifications.Email: say("A payment for invoice {{.Number}} failed", `Hello {{.Name}},

A payment of {{.Amount}} for invoice {{.Number}} of the team {{.Team}} was not received:

{{.Link}}`),
		}},
	{Event: NewsPaymentRefunded, Category: NewsCategory, Name: "Payment refunded", Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("Refund for {{.Number}}", "{{.Amount}} was refunded."),
			notifications.Email: say("Refund for invoice {{.Number}}", `Hello {{.Name}},

{{.Amount}} was refunded on invoice {{.Number}} of the team {{.Team}}:

{{.Link}}`),
		}},
	{Event: NewsPaymentCancelled, Category: NewsCategory, Name: "Payment record cancelled", Variables: notifications.TeamVars("Number", "INV-2026-000001", "Amount", "USD 49.00"),
		Wordings: map[notifications.Channel]notifications.Wording{
			notifications.InApp: say("A record on {{.Number}} was corrected", "A record of {{.Amount}} was cancelled."),
			notifications.Email: say("A record on invoice {{.Number}} was corrected", `Hello {{.Name}},

A record of {{.Amount}} on invoice {{.Number}} of the team {{.Team}} was cancelled, as it was made in error:

{{.Link}}`),
		}},
}
