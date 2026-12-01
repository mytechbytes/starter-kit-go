// Package wiring makes maintenance mode a module of the application.
package wiring

import (
	"context"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/module"
	"starterkit/internal/modules/maintenance"
	"starterkit/internal/modules/maintenance/postgres"
)

// topic is what instances tell each other under when the switch changes.
const topic = "maintenance"

// Module is maintenance mode: a switch that stops changes while the application is worked on.
func Module() module.Module {
	return module.Module{
		Name:       "maintenance",
		Migrations: maintenance.Migrations(),
		Words:      maintenance.Words(),
		OpenAPI:    maintenance.OpenAPI,
		Activity: map[string]string{
			"maintenance.started":        "switched maintenance mode on",
			"maintenance.ended":          "switched maintenance mode off",
			"maintenance.notice_changed": "changed the maintenance notice",
		},
		Make: build,
	}
}

func build(core module.Core) (module.Parts, error) {
	service := maintenance.NewService(core.DB, postgres.NewRepository(core.DB), core.Audit, core.Languages, core.Authorizer)
	// What is kept in memory, by every instance alike.
	service.OnChange(func(ctx context.Context) { core.Changes.Say(ctx, topic) })
	core.Changes.On(topic, service.Forget)
	handler := func(with module.Routing) maintenance.Handler {
		return maintenance.Handler{Service: service, Responder: with.Responder}
	}
	return module.Parts{
		Open: func(r chi.Router, with module.Routing) { handler(with).PublicRoutes(r) },
		Routes: func(r chi.Router, with module.Routing) {
			handler(with).AdminRoutes(r, with.Guard.Require(maintenance.Update))
		},
		Gate: service.Gate,
	}, nil
}
