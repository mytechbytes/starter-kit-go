package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// proof is what an administrator sends to show again who they are.
func proof(more object) object {
	body := object{"currentPassword": password}
	for k, v := range more {
		body[k] = v
	}
	return body
}

// Someone who lost both their authenticator app and their recovery codes is let back in by an administrator, who
// shows again who they are, and can reach no further than their own role.
func TestAdministratorTurnsOffTwoStepVerification(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	signedIn := a.signedInAs(t, "member@example.com")
	signedIn.turnOn()
	a.sent(t)

	refusedWith(t, admin.post(userAt(member, "/two-step-off"), object{}), 422, "currentPassword", "current password")
	refusedWith(t, admin.post(userAt(member, "/two-step-off"), object{"currentPassword": "not it at all"}), 422, "currentPassword", "")
	if !admin.person(member).TwoStep {
		t.Fatal("turned off without proof")
	}
	// Nobody reaches above their own role, nor uses this on themselves.
	refusedWith(t, admin.post(userAt(a.user(t, "superadmin@example.com"), "/two-step-off"), proof(nil)), 403, "", "can do more than you can")
	refusedWith(t, admin.post(userAt(a.user(t, "admin@example.com"), "/two-step-off"), proof(nil)), 403, "", "your own account")

	admin.want(204, admin.post(userAt(member, "/two-step-off"), proof(nil)))
	if admin.person(member).TwoStep {
		t.Error("still on")
	}
	signedIn.want(401, signedIn.get("/api/v1/profile"))
	if got := a.sent(t); len(got) != 1 || got[0].To != "member@example.com" || !strings.Contains(got[0].Subject, "Two-step verification was turned off") {
		t.Errorf("sent %+v", got)
	}
	refusedWith(t, admin.post(userAt(member, "/two-step-off"), proof(nil)), 409, "", "not on")
	again := a.signedInAs(t, "member@example.com") // the password alone is enough now
	again.want(200, again.get("/api/v1/profile"))
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'user.two_step_turned_off' AND target_id = $1`, member); n != 1 {
		t.Errorf("%d records", n)
	}
}

func TestAdministratorRecoversAnAccount(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	a.signedInAs(t, "member@example.com").turnOn()
	a.sent(t)
	recovery := userAt(member, "/recovery")

	refusedWith(t, admin.post(recovery, object{"email": "new@example.org"}), 422, "currentPassword", "")
	refusedWith(t, admin.post(recovery, proof(object{"email": "not an address"})), 422, "email", "")
	refusedWith(t, admin.post(recovery, proof(object{"email": "Member@example.com"})), 422, "email", "their address already")
	refusedWith(t, admin.post(recovery, proof(object{"email": "owner@example.com"})), 422, "email", "Another account")
	refusedWith(t, admin.post(userAt(a.user(t, "superadmin@example.com"), "/recovery"), proof(object{"email": "x@example.org"})), 403, "", "can do more")
	if got := a.sent(t); len(got) != 0 {
		t.Fatalf("refusals sent %+v", got)
	}

	start := func() string {
		t.Helper()
		admin.want(204, admin.post(recovery, proof(object{"email": "new@example.org"})))
		var token, told string
		for _, m := range a.sent(t) {
			switch m.To {
			case "new@example.org":
				token = tokenIn(t, m)
			case "member@example.com":
				told = m.Text
			}
		}
		if token == "" || !strings.Contains(told, "new@example.org") {
			t.Fatalf("link %q, old address told %q", token, told)
		}
		return token
	}
	// Signing in cancels it: whoever can sign in needs no recovery.
	token := start()
	if n := a.count(t, `SELECT count(*) FROM email_verifications WHERE user_id = $1 AND purpose = 'recover' AND used_at IS NULL`, member); n != 1 {
		t.Fatalf("%d links open", n)
	}
	second := a.browser(t)
	second.want(200, second.post("/api/v1/auth/login", object{"email": "member@example.com", "password": password}))
	// Only the first step of a sign-in: it is not signed in yet, so the link still works.
	if n := a.count(t, `SELECT count(*) FROM email_verifications WHERE user_id = $1 AND purpose = 'recover' AND used_at IS NULL`, member); n != 1 {
		t.Fatalf("a password alone cancelled the recovery: %d", n)
	}

	token = start()
	them := a.browser(t)
	var link struct{ Email, Purpose string }
	them.want(200, them.post("/api/v1/auth/email/check", object{"token": token})).into(t, &link)
	if link.Email != "new@example.org" || link.Purpose != "recover" {
		t.Fatalf("link %+v", link)
	}
	refusedWith(t, them.post("/api/v1/auth/email/verify", object{"token": token, "password": "short"}), 422, "password", "")
	var result struct{ Status string }
	them.want(200, them.post("/api/v1/auth/email/verify", object{"token": token, "password": "A-new-passphrase-1"})).into(t, &result)
	if result.Status != "signed_in" {
		t.Fatalf("status %q", result.Status)
	}
	them.want(200, them.get("/api/v1/profile"))
	after := admin.person(member)
	if after.User.Email == nil || *after.User.Email != "new@example.org" || !after.User.EmailVerified || after.TwoStep {
		t.Errorf("after: %+v", after)
	}
	them.want(410, them.post("/api/v1/auth/email/verify", object{"token": token, "password": "Another-passphrase-2"}))
	old := a.browser(t)
	old.want(401, old.post("/api/v1/auth/login", object{"email": "member@example.com", "password": password}))
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action IN ('user.recovery_started', 'account.recovered') AND (target_id = $1 OR actor_user_id = $1)`, member); n < 2 {
		t.Errorf("%d records", n)
	}
}

