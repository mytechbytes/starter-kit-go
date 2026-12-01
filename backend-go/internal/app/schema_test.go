package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"starterkit/internal/app"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/rbac"
	rbacpg "starterkit/internal/modules/rbac/postgres"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/users"
)

// The database refuses what would cross a scope or a team, whatever a service might try.
func TestDatabaseRefuses(t *testing.T) {
	w := seeded(t)
	acme, globex := w.team(t, "Acme"), w.team(t, "Globex")
	member := w.id(t, `SELECT id FROM team_members WHERE team_id = $1 AND user_id = $2`, acme, w.user(t, "member@example.com"))
	w.exec(t, `INSERT INTO roles (id, name, scope, team_id) VALUES (gen_random_uuid(), 'Globex only', 'team', $1)`, globex)
	foreign := w.id(t, `SELECT id FROM roles WHERE name = 'Globex only'`)
	w.exec(t, `INSERT INTO audit_logs (id, category, action, target_type) VALUES (gen_random_uuid(), 'admin', 'test', 'test')`)

	grant := `INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
		SELECT $1, $2, id, $3 FROM permissions WHERE scope = $4 AND id NOT IN (SELECT permission_id FROM role_permissions WHERE role_id = $1) LIMIT 1`

	cases := []struct {
		name      string
		statement string
		args      []any
	}{
		{"a team role holding a platform permission", grant, []any{w.role(t, "member"), "team", "platform", "platform"}},
		{"a platform role holding a team permission", grant, []any{w.role(t, "user"), "platform", "team", "team"}},
		{"a permission passed off as another scope", grant, []any{w.role(t, "member"), "team", "team", "platform"}},
		{"a team role as a platform role", `UPDATE user_roles SET role_id = $1 WHERE user_id = $2`,
			[]any{w.role(t, "team_owner"), w.user(t, "member@example.com")}},
		{"a platform role in a team", `UPDATE team_member_roles SET role_id = $1 WHERE member_id = $2`,
			[]any{w.role(t, "super_admin"), member}},
		{"another team's role", `UPDATE team_member_roles SET role_id = $1 WHERE member_id = $2`, []any{foreign, member}},
		{"a membership moved to another team", `UPDATE team_member_roles SET team_id = $1 WHERE member_id = $2`, []any{globex, member}},
		{"a role moved to another team", `UPDATE roles SET team_id = $1 WHERE id = $2`, []any{acme, foreign}},
		{"a role changing scope", `UPDATE roles SET scope = 'platform', team_id = NULL WHERE id = $1`, []any{foreign}},
		{"a platform role owned by a team", `INSERT INTO roles (id, name, scope, team_id) VALUES (gen_random_uuid(), 'x', 'platform', $1)`, []any{acme}},
		{"two roles of one name", `INSERT INTO roles (id, name, scope) VALUES (gen_random_uuid(), 'MEMBER', 'team')`, nil},
		{"editing the audit log", `UPDATE audit_logs SET action = 'other'`, nil},
		{"deleting from the audit log", `DELETE FROM audit_logs`, nil},
		{"emptying the audit log", `TRUNCATE audit_logs`, nil},
		{"a number not in international form", `UPDATE users SET phone = '0123456789'`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := w.db.Pool.Exec(context.Background(), c.statement, c.args...)
			var refusal *pgconn.PgError
			if !errors.As(err, &refusal) || refusal.Code[:2] != "23" {
				t.Fatalf("err = %v, want an integrity constraint violation", err)
			}
		})
	}
}

func TestAccountsAndMembershipsAreNotDuplicated(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	_, err := w.modules.Users.Create(ctx, users.NewAccount{Email: "OWNER@example.com", DisplayName: "Other", Status: users.Active})
	if !errors.Is(err, users.ErrEmailTaken) {
		t.Fatalf("same address in capitals: %v, want ErrEmailTaken", err)
	}

	acme, member := w.team(t, "Acme"), w.user(t, "member@example.com")
	before := w.count(t, `SELECT count(*) FROM audit_logs`)
	err = w.modules.Teams.AddMember(ctx, acme, member, w.role(t, "member"), nil)
	if !errors.Is(err, teams.ErrAlreadyMember) {
		t.Fatalf("second membership: %v, want ErrAlreadyMember", err)
	}
	if after := w.count(t, `SELECT count(*) FROM audit_logs`); after != before {
		t.Error("a refused change was recorded as done")
	}

	// A deleted account gives its address up.
	w.exec(t, `UPDATE users SET deleted_at = now() WHERE id = $1`, member)
	again, err := w.modules.Users.Create(ctx, users.NewAccount{Email: "member@example.com", DisplayName: "New", Status: users.Active})
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == member {
		t.Error("the new account took over the old one")
	}
	if _, err := w.modules.Authorizer.TeamPermissions(ctx, again.ID, acme); !errors.Is(err, rbac.ErrNotMember) {
		t.Errorf("the new account inherited a membership: %v", err)
	}
}

