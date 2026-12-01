package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/module"
	"starterkit/internal/modules/admin"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/translations"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/health"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/middleware"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/requestmeta"
)

const (
	maxBodyBytes   = 1 << 20
	requestTimeout = 30 * time.Second
	readyTimeout   = 3 * time.Second
)

// RouterOptions is what the HTTP interface needs.
type RouterOptions struct {
	Config  config.Config
	Logger  *slog.Logger
	Modules Modules
	// Authenticator, if given, takes the place of the session cookies, for tests.
	Authenticator auth.Authenticator
	// Checks are what must work for the application to serve.
	Checks []health.Check
	// StreamHeartbeat, if given, takes the place of the pace of live connections, for tests.
	StreamHeartbeat time.Duration
}

// say puts a message of the server's into the language the request asks for.
func say(wordings *translations.Service) func(context.Context, string) string {
	return func(ctx context.Context, message string) string {
		if wordings == nil {
			return message
		}
		return wordings.Say(ctx, wordings.Choose(ctx, requestmeta.From(ctx).Accepts), message)
	}
}

// NewRouter builds every route. Add a new one to api/openapi.yaml as well.
func NewRouter(o RouterOptions) (chi.Router, error) {
	responder := httpx.Responder{Logger: o.Logger, Say: say(o.Modules.Translations)}
	crossOrigin, err := middleware.CrossOrigin(responder, o.Config.AppOrigin)
	if err != nil {
		return nil, fmt.Errorf("router: %w", err)
	}

	r := chi.NewRouter()
	r.Use(
		middleware.ClientIP(o.Config.TrustedProxies),
		middleware.RequestMeta,
		o.Modules.Tracer.HTTP,
		middleware.Log(o.Logger),
		o.Modules.Metrics.HTTP,
		middleware.Recover(responder),
		middleware.SecurityHeaders(o.Config.IsProduction()),
	)
	r.NotFound(responder.Handle(func(http.ResponseWriter, *http.Request) error { return httpx.NotFound() }))
	r.MethodNotAllowed(responder.Handle(func(http.ResponseWriter, *http.Request) error {
		return &httpx.Error{Status: http.StatusMethodNotAllowed, Code: httpx.CodeMethodNotAllowed, Message: "This address does not accept that method."}
	}))

	r.Get("/healthz", health.Live)
	r.Get("/readyz", health.Ready(o.Logger, readyTimeout, o.Checks...))

	authenticator := o.Authenticator
	if authenticator == nil {
		authenticator = security.Authenticator{Service: o.Modules.Sessions, Cookies: o.Modules.Cookies}
	}
	// A module may know callers of its own, such as a program that brings a key.
	for _, part := range o.Modules.Added {
		if part.Authenticate != nil {
			authenticator = part.Authenticate(authenticator)
		}
	}
	guard := rbac.Guard{Authorizer: o.Modules.Authorizer, Responder: responder}
	authHandler := auth.Handler{
		Service:     o.Modules.Auth,
		Access:      o.Modules.Authorizer,
		Memberships: o.Modules.Teams,
		Cookies:     o.Modules.Cookies,
		Responder:   responder,
		Guard:       guard,
		Modules:     o.Modules.Installed,
	}
	// What was done, in words: the core's actions and each module's.
	describe := users.Describer(o.Modules.Activity...)
	securityHandler := security.Handler{Service: o.Modules.Sessions, Events: o.Modules.Audit, Describe: describe}
	usersHandler := users.Handler{Describe: describe,
		Service: o.Modules.Users, Roles: o.Modules.Authorizer, Activity: o.Modules.Audit, Fields: o.Modules.Settings,
		Export: exportSections(o.Modules, securityHandler),
	}
	teamsHandler := teams.Handler{Service: o.Modules.Teams, Proof: o.Modules.Auth, Responder: responder, Guard: guard}
	teamRolesHandler := rbac.TeamRoleHandler{Service: o.Modules.TeamRoles, Responder: responder, Guard: guard}
	inboxHandler := notifications.Handler{
		Center: o.Modules.Center, Hub: o.Modules.Hub, SessionRuns: o.Modules.Sessions.Running, Responder: responder,
		Heartbeat:  o.StreamHeartbeat,
		DeviceName: func(agent string) string { return security.Describe(agent).Label() },
	}
	editor := o.Modules.Editor
	editor.Responder = responder
	var figures []admin.Figure
	for _, part := range o.Modules.Added {
		figures = append(figures, part.Figures...)
	}
	adminHandler := admin.Handler{
		People: o.Modules.People, Roles: o.Modules.RoleAdmin, Teams: o.Modules.Teams, Settings: o.Modules.Configuration,
		Dashboard: &admin.Dashboard{
			Reader: o.Modules.Reader, Access: o.Modules.Authorizer, Figures: figures,
			Monitor: monitor{checks: o.Checks, redis: o.Modules.Redis, reader: o.Modules.Reader},
		},
		Reader: o.Modules.Reader, Responder: responder, Guard: guard, Describe: describe,
		TeamRoles: o.Modules.RoleStore, Auditor: o.Modules.Audit, Cookies: o.Modules.Cookies, Groups: o.Modules.Groups,
		Categories: o.Modules.Categories,
	}
	wordingHandler := translations.Handler{
		Service: o.Modules.Translations, Defaults: o.Modules.Settings, Responder: responder,
		Guard: func(permission string) func(http.Handler) http.Handler {
			return guard.Require(rbac.Permission(permission))
		},
	}
	featureHandler := features.Handler{Service: o.Modules.Features, Responder: responder}
	// signedIn reads who is calling and then refuses what may not be asked for now.
	// who reads who is calling, and refuses a kind of caller what is not for it.
	who := chi.Middlewares{auth.Authenticate(authenticator, responder)}
	for _, part := range o.Modules.Added {
		if part.Admit != nil {
			who = append(who, part.Admit(responder, routePattern))
		}
	}
	who = append(who, auth.ViewOnly(responder))
	signedIn := slices.Clone(who)
	for _, part := range o.Modules.Added {
		if part.Gate != nil {
			signedIn = append(signedIn, part.Gate(responder))
		}
	}
	routing := module.Routing{
		Responder: responder, Guard: guard,
		WhileOn: func(key string) func(http.Handler) http.Handler { return o.Modules.Features.Require(key, responder) },
	}
	// whileOn lets a part of the application be reached only while its feature is switched on.
	whileOn := func(key string) func(http.Handler) http.Handler { return o.Modules.Features.Require(key, responder) }
	faults := browserFaults{
		limiter: ratelimit.New(o.Modules.Redis), reporter: o.Modules.Reporter, metrics: o.Modules.Metrics, logger: o.Logger,
	}
	limit := middleware.Limit(maxBodyBytes, requestTimeout)
	handle := responder.Handle

	r.Route("/api/v1", func(r chi.Router) {
		// Posted by another's system from its own site, so outside the cross-origin check: an identity provider after a
		// sign-in, and whatever a module hears from outside.
		r.Group(func(r chi.Router) {
			r.Use(limit)
			authHandler.CrossSiteRoutes(r)
			for _, part := range o.Modules.Added {
				if part.CrossSite != nil {
					part.CrossSite(r, routing)
				}
			}
		})

		r.Group(func(r chi.Router) {
			r.Use(exceptOwnProof(crossOrigin, o.Modules.Added))

			// A picture is larger than anything else that is sent.
			r.Group(func(r chi.Router) {
				r.Use(middleware.Limit(max(users.MaxUpload, teams.MaxUpload)+maxBodyBytes, requestTimeout))
				r.Use(signedIn...)
				r.With(guard.Require("own:profile.profile.update")).Post("/profile/avatar", handle(usersHandler.UploadPicture))
				teamsHandler.UploadRoutes(r)
			})

			// Stays open, so no limit on how long it takes.
			r.Group(func(r chi.Router) {
				r.Use(who...)
				inboxHandler.StreamRoute(r, guard.Require("own:notifications.notification.read"))
			})

			r.Group(func(r chi.Router) {
				r.Use(limit)
				r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
					_, _ = w.Write(o.Modules.Document)
				})
				authHandler.SessionRoutes(r)
				wordingHandler.PublicRoutes(r)
				featureHandler.PublicRoutes(r)
				for _, part := range o.Modules.Added {
					if part.Open != nil {
						part.Open(r, routing)
					}
				}
				r.Post("/errors", handle(faults.receive))

				r.Group(func(r chi.Router) {
					r.Use(signedIn...)
					authHandler.Routes(r)
					authHandler.AccountRoutes(r)
					mayCreateTeams := guard.Require(teams.CreateTeams)
					teamsHandler.Routes(r, auth.RequireSignedIn(responder), func(next http.Handler) http.Handler {
						return mayCreateTeams(whileOn(features.TeamCreation)(next))
					})
					teamRolesHandler.Routes(r)
					adminHandler.Routes(r)
					featureHandler.AdminRoutes(r, guard.Require(features.Read), guard.Require(features.Update))
					featureHandler.TeamRoutes(r, guard.RequireTeam(teams.ReadTeam))
					wordingHandler.AdminRoutes(r)
					for _, part := range o.Modules.Added {
						if part.Routes != nil {
							part.Routes(r, routing)
						}
					}
					inboxHandler.Routes(r, guard.Require("own:notifications.notification.read"),
						guard.Require("own:notifications.notification.update"))
					editor.Routes(r, guard.Require("platform:notifications.template.read"),
						guard.Require("platform:notifications.template.update"))

					// Add a permission guard to each route that needs one.
					readProfile := guard.Require("own:profile.profile.read")
					changeProfile := guard.Require("own:profile.profile.update")
					r.With(readProfile).Get("/profile", handle(usersHandler.Show))
					r.With(changeProfile).Patch("/profile", handle(usersHandler.Update))
					r.With(changeProfile).Put("/profile/language", handle(usersHandler.SetLanguage))
					r.With(changeProfile).Delete("/profile/avatar", handle(usersHandler.DeletePicture))
					r.With(readProfile).Get("/profile/activity", handle(usersHandler.OwnActivity))
					r.With(readProfile).Get("/profile/export", handle(usersHandler.Download))

					readSecurity := guard.Require("own:security.security.read")
					r.With(readSecurity).Get("/security/sessions", handle(securityHandler.ListSessions))
					r.With(guard.Require("own:security.security.update")).Delete("/security/sessions/{sessionId}", handle(securityHandler.RevokeSession))
					r.With(readSecurity).Get("/security/logins", handle(securityHandler.ListLogins))
					r.With(readSecurity).Get("/security/activity", handle(securityHandler.ListEvents))

					// Whose file it is decides who may see it.
					r.With(auth.RequireSignedIn(responder)).Get("/files/{fileId}", handle(o.Modules.Files.Serve))
				})
			})
		})
	})
	return r, nil
}

// exceptOwnProof leaves a check against other sites' requests out for a request that brings a module's kind of proof,
// such as an API key. Such a check is about what a browser sends by itself, and no browser adds that: another site
// cannot make one send the header without this application allowing it, which it never does.
func exceptOwnProof(check func(http.Handler) http.Handler, parts []module.Parts) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		checked := check(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slices.ContainsFunc(parts, func(p module.Parts) bool { return p.Credential != nil && p.Credential(r) }) {
				next.ServeHTTP(w, r)
				return
			}
			checked.ServeHTTP(w, r)
		})
	}
}

// routePattern is the pattern a request matched, such as /api/v1/teams/{teamId}.
func routePattern(r *http.Request) string {
	if context := chi.RouteContext(r.Context()); context != nil {
		return context.RoutePattern()
	}
	return ""
}
