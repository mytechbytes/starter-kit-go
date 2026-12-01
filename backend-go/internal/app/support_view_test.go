package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type meView struct {
	User    struct{ Email string }
	Teams   []struct{ ID uuid.UUID }
	Support *struct{ ByName, EndsAt string }
}

func (b *browser) me() meView {
	b.t.Helper()
	var v meView
	b.want(200, b.get("/api/v1/auth/me")).into(b.t, &v)
	return v
}

func (b *browser) view(id uuid.UUID, change ...object) reply {
	b.t.Helper()
	body := object{"reason": "Helping with an invoice", "currentPassword": password}
	for _, c := range change {
		for k, v := range c {
			body[k] = v
		}
	}
	return b.post(userAt(id, "/view"), body)
}

func viewOnly(t *testing.T, r reply) {
	t.Helper()
	if r.status != 403 || r.body.Error.Code != "view_only" {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

func viewEnded(t *testing.T, r reply) {
	t.Helper()
	if r.status != 401 || r.body.Error.Code != "support_ended" {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

func TestViewingAsSomeoneShowsAndChangesNothing(t *testing.T) {
	a := withAcme(t)
	root, member := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "member@example.com")
	target := a.user(t, "member@example.com")
	lastActive := func() string {
		var s string
		if err := a.db.Pool.QueryRow(t.Context(), `SELECT COALESCE(last_active_at::text, '') FROM users WHERE id = $1`, target).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	a.exec(t, `UPDATE users SET last_active_at = now() - interval '2 days' WHERE id = $1`, target)
	before := lastActive()
	a.sent(t)

	root.want(204, root.view(target))
	if me := root.me(); me.User.Email != "member@example.com" || me.Support == nil || me.Support.ByName == "" || me.Support.EndsAt == "" {
		t.Fatalf("%+v", me)
	}
	// What the person may see, and no more: nothing of the one looking comes along.
	root.want(200, root.get("/api/v1/profile"))
	root.want(200, root.get(at(a.team)))
	root.want(200, root.get("/api/v1/notifications"))
	root.want(403, root.get(adminUsers))
	root.want(404, root.get(at(a.globex)))
	// Nothing changes, whatever it is, and no copy is taken away.
	snapshot := func() string {
		var out string
		if err := a.db.Pool.QueryRow(t.Context(), `SELECT concat_ws('|',
			(SELECT string_agg(concat(id, status, email, updated_at), ',' ORDER BY id) FROM users),
			(SELECT string_agg(concat(user_id, display_name, language, updated_at), ',' ORDER BY user_id) FROM user_profiles),
			(SELECT string_agg(concat(id, name, deleted_at), ',' ORDER BY id) FROM teams),
			(SELECT count(*) FROM notifications WHERE read_at IS NOT NULL), (SELECT count(*) FROM team_invitations))`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	was := snapshot()
	for _, r := range []reply{
		root.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}),
		root.post("/api/v1/teams", object{"name": "Mine"}),
		root.post("/api/v1/notifications/read-all", nil),
		root.post("/api/v1/auth/logout-all", nil),
		root.post("/api/v1/profile/delete", proof(nil)),
		root.post(at(a.team, "/leave"), nil),
		root.view(a.user(t, "outsider@example.com")),
		root.get("/api/v1/profile/export"),
	} {
		viewOnly(t, r)
	}
	if now := snapshot(); now != was {
		t.Errorf("something changed:\n%s\n%s", was, now)
	}
	// Which team is looked at is the view's own choice, and does not follow the person.
	root.want(200, root.post(at(a.team, "/switch"), nil))
	if n := a.count(t, `SELECT count(*) FROM user_sessions WHERE user_id = $1 AND auth_method <> 'support' AND active_team_id = $2`, target, a.team); n != 0 {
		t.Error("the person's own sign-in moved")
	}
	// The person is neither made to look active nor shown the view as a sign-in of theirs.
	if lastActive() != before {
		t.Error("the person counts as active")
	}
	if r := member.want(200, member.get("/api/v1/security/sessions")); strings.Contains(r.raw, "support") || strings.Count(r.raw, `"current":`) != 1 {
		t.Errorf("%s", r.raw)
	}
	// They are told, in the application and by email.
	if m := a.only(t); m.To != "member@example.com" || !strings.Contains(m.Text, "Helping with an invoice") {
		t.Errorf("%+v", m)
	}
	if n := a.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND event_type = 'security.support_viewed'`, target); n != 1 {
		t.Errorf("%d notifications", n)
	}

	root.want(204, root.post("/api/v1/support/end", nil))
	if me := root.me(); me.User.Email != "superadmin@example.com" || me.Support != nil {
		t.Errorf("afterwards: %+v", me)
	}
	root.want(204, root.post("/api/v1/support/end", nil))
	root.want(200, root.get(adminUsers))
	member.want(200, member.get("/api/v1/profile"))
	viewer := a.user(t, "superadmin@example.com")
	for _, action := range []string{"support.started", "support.ended"} {
		if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = $1 AND actor_user_id = $2 AND target_id = $3`, action, viewer, target); n != 1 {
			t.Errorf("%s: %d records", action, n)
		}
	}
}

func TestWhoMayViewWhom(t *testing.T) {
	a := withAcme(t)
	root, admin := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "admin@example.com")
	target := a.user(t, "member@example.com")
	// By default only the Super Administrator may.
	admin.want(403, admin.view(target))
	viewable := func(b *browser, id uuid.UUID) bool {
		var v struct{ Viewable bool }
		b.want(200, b.get(userAt(id))).into(t, &v)
		return v.Viewable
	}
	if viewable(admin, target) || !viewable(root, target) || viewable(root, a.user(t, "superadmin@example.com")) {
		t.Error("the screens are told otherwise")
	}
	refusedWith(t, root.view(target, object{"reason": " hm "}), 422, "reason", "")
	refusedWith(t, root.view(target, object{"reason": strings.Repeat("x", 301)}), 422, "reason", "")
	refusedWith(t, root.view(target, object{"currentPassword": "wrong"}), 422, "currentPassword", "")
	root.want(404, root.view(uuid.New()))
	refusedWith(t, root.view(a.user(t, "superadmin@example.com")), 403, "", "your own account")

	// One who may view, but is not trusted with all that an administrator is.
	a.platformRole(t, root, "Support", "owner@example.com", "platform:users.user.impersonate", "platform:users.user.read")
	support := a.signedInAs(t, "owner@example.com")
	refusedWith(t, support.view(a.user(t, "admin@example.com")), 403, "", "can do more than you can")
	// Nor is one who can view others viewed, even by a greater.
	refusedWith(t, root.view(a.user(t, "owner@example.com")), 403, "", "cannot be viewed")

	root.want(204, root.post(userAt(target, "/suspend"), nil))
	refusedWith(t, root.view(target), 403, "", "active account")
	if n := a.count(t, `SELECT count(*) FROM user_sessions WHERE auth_method = 'support'`); n != 0 {
		t.Errorf("%d views", n)
	}
}

func TestAViewEndsWithItsReasons(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	target := a.user(t, "member@example.com")
	a.platformRole(t, root, "Support", "owner@example.com", "platform:users.user.impersonate", "platform:users.user.read", "platform:dashboard.dashboard.read")
	supporter := a.user(t, "owner@example.com")

	for name, end := range map[string]func(){
		"time runs out": func() {
			a.exec(t, `UPDATE user_sessions SET created_at = now() - interval '1 hour', expires_at = now() - interval '1 second' WHERE auth_method = 'support'`)
		},
		"the viewer signs out elsewhere": func() {
			other := a.signedInAs(t, "owner@example.com")
			other.want(204, other.post("/api/v1/auth/logout-all", nil))
		},
		"the viewer loses the permission": func() {
			a.exec(t, `UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE key = 'user') WHERE user_id = $1`, supporter)
		},
		"the person is suspended": func() { root.want(204, root.post(userAt(target, "/suspend"), nil)) },
	} {
		a.exec(t, `UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE name = 'Support') WHERE user_id = $1`, supporter)
		a.exec(t, `UPDATE users SET status = 'active' WHERE id = $1`, target)
		viewer := a.signedInAs(t, "owner@example.com")
		viewer.want(204, viewer.view(target))
		viewer.want(200, viewer.get("/api/v1/profile"))
		end()
		// Said once, and plainly: what was asked for the view is not done as whoever was looking.
		t.Run(name, func(t *testing.T) {
			viewEnded(t, viewer.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}))
			after := viewer.get("/api/v1/auth/me")
			if after.status == 200 && !strings.Contains(after.raw, "owner@example.com") {
				t.Errorf("still viewing: %s", after.raw)
			}
			if after.status != 200 && after.status != 401 {
				t.Errorf("%d %s", after.status, after.raw)
			}
		})
	}
}

