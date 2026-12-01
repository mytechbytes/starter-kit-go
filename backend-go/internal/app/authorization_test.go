package app_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

const (
	readUsers    = rbac.Permission("platform:users.user.read")
	changeSystem = rbac.Permission("platform:settings.settings.update")
	readTeam     = rbac.Permission("team:teams.team.read")
	inviteMember = rbac.Permission("team:members.member.invite")
	deleteTeam   = rbac.Permission("team:teams.team.delete")
)

func TestWhatEachRoleMayDo(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	acme := w.team(t, "Acme")

	platform := map[string]map[rbac.Permission]bool{
		"superadmin@example.com": {readUsers: true, changeSystem: true},
		"admin@example.com":      {readUsers: true, changeSystem: false},
		"owner@example.com":      {readUsers: false, changeSystem: false},
	}
	for email, expected := range platform {
		for permission, want := range expected {
			got, err := w.modules.Authorizer.Allowed(ctx, w.user(t, email), permission)
			if err != nil || got != want {
				t.Errorf("%s %s = %v, %v; want %v", email, permission, got, err, want)
			}
		}
	}

	team := map[string][3]bool{ // read, invite, delete
		"owner@example.com":     {true, true, true},
		"teamadmin@example.com": {true, true, false},
		"member@example.com":    {true, false, false},
	}
	for email, want := range team {
		held, err := w.modules.Authorizer.TeamPermissions(ctx, w.user(t, email), acme)
		if err != nil {
			t.Fatalf("%s: %v", email, err)
		}
		set := rbac.NewSet(held)
		if got := [3]bool{set.Has(readTeam), set.Has(inviteMember), set.Has(deleteTeam)}; got != want {
			t.Errorf("%s: read, invite, delete = %v; want %v", email, got, want)
		}
	}

	if _, err := w.modules.Authorizer.Allowed(ctx, w.user(t, "owner@example.com"), readTeam); err == nil {
		t.Error("a team permission was answered without naming a team")
	}
}

func TestTeamsAreIsolated(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	acme, globex := w.team(t, "Acme"), w.team(t, "Globex")

	outside := func(who string, team uuid.UUID, why string) {
		t.Helper()
		held, err := w.modules.Authorizer.TeamPermissions(ctx, w.user(t, who), team)
		if !errors.Is(err, rbac.ErrNotMember) || len(held) != 0 {
			t.Errorf("%s: %s: got %v, %v; want ErrNotMember", why, who, held, err)
		}
	}
	outside("owner@example.com", globex, "owning one team gives nothing in another")
	outside("outsider@example.com", acme, "and the other way round")
	outside("superadmin@example.com", acme, "a platform role does not open a team")
	outside("owner@example.com", uuid.New(), "a team that does not exist looks the same")

	// The same person holds a different role in each team.
	if err := w.modules.Teams.AddMember(ctx, globex, w.user(t, "owner@example.com"), w.role(t, "member"), nil); err != nil {
		t.Fatal(err)
	}
	held, err := w.modules.Authorizer.TeamPermissions(ctx, w.user(t, "owner@example.com"), globex)
	if err != nil {
		t.Fatal(err)
	}
	if rbac.NewSet(held).Has(deleteTeam) {
		t.Error("the owner's role in Acme leaked into Globex")
	}
}

func TestAccessEndsAtOnce(t *testing.T) {
	cases := []struct {
		name, change string
		platformToo  bool
	}{
		{"membership suspended", `UPDATE team_members SET status = 'suspended' WHERE user_id = $1`, false},
		{"membership removed", `UPDATE team_members SET status = 'removed' WHERE user_id = $1`, false},
		{"team deleted", `UPDATE teams SET deleted_at = now() WHERE id IN (SELECT team_id FROM team_members WHERE user_id = $1)`, false},
		{"account suspended", `UPDATE users SET status = 'suspended' WHERE id = $1`, true},
		{"account deactivated", `UPDATE users SET status = 'deactivated' WHERE id = $1`, true},
		{"account deleted", `UPDATE users SET deleted_at = now() WHERE id = $1`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := seeded(t)
			ctx := context.Background()
			user, acme := w.user(t, "teamadmin@example.com"), w.team(t, "Acme")
			w.exec(t, c.change, user)
			if _, err := w.modules.Authorizer.TeamPermissions(ctx, user, acme); !errors.Is(err, rbac.ErrNotMember) {
				t.Errorf("team access remains: %v", err)
			}
			held, err := w.modules.Authorizer.PlatformPermissions(ctx, user)
			if err != nil {
				t.Fatal(err)
			}
			if c.platformToo != (len(held) == 0) {
				t.Errorf("platform permissions = %v", held)
			}
		})
	}
}

