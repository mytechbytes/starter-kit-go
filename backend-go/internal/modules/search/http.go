package search

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// Handler answers the address of search.
type Handler struct {
	Service   *Service
	Responder httpx.Responder
}

type personResponse struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Phone string    `json:"phone"`
	// TeamID, MemberID and TeamName are given where the person is opened as a member of a team.
	TeamID   *uuid.UUID `json:"teamId"`
	MemberID *uuid.UUID `json:"memberId"`
	TeamName string     `json:"teamName"`
}

type teamResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	OwnerName string    `json:"ownerName"`
	Personal  bool      `json:"personal"`
	Archived  bool      `json:"archived"`
	// Administration says the team is opened in administration, and not as one's own.
	Administration bool `json:"administration"`
}

// Routes adds the address, for people signed in: what each finds depends on what they may see.
func (h Handler) Routes(r chi.Router, signedIn func(http.Handler) http.Handler) {
	r.With(signedIn).Get("/search", h.Responder.Handle(h.find))
}

func (h Handler) find(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	found, err := h.Service.Find(r.Context(), who.UserID, r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	people := make([]personResponse, len(found.People))
	for i, p := range found.People {
		people[i] = personResponse(p)
	}
	teams := make([]teamResponse, len(found.Teams))
	for i, t := range found.Teams {
		teams[i] = teamResponse{
			ID: t.ID, Name: t.Name, OwnerName: t.OwnerName, Personal: t.Personal, Archived: t.Archived, Administration: found.AllTeams,
		}
	}
	answer := map[string]any{"people": people, "teams": teams}
	for _, key := range h.Service.Keys() {
		answer[key] = append([]any{}, found.More[key]...)
	}
	httpx.JSON(w, http.StatusOK, answer)
	return nil
}