// A recovery waiting is not left usable once the account is shut.
func TestSuspendingEndsARecovery(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	admin.want(204, admin.post(userAt(member, "/recovery"), proof(object{"email": "new@example.org"})))
	admin.want(204, admin.post(userAt(member, "/suspend"), nil))
	if n := a.count(t, `SELECT count(*) FROM email_verifications WHERE user_id = $1 AND used_at IS NULL`, member); n != 0 {
		t.Errorf("%d links still open", n)
	}
	refusedWith(t, admin.post(userAt(member, "/recovery"), proof(object{"email": "new@example.org"})), 409, "", "Only an active account")
}

// The holders of a role are told when what it may do changes, once, in the reader's language, and the editor is not.
func TestHoldersOfAnEditedRoleAreTold(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	role := a.platformRole(t, root, "Auditors", "owner@example.com", "platform:audit.log.read")
	a.platformRole(t, root, "Others", "member@example.com", "platform:dashboard.dashboard.read")
	send := func() {
		t.Helper()
		if err := a.modules.RoleNews.Send(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	told := func(user uuid.UUID, event string) int {
		t.Helper()
		return a.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND event_type = $2`, user, event)
	}
	send()
	owner, member := a.user(t, "owner@example.com"), a.user(t, "member@example.com")
	const platform = "security.platform_permissions_changed"

	set := func(id uuid.UUID, permissions ...string) {
		t.Helper()
		root.want(200, root.change(http.MethodPut, adminRoles+"/"+id.String()+"/permissions", object{"permissions": permissions}))
	}
	set(role, "platform:audit.log.read", "platform:users.user.read")
	set(role, "platform:users.user.read") // again before anyone was told
	send()
	send()
	if got, other := told(owner, platform), told(member, platform); got != 1 || other != 0 {
		t.Errorf("holder told %d times, another role's holder %d", got, other)
	}
	set(role, "platform:users.user.read") // nothing changed
	send()
	if got := told(owner, platform); got != 1 {
		t.Errorf("told of no change: %d", got)
	}

	// A role every team shares: each member who holds it, naming the team.
	shared := a.role(t, "member")
	var permissions []string
	var found struct{ Permissions []string }
	root.want(200, root.get(adminRoles+"/"+shared.String())).into(t, &found)
	for _, p := range found.Permissions {
		if p != "team:members.member.read" {
			permissions = append(permissions, p)
		}
	}
	if len(permissions) == len(found.Permissions) {
		permissions = append(permissions, "team:members.member.read")
	}
	a.exec(t, `DELETE FROM notifications`)
	set(shared, permissions...)
	send()
	if n := a.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND event_type = 'team.permissions_changed' AND team_id = $2`, member, a.team); n != 1 {
		t.Errorf("member told %d times", n)
	}
	if n := a.count(t, `SELECT count(*) FROM role_announcements`); n != 0 {
		t.Errorf("%d still waiting", n)
	}
}

// Telling goes on page by page until every holder has been told.
func TestManyHoldersAreToldInPages(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	role := a.platformRole(t, root, "Crowd", "", "platform:audit.log.read")
	const many = 450
	a.exec(t, `WITH added AS (
		INSERT INTO users (id, email, status) SELECT gen_random_uuid(), 'crowd' || n || '@example.com', 'active' FROM generate_series(1, $1::int) n
		RETURNING id)
		INSERT INTO user_roles (user_id, role_id) SELECT id, $2 FROM added`, many, role)
	a.exec(t, `INSERT INTO user_profiles (user_id, display_name) SELECT id, 'One of the crowd' FROM users WHERE email LIKE 'crowd%' ON CONFLICT DO NOTHING`)
	root.want(200, root.change(http.MethodPut, adminRoles+"/"+role.String()+"/permissions", object{"permissions": []string{"platform:users.user.read"}}))
	if err := a.modules.RoleNews.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := a.count(t, `SELECT count(DISTINCT user_id) FROM notifications WHERE event_type = 'security.platform_permissions_changed'`); n != many {
		t.Errorf("%d of %d told", n, many)
	}
}