func TestTeamCreationIsAllOrNothing(t *testing.T) {
	w := seeded(t)
	// With no owner role to give, the team must not be left behind.
	w.exec(t, `DELETE FROM system_settings WHERE key = 'team_owner_role_id'`)
	_, err := w.modules.Teams.Create(context.Background(), teams.NewTeam{Name: "Half made", OwnerID: w.user(t, "owner@example.com")})
	if err == nil {
		t.Fatal("want an error")
	}
	if n := w.count(t, `SELECT count(*) FROM teams WHERE name = 'Half made'`); n != 0 {
		t.Errorf("%d half-made teams remain", n)
	}
}

func TestTeamsWithOneNameGetDifferentAddresses(t *testing.T) {
	w := seeded(t)
	second, err := w.modules.Teams.Create(context.Background(), teams.NewTeam{Name: "Acme", OwnerID: w.user(t, "outsider@example.com")})
	if err != nil {
		t.Fatal(err)
	}
	if second.Slug == "acme" {
		t.Errorf("slug = %q, already used", second.Slug)
	}
}

// A new migration that adds permissions must grant them to the locked roles, or nobody can ever grant them.
func TestPermissionCatalogue(t *testing.T) {
	w := seeded(t)
	catalogue, err := rbacpg.NewRepository(w.db).Catalogue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(catalogue) == 0 {
		t.Fatal("no permissions")
	}
	for _, p := range catalogue {
		if !p.Valid() {
			t.Errorf("%q is not in the form scope:module.resource.action", p)
		}
	}
	for key, scopes := range map[string]string{"super_admin": "{platform,own}", "team_owner": "{team}", "user": "{own}"} {
		missing := w.count(t, `SELECT count(*) FROM permissions p WHERE p.scope = ANY($1::text[]) AND NOT EXISTS (
			SELECT 1 FROM role_permissions rp WHERE rp.permission_id = p.id AND rp.role_id = $2)`, scopes, w.role(t, key))
		if missing != 0 {
			t.Errorf("%s lacks %d permissions of %s", key, missing, scopes)
		}
	}
}

func TestSeed(t *testing.T) {
	w := seeded(t)
	counts := func() [4]int {
		return [4]int{
			w.count(t, `SELECT count(*) FROM users`), w.count(t, `SELECT count(*) FROM teams`),
			w.count(t, `SELECT count(*) FROM team_members`), w.count(t, `SELECT count(*) FROM audit_logs`),
		}
	}
	first := counts()
	if first[0] != 6 || first[1] != 8 || first[2] != 10 {
		t.Errorf("users, teams, members = %v, want 6, 8, 10", first[:3])
	}
	made, err := seedAgain(w)
	if err != nil || len(made) != 0 {
		t.Fatalf("second run made %v, err %v", made, err)
	}
	if second := counts(); second != first {
		t.Errorf("a second run changed the counts: %v, then %v", first, second)
	}
	matches, err := w.modules.Passwords.Matches(context.Background(), w.user(t, "owner@example.com"), password)
	if err != nil || !matches {
		t.Errorf("sample password does not match: %v, %v", matches, err)
	}
	if n := w.count(t, `SELECT count(*) FROM user_credentials WHERE password_hash NOT LIKE '$argon2id$%'`); n != 0 {
		t.Errorf("%d passwords are not hashed", n)
	}
}

func TestSeedLeavesNothingWhenItFails(t *testing.T) {
	w := unseeded(t)
	if _, err := app.Seed(context.Background(), w.db, w.modules, "short"); !errors.Is(err, auth.ErrPasswordLength) {
		t.Fatalf("err = %v, want ErrPasswordLength", err)
	}
	if n := w.count(t, `SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM audit_logs)`); n != 0 {
		t.Errorf("%d rows remain after a failed run", n)
	}
}
