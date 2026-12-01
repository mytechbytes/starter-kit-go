package app_test

import (
	"net/http"
	"testing"
)

type razorMandate struct {
	ID, CustomerID, Status, PaymentID, CardID string
	asked                                     map[string]any
}

type razorOrder struct {
	ID       string
	Amount   float64
	Currency string
	Receipt  string
	Payments []object
}

// serveSaved answers what Razorpay answers about saved cards, as its documentation describes the addresses used.
func (z *razor) serveSaved(r *http.Request, parts []string, in map[string]any, answer func(int, any), reject func(string)) bool {
	path := func(want ...string) bool {
		if len(parts) != len(want)+1 {
			return false
		}
		for i, part := range want {
			if part != "*" && parts[i+1] != part {
				return false
			}
		}
		return true
	}
	switch {
	case r.Method == "POST" && path("subscription_registration", "auth_links"):
		m := &razorMandate{ID: z.next("inv"), CustomerID: z.next("cust"), Status: "issued", asked: in}
		z.mandates[m.ID] = m
		answer(200, object{"id": m.ID, "customer_id": m.CustomerID, "short_url": "https://rzp.test/" + m.ID, "status": m.Status})
	case r.Method == "GET" && path("invoices", "*"):
		m := z.mandates[parts[2]]
		if m == nil {
			reject("The id provided does not exist")
			return true
		}
		answer(200, object{"id": m.ID, "status": m.Status, "payment_id": m.PaymentID})
	case r.Method == "GET" && path("payments", "*"):
		for _, m := range z.mandates {
			if m.PaymentID == parts[2] {
				answer(200, object{"id": m.PaymentID, "token_id": m.CardID})
				return true
			}
		}
		reject("The id provided does not exist")
	case path("customers", "*", "tokens", "*"):
		status, known := z.cards[parts[4]]
		switch {
		case !known:
			reject("The id provided does not exist")
		case r.Method == "DELETE":
			delete(z.cards, parts[4])
			answer(200, object{"deleted": true})
		default:
			answer(200, object{"id": parts[4], "card": object{"network": "Visa", "last4": "1111"},
				"recurring_details": object{"status": status}})
		}
	case r.Method == "POST" && path("orders"):
		o := &razorOrder{ID: z.next("order"), Amount: in["amount"].(float64), Currency: in["currency"].(string), Receipt: in["receipt"].(string)}
		z.orders[o.ID] = o
		answer(200, object{"id": o.ID, "status": "created"})
	case r.Method == "POST" && path("payments", "create", "recurring"):
		o := z.orders[in["order_id"].(string)]
		if z.refuseDebit != "" || o == nil || z.cards[in["token"].(string)] != "confirmed" || in["amount"] != o.Amount || in["recurring"] != true {
			reject("the payment could not be made: " + z.refuseDebit)
			return true
		}
		z.debits++
		id := z.next("pay")
		o.Payments = append(o.Payments, object{"id": id, "amount": o.Amount, "currency": o.Currency, "status": z.debitsAre})
		if z.lose {
			answer(502, object{})
			return true
		}
		answer(200, object{"razorpay_payment_id": id})
	case r.Method == "GET" && path("orders", "*", "payments"):
		o := z.orders[parts[2]]
		if o == nil {
			reject("The id provided does not exist")
			return true
		}
		items := append([]object{}, o.Payments...)
		answer(200, object{"entity": "collection", "count": len(items), "items": items})
	default:
		return false
	}
	return true
}

// saveCard has the payer save a card on the newest page, which the bank then agrees to. It returns the page.
func (z *razor) saveCard(t *testing.T) *razorMandate {
	t.Helper()
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, m := range z.mandates {
		if m.Status == "issued" {
			m.Status, m.PaymentID, m.CardID = "paid", z.next("pay"), z.next("token")
			z.cards[m.CardID] = "confirmed"
			return m
		}
	}
	t.Fatal("no page waits for a card")
	return nil
}

// decide says what became of the payments of every order.
func (z *razor) decide(status string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, o := range z.orders {
		for _, p := range o.Payments {
			if p["status"] == "created" {
				p["status"] = status
			}
		}
	}
}
