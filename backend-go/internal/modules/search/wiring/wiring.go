// Package wiring makes search a module of the application.
package wiring

import (
	"github.com/go-chi/chi/v5"

	"starterkit/internal/module"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/search"
	"starterkit/internal/modules/search/postgres"
)

// Module is search: finding people, teams and records by what they are called.
func Module() module.Module {
	return module.Module{Name: "search", Words: search.Words(), OpenAPI: search.OpenAPI, Make: build}
}

func build(core module.Core) (module.Parts, error) {
	service := &search.Service{
		Repository: postgres.NewRepository(core.DB), Access: core.Authorizer, Limiter: core.Limiter,
		// What other modules let be searched for, asked while serving: by then every one of them is made.
		Kinds: func() []search.Kind {
			var out []search.Kind
			for _, part := range core.Added() {
				for _, kind := range part.Searches {
					out = append(out, search.Kind(kind))
				}
			}
			return out
		},
	}
	return module.Parts{Routes: func(r chi.Router, with module.Routing) {
		search.Handler{Service: service, Responder: with.Responder}.Routes(r, auth.RequireSignedIn(with.Responder))
	}}, nil
}
