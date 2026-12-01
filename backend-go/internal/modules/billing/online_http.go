package billing

import (
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// CheckoutResponse is an attempt to pay online, as the team that made it sees it.
type CheckoutResponse struct {
	ID          uuid.UUID      `json:"id"`
	InvoiceID   uuid.UUID      `json:"invoiceId"`
	Status      CheckoutStatus `json:"status"`
	AmountMinor int64          `json:"amountMinor"`
	Currency    string         `json:"currency"`
}

// UnappliedResponse is money received that is on no invoice.
type UnappliedResponse struct {
	ID                uuid.UUID      `json:"id"`
	InvoiceID         uuid.UUID      `json:"invoiceId"`
	InvoiceNumber     string         `json:"invoiceNumber"`
	TeamID            uuid.UUID      `json:"teamId"`
	TeamName          string         `json:"teamName"`
	Status            CheckoutStatus `json:"status"`
	AmountMinor       int64          `json:"amountMinor"`
	Currency          string         `json:"currency"`
	Provider          string         `json:"provider"`
	ProviderPaymentID string         `json:"providerPaymentId"`
	// Note says why it is on no invoice, or why it could not be given back.
	Note       string    `json:"note"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// Online says whether money can be taken online.
type Online struct {
	// Provider is empty where none is set up.
	Provider string `json:"provider"`
	// CallbackURL is the address the provider is to be given for its news.
	CallbackURL string `json:"callbackUrl"`
}

// PublicRoutes adds the address a payment provider posts its news to. It needs no sign-in: the news is signed.
func (h Handler) PublicRoutes(r chi.Router) {
	r.Post("/billing/{provider}/callback", h.Responder.Handle(h.callback))
}

func (h Handler) callback(w http.ResponseWriter, r *http.Request) error {
	if name := h.Service.ProviderName(); name == "" || chi.URLParam(r, "provider") != name {
		return httpx.NotFound()
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.BadRequest("The request could not be read.")
	}
	if err := h.Service.Callback(r.Context(), r.Header, body); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func checkoutResponse(c Checkout) CheckoutResponse {
	return CheckoutResponse{ID: c.ID, InvoiceID: c.InvoiceID, Status: c.Status, AmountMinor: c.AmountMinor, Currency: c.Currency}
}

func (h Handler) pay(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	invoice, err := pathID(r, "invoiceId")
	if err != nil {
		return err
	}
	checkout, err := h.Service.Pay(r.Context(), access.TeamID, invoice)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"checkoutId": checkout.ID, "url": checkout.URL})
	return nil
}

func (h Handler) check(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "checkoutId")
	if err != nil {
		return err
	}
	checkout, err := h.Service.Check(r.Context(), access.TeamID, id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, checkoutResponse(checkout))
	return nil
}

func (h Handler) unapplied(w http.ResponseWriter, r *http.Request) error {
	found, err := h.Service.Unapplied(r.Context())
	if err != nil {
		return err
	}
	items := make([]UnappliedResponse, len(found))
	for i, u := range found {
		items[i] = UnappliedResponse{
			ID: u.ID, InvoiceID: u.InvoiceID, InvoiceNumber: u.InvoiceNumber, TeamID: u.TeamID, TeamName: u.TeamName,
			Status: u.Status, AmountMinor: *u.ReceivedMinor, Currency: *u.ReceivedCurrency, Provider: u.Provider,
			ProviderPaymentID: *u.ProviderPaymentID, Note: u.Note, ReceivedAt: *u.ReceivedAt,
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h Handler) giveBack(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "checkoutId")
	if err != nil {
		return err
	}
	if err := h.Service.Return(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
