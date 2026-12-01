// Package wiring makes API keys and webhooks a module of the application.
package wiring

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/integrations"
	"starterkit/internal/modules/integrations/apikeys"
	apikeyspg "starterkit/internal/modules/integrations/apikeys/postgres"
	"starterkit/internal/modules/integrations/webhooks"
	webhookspg "starterkit/internal/modules/integrations/webhooks/postgres"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
)

const (
	// How often the worker sends the webhooks that are due.
	sendEvery = 2 * time.Second
	// How long a delivery stays in a webhook's list.
	keepDeliveries = 30 * 24 * time.Hour
)

// Module is API keys and webhooks.
func Module() module.Module {
	return module.Module{
		Name:       "integrations",
		Migrations: integrations.Migrations(),
		Words:      integrations.Words(),
		OpenAPI:    integrations.OpenAPI,
		Activity: map[string]string{
			"integration.key_created":             "created an API key",
			"integration.key_revoked":             "revoked an API key",
			"integration.webhook_added":           "added a webhook",
			"integration.webhook_changed":         "changed a webhook",
			"integration.webhook_secret_replaced": "replaced a webhook's secret",
			"integration.webhook_removed":         "removed a webhook",
		},
		Flags: []features.Definition{{
			Key: integrations.Flag, Name: "API keys and webhooks",
			Description: "Programs calling the API with a team's key, and messages to other systems. While off, keys are refused and nothing is sent.",
		}},
		Reencrypt: func(db *database.DB, box secrets.Box) []module.Resealing {
			hooks := &webhooks.Service{Repository: webhookspg.NewRepository(db), Box: box}
			return []module.Resealing{{Name: "webhook secrets", Reseal: hooks.Reseal}}
		},
		Make: build,
	}
}

func build(core module.Core) (module.Parts, error) {
	hooks := &webhooks.Service{
		TX: core.DB, Repository: webhookspg.NewRepository(core.DB), Teams: core.Teams, Access: core.Authorizer,
		Auditor: core.Audit, Features: core.Features, Plans: core.Plans, Box: core.Box, Insecure: core.Config.WebhooksAllowPrivate,
		Offered: core.Programs,
	}
	// Whatever is recorded about a team is offered to its webhooks, in the same transaction.
	core.Audit.OnRecord(hooks.Heard)
	keys := &apikeys.Service{
		TX: core.DB, Repository: apikeyspg.NewRepository(core.DB), Teams: core.Teams, Access: core.Authorizer,
		Catalogue: core.TeamCatalogue, Plans: core.Plans, Auditor: core.Audit, Limiter: core.Limiter, Features: core.Features, Offered: core.Programs,
	}
	sender := webhooks.NewSender(hooks, core.Logger, func(result string) { core.Metrics.Message("webhook", result) })
	return module.Parts{
		Routes: func(r chi.Router, with module.Routing) {
			on := with.WhileOn(integrations.Flag)
			apikeys.Handler{Service: keys, Proof: core.Auth, Responder: with.Responder, Guard: with.Guard}.Routes(r, on)
			webhooks.Handler{Service: hooks, Proof: core.Auth, Responder: with.Responder, Guard: with.Guard}.Routes(r, on)
		},
		Authenticate: func(others auth.Authenticator) auth.Authenticator { return withKeys{keys: keys, others: others} },
		Admit: func(responder httpx.Responder, route func(*http.Request) string) func(http.Handler) http.Handler {
			return apikeys.Only(responder, route, apikeys.Reachable(core.Programs))
		},
		Credential: func(r *http.Request) bool { return apikeys.FromRequest(r) != "" },
		Jobs:       []module.Job{{Name: "webhooks", Failure: "could not send webhooks", Every: sendEvery, Run: sender.Send}},
		Prune:      []module.Pruning{{Name: "webhook deliveries", Keep: keepDeliveries, Remove: hooks.Prune}},
		Counts: map[string]func(context.Context, uuid.UUID) (int, error){
			"apiKeys": keys.Repository.Live,
			"webhooks": func(ctx context.Context, teamID uuid.UUID) (int, error) {
				listed, err := hooks.Repository.List(ctx, teamID)
				return len(listed), err
			},
		},
	}, nil
}

// withKeys recognises a program by the API key it brings, and anyone else as others does. A request that brings a key
// is judged by the key alone: its cookies, if it has any, say nothing.
type withKeys struct {
	keys   *apikeys.Service
	others auth.Authenticator
}

// Authenticate implements auth.Authenticator.
func (w withKeys) Authenticate(r *http.Request) (principal.Principal, error) {
	if token := apikeys.FromRequest(r); token != "" {
		return w.keys.Authenticate(r.Context(), token)
	}
	return w.others.Authenticate(r)
}

// ClearSupport passes on to others what auth.Authenticate asks when a view of an account has ended.
func (w withKeys) ClearSupport(rw http.ResponseWriter) {
	if views, ok := w.others.(interface{ ClearSupport(http.ResponseWriter) }); ok {
		views.ClearSupport(rw)
	}
}
