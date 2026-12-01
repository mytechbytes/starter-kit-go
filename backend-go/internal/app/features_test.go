package app_test

import (
	"net/http"
	"strings"
	"testing"

	"starterkit/internal/installed"
)

const adminFlags = "/api/v1/admin/features"

type flags struct {
	Items []struct {
		Key, Name, UpdatedBy string
		Enabled, BuiltIn     bool
	}
}

func (b *browser) switchFeature(key string, on bool) {
	b.t.Helper()
	b.want(200, b.patch(adminFlags+"/"+key, object{"enabled": on}))
}

// on reads what anyone is told is switched on.
func (b *browser) on() map[string]bool {
	b.t.Helper()
	var v struct{ Features map[string]bool }
	b.want(200, b.get("/api/v1/features")).into(b.t, &v)
	return v.Features
}

func switchedOff(t *testing.T, r reply) {
	t.Helper()
	if r.status != 403 || r.body.Error.Code != "feature_disabled" {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

func TestFlagsAreManagedByThoseWhoMay(t *testing.T) {
	a := withAcme(t)
	root, admin, member := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "admin@example.com"), a.signedInAs(t, "member@example.com")
	// Everything built in starts on, and anyone may ask.
	visitor := a.browser(t)
	for _, key := range builtIn() {
		if !visitor.on()[key] {
			t.Errorf("%s starts off", key)
		}
	}
	var list flags
	admin.want(200, admin.get(adminFlags)).into(t, &list)
	if len(list.Items) != len(builtIn()) || !list.Items[0].BuiltIn || list.Items[0].Name == "" {
		t.Fatalf("%+v", list)
	}
	// An administrator looks; only the super administrator switches, by default.
	admin.want(403, admin.patch(adminFlags+"/team_creation", object{"enabled": false}))
	admin.want(403, admin.post(adminFlags, object{"key": "x_flag", "name": "X"}))
	member.want(403, member.get(adminFlags))

	refusedWith(t, root.post(adminFlags, object{"key": "Not A Key", "name": "X"}), 422, "key", "")
	refusedWith(t, root.post(adminFlags, object{"key": "checkout.new", "name": " "}), 422, "name", "")
	refusedWith(t, root.post(adminFlags, object{"key": "team_creation", "name": "Mine"}), 422, "key", "already")
	root.want(201, root.post(adminFlags, object{"key": "checkout.new", "name": "New checkout", "description": "Being tried."}))
	refusedWith(t, root.post(adminFlags, object{"key": "checkout.new", "name": "Again"}), 422, "key", "already")
	if on, listed := visitor.on()["checkout.new"]; on || !listed {
		t.Error("a new flag starts off, and is listed")
	}
	root.switchFeature("checkout.new", true)
	if !visitor.on()["checkout.new"] {
		t.Error("not switched on")
	}
	root.want(200, root.patch(adminFlags+"/checkout.new", object{"name": "Checkout"})).into(t, &list)
	if last := list.Items[len(list.Items)-1]; last.Name != "Checkout" || !last.Enabled || last.UpdatedBy == "" {
		t.Errorf("%+v", last)
	}
	refusedWith(t, root.patch(adminFlags+"/team_creation", object{"name": "Money"}), 422, "name", "keeps its name")
	root.want(404, root.patch(adminFlags+"/nothing", object{"enabled": true}))
	refusedWith(t, root.change(http.MethodDelete, adminFlags+"/team_creation", nil), 409, "", "cannot be removed")
	root.want(200, root.change(http.MethodDelete, adminFlags+"/checkout.new", nil))
	root.want(404, root.change(http.MethodDelete, adminFlags+"/checkout.new", nil))
	if _, listed := visitor.on()["checkout.new"]; listed {
		t.Error("still listed")
	}
	// Switching to what it is already is no change.
	root.switchFeature("team_creation", true)
	for action, want := range map[string]int{
		"feature.added": 1, "feature.switched_on": 1, "feature.changed": 1, "feature.removed": 1, "feature.switched_off": 0,
	} {
		if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = $1`, action); n != want {
			t.Errorf("%s: %d records, want %d", action, n, want)
		}
	}
}

func TestCreatingTeamsSwitchedOff(t *testing.T) {
	a := withAcme(t)
	root, member := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "member@example.com")
	root.switchFeature("team_creation", false)
	switchedOff(t, member.post("/api/v1/teams", object{"name": "Mine"}))
	switchedOff(t, root.post("/api/v1/teams", object{"name": "Mine"}))
	member.want(200, member.get("/api/v1/teams"))
	// Someone new still gets the team of their own.
	visitor := a.browser(t)
	visitor.want(200, visitor.post("/api/v1/auth/register", object{
		"firstName": "Nia", "email": "nia@example.com", "password": password, "acceptTerms": true,
	}))
	visitor.want(200, visitor.post("/api/v1/auth/email/verify", object{"token": tokenIn(t, a.only(t)), "password": password}))
	if n := a.count(t, `SELECT count(*) FROM teams t JOIN users u ON u.id = t.owner_user_id WHERE u.email = 'nia@example.com' AND t.is_personal`); n != 1 {
		t.Errorf("%d personal teams", n)
	}
	root.switchFeature("team_creation", true)
	member.want(201, member.post("/api/v1/teams", object{"name": "Mine"}))
}

func TestProviderSignInSwitchedOff(t *testing.T) {
	s, google := social(t)
	root := s.signedInAs(t, "superadmin@example.com")
	google.is(person("g-9", "nia@example.com", true))
	// Someone halfway through joining when it is switched off.
	joining := s.browser(t)
	joining.through("google", "")
	member := s.signedInAs(t, "member@example.com")

	root.switchFeature("social_sign_in", false)
	visitor := s.browser(t)
	if r := visitor.want(200, visitor.get("/api/v1/auth/config")); !strings.Contains(r.raw, `"providers":[]`) {
		t.Errorf("%s", r.raw)
	}
	if r := visitor.get("/api/v1/auth/oauth/google/start"); r.status != 303 || !strings.HasSuffix(r.header.Get("Location"), "/auth/callback?error=switched_off") {
		t.Errorf("%d %s", r.status, r.header.Get("Location"))
	}
	switchedOff(t, member.post("/api/v1/auth/oauth/google/link", object{"currentPassword": password}))
	if r := member.want(200, member.get("/api/v1/security")); !strings.Contains(r.raw, `"providers":[]`) {
		t.Errorf("%s", r.raw)
	}
	switchedOff(t, joining.post("/api/v1/auth/registration", object{"firstName": "Nia", "acceptTerms": true}))
	if n := s.count(t, `SELECT count(*) FROM users WHERE email = 'nia@example.com'`); n != 0 {
		t.Error("an account was made")
	}
	// Email and password are not touched.
	s.signedInAs(t, "owner@example.com")

	root.switchFeature("social_sign_in", true)
	joining.want(200, joining.post("/api/v1/auth/registration", object{"firstName": "Nia", "acceptTerms": true}))
}

func TestMobileSignInSwitchedOff(t *testing.T) {
	s := serve(t, seeded(t))
	root := s.signedInAs(t, "superadmin@example.com")
	b := s.browser(t)
	code := b.code(number)
	root.switchFeature("mobile_sign_in", false)
	if r := b.want(200, b.get("/api/v1/auth/config")); strings.Contains(r.raw, `"mobile":{`) {
		t.Errorf("%s", r.raw)
	}
	s.again(t)
	switchedOff(t, b.post("/api/v1/auth/otp/request", object{"phone": number}))
	switchedOff(t, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	if got := s.sent(t); len(got) != 0 {
		t.Errorf("sent while off: %+v", got)
	}
	root.switchFeature("mobile_sign_in", true)
	b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
}

// A way of signing in that is switched off does not count as one: nobody is left with only that.
func TestASwitchedOffWayInIsNoWayIn(t *testing.T) {
	s := serve(t, seeded(t))
	root, member := s.signedInAs(t, "superadmin@example.com"), s.signedInAs(t, "member@example.com")
	id := s.user(t, "member@example.com")
	s.exec(t, `UPDATE users SET phone = $2, phone_verified_at = now() WHERE id = $1`, id, number)
	s.exec(t, `DELETE FROM user_credentials WHERE user_id = $1`, id)
	s.exec(t, `INSERT INTO user_identities (id, user_id, provider, issuer, subject) VALUES (gen_random_uuid(), $1, 'google', 'x', 'y')`, id)
	// With the number usable, the provider may go; with it switched off, and no provider configured, it may not leave the
	// number as all there is.
	root.switchFeature("mobile_sign_in", false)
	refusedWith(t, member.change(http.MethodDelete, "/api/v1/security/identities/google", object{"currentPassword": ""}), 409, "", "only way to sign in")
	root.switchFeature("mobile_sign_in", true)
	member.want(204, member.change(http.MethodDelete, "/api/v1/security/identities/google", object{"currentPassword": ""}))
}

// builtIn names the features the program is built with: the core's and its modules'.
func builtIn() []string {
	keys := []string{"team_creation", "social_sign_in", "mobile_sign_in", "passkey_sign_in"}
	for _, m := range installed.Modules() {
		for _, feature := range m.Flags {
			keys = append(keys, feature.Key)
		}
	}
	return keys
}
