// Package wiring makes the getting-started checklists a module of the application.
package wiring

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/onboarding"
	"starterkit/internal/modules/onboarding/postgres"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/users"
)

// Module is the checklists of what is left to do after joining, for a person and for a team.
func Module() module.Module {
	return module.Module{
		Name: "onboarding", Migrations: onboarding.Migrations(), Words: onboarding.Words(), OpenAPI: onboarding.OpenAPI,
		Make: build,
	}
}

func build(core module.Core) (module.Parts, error) {
	service := &onboarding.Service{
		Repository: postgres.NewRepository(core.DB),
		Person: newcomer{
			users: core.Users, fields: core.ProfileFields, factors: core.Factors, auth: core.Auth,
			authorizer: core.Authorizer, features: core.Features,
		},
	}
	return module.Parts{
		Routes: func(r chi.Router, with module.Routing) {
			handler := onboarding.Handler{Service: service, Responder: with.Responder, Guard: with.Guard}
			handler.Routes(r, with.Guard.Require("own:profile.profile.read"), with.Guard.Require("own:profile.profile.update"))
		},
		Export: []users.Section{{Name: "hiddenChecklists", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			hidden, err := service.Dismissals(ctx, id)
			out := make([]map[string]any, len(hidden))
			for i, d := range hidden {
				out[i] = map[string]any{"teamId": d.TeamID, "hiddenAt": d.At}
			}
			return out, err
		}}},
	}, nil
}

// newcomer answers what a person's first-run checklist asks, from the modules that know.
type newcomer struct {
	users      *users.Service
	fields     users.ProfileFields
	factors    *security.Factors
	auth       *auth.Service
	authorizer *rbac.Authorizer
	features   *features.Service
}

// ProfileComplete implements onboarding.Person.
func (n newcomer) ProfileComplete(ctx context.Context, id uuid.UUID) (bool, error) {
	account, err := n.users.Get(ctx, id)
	if err != nil {
		return false, err
	}
	profile, err := n.users.Profile(ctx, id)
	if err != nil {
		return false, err
	}
	fields, err := n.fields.ProfileFields(ctx)
	if err != nil {
		return false, err
	}
	return users.CompletionOf(account, profile, fields).Percent == 100, nil
}

// Protected implements onboarding.Person.
func (n newcomer) Protected(ctx context.Context, id uuid.UUID) (bool, error) {
	factor, err := n.factors.Status(ctx, id)
	if err != nil || factor.Enabled {
		return factor.Enabled, err
	}
	passkeys, err := n.auth.PasskeysOf(ctx, id)
	return len(passkeys) > 0, err
}

// MayCreateTeams implements onboarding.Person.
func (n newcomer) MayCreateTeams(ctx context.Context, id uuid.UUID) (bool, error) {
	on, err := n.features.Enabled(ctx, features.TeamCreation)
	if err != nil || !on {
		return false, err
	}
	return n.authorizer.Allowed(ctx, id, teams.CreateTeams)
}
