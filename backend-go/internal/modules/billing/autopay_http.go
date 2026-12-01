package billing

import (
	"net/http"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// MethodResponse is a saved card, or one being saved. The page to save it on is given only to those who may save one.
type MethodResponse struct {
	Status         MethodStatus `json:"status"`
	Label          string       `json:"label"`
	MaxAmountMinor int64        `json:"maxAmountMinor"`
	Currency       string       `json:"currency"`
	URL            string       `json:"url"`
	// Note says why a card could not be saved, or stopped working.
	Note string `json:"note"`
}

// AutopayResponse is how a team pays by itself.
type AutopayResponse struct {
	// Available says a card can be saved; Mine is the one in use, and Waiting one being saved or that failed.
	Available bool            `json:"available"`
	Active    *MethodResponse `json:"active"`
	Waiting   *MethodResponse `json:"waiting"`
}

func (h Handler) answerAutopay(w http.ResponseWriter, r *http.Request, teamID uuid.UUID, mayChange bool) error {
	active, waiting, err := h.Service.Autopay(r.Context(), teamID)
	if err != nil {
		return err
	}
	shown := func(m *Method) *MethodResponse {
		if m == nil {
			return nil
		}
		out := &MethodResponse{Status: m.Status, Label: m.Label, MaxAmountMinor: m.MaxMinor, Currency: m.Currency, Note: m.Note}
		if mayChange {
			out.URL = m.URL
		}
		return out
	}
	httpx.JSON(w, http.StatusOK, AutopayResponse{Available: h.Service.AutopayAvailable(), Active: shown(active), Waiting: shown(waiting)})
	return nil
}

func (h Handler) autopay(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	return h.answerAutopay(w, r, access.TeamID, access.Permissions.Has(UpdateDetails))
}

func (h Handler) startAutopay(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	var input struct {
		Contact        string `json:"contact"`
		MaxAmountMinor int64  `json:"maxAmountMinor"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	method, err := h.Service.StartAutopay(r.Context(), access.TeamID, NewMandate{Contact: input.Contact, MaxMinor: input.MaxAmountMinor})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"url": method.URL})
	return nil
}

func (h Handler) checkAutopay(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	if err := h.Service.CheckAutopay(r.Context(), access.TeamID); err != nil {
		return err
	}
	return h.answerAutopay(w, r, access.TeamID, access.Permissions.Has(UpdateDetails))
}

func (h Handler) removeAutopay(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	if err := h.Service.RemoveAutopay(r.Context(), access.TeamID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
