// Package wiring makes announcements a module of the application.
package wiring

import (
	"context"
	"errors"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/announcements"
	"starterkit/internal/modules/announcements/postgres"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
)

// Module is announcements: notices to everyone, or to those with a role.
func Module() module.Module {
	return module.Module{
		Name:       "announcements",
		Migrations: announcements.Migrations(),
		Words:      announcements.Words(),
		OpenAPI:    announcements.OpenAPI,
		Activity: map[string]string{
			"announcement.published": "published an announcement",
			"announcement.changed":   "changed an announcement",
			"announcement.removed":   "removed an announcement",
		},
		Make: build,
	}
}

func build(core module.Core) (module.Parts, error) {
	service := &announcements.Service{
		TX: core.DB, Repository: postgres.NewRepository(core.DB), Roles: platformRoles{core.Authorizer, core.Roles},
		Languages: core.Languages, Auditor: core.Audit,
	}
	return module.Parts{Routes: func(r chi.Router, with module.Routing) {
		handler := announcements.Handler{Service: service, Responder: with.Responder}
		handler.Routes(r, auth.RequireSignedIn(with.Responder))
		handler.AdminRoutes(r, with.Guard.Require(announcements.Read), with.Guard.Require(announcements.Update))
	}}, nil
}

// platformRoles tells announcements about the roles users hold.
type platformRoles struct {
	*rbac.Authorizer
	roles *rbac.RoleAdmin
}

// IsPlatformRole implements announcements.Roles.
func (p platformRoles) IsPlatformRole(ctx context.Context, id uuid.UUID) (bool, error) {
	role, err := p.roles.Find(ctx, id)
	var refusal *httpx.Error
	if errors.As(err, &refusal) && refusal.Code == httpx.CodeNotFound {
		return false, nil
	}
	return err == nil && role.Scope == rbac.Platform, err
}