func TestGuards(t *testing.T) {
	w := seeded(t)
	acme, globex := w.team(t, "Acme"), w.team(t, "Globex")
	guard := rbac.Guard{Authorizer: w.modules.Authorizer, Responder: httpx.Responder{Logger: quiet}}

	var admitted uuid.UUID
	reached := func(rw http.ResponseWriter, r *http.Request) {
		if access, ok := rbac.TeamFrom(r.Context()); ok {
			admitted = access.TeamID
		}
		rw.WriteHeader(http.StatusNoContent)
	}
	router := chi.NewRouter()
	router.With(guard.Require(readUsers)).Get("/admin/users", reached)
	router.With(guard.RequireTeam(inviteMember)).Post("/teams/{teamId}/invitations", reached)

	cases := []struct {
		name, as, method, path string
		want                   int
	}{
		{"nobody", "", "GET", "/admin/users", 401},
		{"without the permission", "owner@example.com", "GET", "/admin/users", 403},
		{"with it", "admin@example.com", "GET", "/admin/users", 204},
		{"nobody at a team", "", "POST", "/teams/" + acme.String() + "/invitations", 401},
		{"member without the permission", "member@example.com", "POST", "/teams/" + acme.String() + "/invitations", 403},
		{"member with it", "teamadmin@example.com", "POST", "/teams/" + acme.String() + "/invitations", 204},
		{"someone from another team", "teamadmin@example.com", "POST", "/teams/" + globex.String() + "/invitations", 404},
		{"platform administrator outside the team", "superadmin@example.com", "POST", "/teams/" + acme.String() + "/invitations", 404},
		{"not an id", "owner@example.com", "POST", "/teams/acme/invitations", 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			admitted = uuid.Nil
			r := httptest.NewRequest(c.method, c.path, nil)
			if c.as != "" {
				// A claimed active team must count for nothing.
				r = r.WithContext(principal.With(r.Context(), principal.Principal{UserID: w.user(t, c.as), ActiveTeamID: &globex}))
			}
			rw := httptest.NewRecorder()
			router.ServeHTTP(rw, r)
			if rw.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rw.Code, c.want, rw.Body)
			}
			if c.want == 204 && c.method == "POST" && admitted != acme {
				t.Errorf("admitted team = %s, want Acme", admitted)
			}
		})
	}

	for name, build := range map[string]func(){
		"Require with a team permission":       func() { guard.Require(readTeam) },
		"RequireTeam with a platform one":      func() { guard.RequireTeam(readUsers) },
		"Require with something badly written": func() { guard.Require("users.read") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			build()
		}()
	}
}

func TestAuditRecordsWhoAndFromWhere(t *testing.T) {
	w := seeded(t)
	actor := w.user(t, "admin@example.com")
	ctx := principal.With(context.Background(), principal.Principal{UserID: actor})
	ctx = requestmeta.With(ctx, requestmeta.Meta{IP: mustAddr("198.51.100.7"), UserAgent: "test browser"})
	err := w.modules.Audit.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: "test.done", TargetType: "user", TargetID: &actor, Metadata: map[string]any{"reason": "test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	n := w.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'test.done' AND actor_user_id = $1
		AND host(ip) = '198.51.100.7' AND user_agent = 'test browser' AND metadata->>'reason' = 'test'`, actor)
	if n != 1 {
		t.Errorf("matching entries = %d, want 1", n)
	}
	if err := w.modules.Audit.Record(ctx, audit.Entry{Action: "incomplete"}); err == nil {
		t.Error("an incomplete entry was accepted")
	}
}