func TestSigningOutOrInEndsAView(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	target := a.user(t, "member@example.com")
	root.want(204, root.view(target))
	root.want(204, root.post("/api/v1/auth/logout", nil))
	root.want(401, root.get("/api/v1/auth/me"))
	if n := a.count(t, `SELECT count(*) FROM user_sessions WHERE revoked_at IS NULL AND (auth_method = 'support' OR user_id = $1)`, a.user(t, "superadmin@example.com")); n != 0 {
		t.Errorf("%d sessions remain", n)
	}
	root.want(200, root.signIn("superadmin@example.com", password))
	root.want(204, root.view(target))
	// Signing in anew is not viewing anyone.
	root.want(200, root.signIn("owner@example.com", password))
	if me := root.me(); me.User.Email != "owner@example.com" || me.Support != nil {
		t.Errorf("%+v", me)
	}
}

// A view stays view only while maintenance allows administrators to work, and can still be ended.
func TestAViewDuringMaintenance(t *testing.T) {
	needs(t, "maintenance")
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	root.want(200, root.maintain(true))
	root.want(204, root.view(a.user(t, "member@example.com")))
	viewOnly(t, root.post("/api/v1/teams", object{"name": "Mine"}))
	viewOnly(t, root.maintain(false))
	root.want(204, root.post("/api/v1/support/end", nil))
	root.want(200, root.maintain(false))
}
