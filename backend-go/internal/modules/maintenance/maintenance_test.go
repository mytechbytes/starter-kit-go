package maintenance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

type stored struct{ state State }

func (s *stored) Lock(context.Context) error            { return nil }
func (s *stored) Get(context.Context) (State, error)    { return s.state, nil }
func (s *stored) Save(_ context.Context, n State) error { s.state = n; return nil }

type allows map[uuid.UUID]bool

func (a allows) Allowed(_ context.Context, id uuid.UUID, p rbac.Permission) (bool, error) {
	return a[id] && p == Bypass, nil
}

func TestTheGate(t *testing.T) {
	admin, person := uuid.New(), uuid.New()
	repository := &stored{}
	service := NewService(nil, repository, nil, nil, allows{admin: true})
	gate := service.Gate(httpx.Responder{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	ask := func(method, path string, who *principal.Principal) int {
		r := httptest.NewRequest(method, path, nil)
		if who != nil {
			r = r.WithContext(principal.With(r.Context(), *who))
		}
		w := httptest.NewRecorder()
		gate.ServeHTTP(w, r)
		return w.Code
	}
	as := func(id uuid.UUID) *principal.Principal { return &principal.Principal{UserID: id} }
	viewing := &principal.Principal{UserID: admin, Impersonator: &principal.Impersonator{UserID: admin, Until: time.Now()}}

	if got := ask("POST", "/api/v1/teams", as(person)); got != 204 {
		t.Errorf("off: %d", got)
	}
	repository.state = State{Enabled: true}
	service.Forget()
	for _, c := range []struct {
		method, path string
		who          *principal.Principal
		want         int
	}{
		{"GET", "/api/v1/teams", as(person), 204},
		{"HEAD", "/api/v1/teams", nil, 204},
		{"POST", "/api/v1/teams", as(person), 503},
		{"PUT", "/api/v1/profile/language", as(person), 503},
		{"PATCH", "/api/v1/profile", as(person), 503},
		{"DELETE", "/api/v1/teams/x", as(person), 503},
		{"POST", "/api/v1/auth/register", nil, 503},
		{"POST", "/api/v1/auth/password/forgot", nil, 503},
		{"POST", "/api/v1/auth/login", nil, 204},
		{"POST", "/api/v1/auth/mfa/verify", nil, 204},
		{"POST", "/api/v1/auth/logout", as(person), 204},
		{"POST", "/api/v1/errors", nil, 204},
		{"PUT", "/api/v1/admin/maintenance", as(person), 204},
		{"POST", "/api/v1/teams", as(admin), 204},
		// An administrator looking as someone else is that person here, and no more.
		{"POST", "/api/v1/teams", viewing, 503},
	} {
		if got := ask(c.method, c.path, c.who); got != c.want {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, got, c.want)
		}
	}
}
