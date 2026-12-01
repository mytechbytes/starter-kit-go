package billing

import (
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// states lists the places India's GST names, for choosing where a party is.
func (h Handler) states(w http.ResponseWriter, _ *http.Request) error {
	httpx.JSON(w, http.StatusOK, map[string]any{"items": States})
	return nil
}

func (h Handler) details(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	d, err := h.Service.Details(r.Context(), access.TeamID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, DetailsResponse(d))
	return nil
}

func (h Handler) saveDetails(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	var input DetailsResponse
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	saved, err := h.Service.SaveDetails(r.Context(), access.TeamID, Details(input))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, DetailsResponse(saved))
	return nil
}

func (h Handler) teamCreditNotePDF(w http.ResponseWriter, r *http.Request) error {
	access, err := admitted(r)
	if err != nil {
		return err
	}
	return h.sendCreditNote(w, r, &access.TeamID)
}

func (h Handler) creditNotePDF(w http.ResponseWriter, r *http.Request) error {
	return h.sendCreditNote(w, r, nil)
}

func (h Handler) sendCreditNote(w http.ResponseWriter, r *http.Request, teamID *uuid.UUID) error {
	id, err := pathID(r, "creditNoteId")
	if err != nil {
		return err
	}
	note, err := h.Service.CreditNote(r.Context(), teamID, id)
	if err != nil {
		return err
	}
	words, err := h.words(r)
	if err != nil {
		return err
	}
	data, err := CreditNotePDF(note, words)
	if err != nil {
		return err
	}
	sendPDF(w, note.Number+".pdf", data)
	return nil
}

// sendPDF sends a document as a file to keep.
func sendPDF(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	// The status is sent already; a failure here means the caller has gone.
	_, _ = w.Write(data)
}
