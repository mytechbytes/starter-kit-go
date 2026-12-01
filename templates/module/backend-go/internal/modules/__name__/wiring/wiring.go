// Package wiring makes __name__ a module of the application.
package wiring

import (
	"github.com/go-chi/chi/v5"

	"starterkit/internal/module"
	"starterkit/internal/modules/auth"

	// The module's own, apart so that the list stays in order whatever it is called.
	"starterkit/internal/modules/__name__"
)

// Module is __name__.
func Module() module.Module {
	return module.Module{Name: "__name__", Words: __name__.Words(), OpenAPI: __name__.OpenAPI, Make: build}
}

func build(module.Core) (module.Parts, error) {
	return module.Parts{Routes: func(r chi.Router, with module.Routing) {
		__name__.Handler{Responder: with.Responder}.Routes(r, auth.RequireSignedIn(with.Responder))
	}}, nil
}
