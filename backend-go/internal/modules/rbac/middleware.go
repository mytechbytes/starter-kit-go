package rbac

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// TeamParam is the name a route gives the team in its path: /teams/{teamId}.
const TeamParam = "teamId"

// TeamAccess is the team a request was allowed into. Handlers use this team and no other.
type TeamAccess struct {
	TeamID      uuid.UUID
	Permissions Set
}

type teamKey struct{}

// TeamFrom returns the team admitted by RequireTeam.
func TeamFrom(ctx context.Context) (TeamAccess, bool) {
	access, ok := ctx.Value(teamKey{}).(TeamAccess)
	return access, ok
}

// Guard makes the middleware that stands before handlers.
type Guard struct {
	Authorizer *Authorizer
	Responder  httpx.Responder
}

// Require admits callers holding a platform or own permission. Naming a team permission is a mistake in the program,
// found when routes are built.
func (g Guard) Require(permission Permission) func(http.Handler) http.Handler {
	if !permission.Valid() || permission.Scope() == Team {
		panic(fmt.Sprintf("rbac: Require cannot guard with %q", permission))
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			caller, ok := principal.From(r.Context())
			if !ok {
				g.Responder.Fail(w, r, httpx.Unauthorized())
				return
			}
			allowed, err := g.Authorizer.Allowed(r.Context(), caller.UserID, permission)
			switch {
			case err != nil:
				g.Responder.Fail(w, r, err)
			case !allowed:
				g.Responder.Fail(w, r, httpx.Forbidden())
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

// RequireTeam admits active members of the team in the path who hold the permission there. Anyone else is told there is
// nothing at the address; a member without the permission is told they may not.
func (g Guard) RequireTeam(permission Permission) func(http.Handler) http.Handler {
	if !permission.Valid() || permission.Scope() != Team {
		panic(fmt.Sprintf("rbac: RequireTeam cannot guard with %q", permission))
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			caller, ok := principal.From(r.Context())
			if !ok {
				g.Responder.Fail(w, r, httpx.Unauthorized())
				return
			}
			teamID, err := uuid.Parse(chi.URLParam(r, TeamParam))
			if err != nil {
				g.Responder.Fail(w, r, httpx.NotFound())
				return
			}
			held, err := g.Authorizer.TeamPermissions(r.Context(), caller.UserID, teamID)
			if errors.Is(err, ErrNotMember) {
				g.Responder.Fail(w, r, httpx.NotFound())
				return
			}
			if err != nil {
				g.Responder.Fail(w, r, err)
				return
			}
			access := TeamAccess{TeamID: teamID, Permissions: NewSet(held)}
			if !access.Permissions.Has(permission) {
				g.Responder.Fail(w, r, httpx.Forbidden())
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), teamKey{}, access)))
		})
	}
}
