package __name__

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/platform/httpx"
)

// Handler answers the module's addresses.
type Handler struct {
	Responder httpx.Responder
}

type greeting struct {
	Module string `json:"module"`
}

// Routes adds the addresses, for people signed in.
func (h Handler) Routes(r chi.Router, signedIn func(http.Handler) http.Handler) {
	r.With(signedIn).Get("/__name__", h.Responder.Handle(h.greet))
}

func (h Handler) greet(w http.ResponseWriter, _ *http.Request) error {
	httpx.JSON(w, http.StatusOK, greeting{Module: "__name__"})
	return nil
}
