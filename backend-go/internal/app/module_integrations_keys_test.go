package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"starterkit/internal/installed"
	"starterkit/internal/modules/integrations/apikeys"
	"starterkit/internal/shared/programs"
)

// opened is what the installed modules open to a team's programs.
func opened() programs.Offered {
	var all []programs.Offered
	for _, m := range installed.Modules() {
		all = append(all, m.Programs)
	}
	return programs.Join(all...)
}

func everything() []string {
	var out []string
	for _, p := range apikeys.Grantable(opened()) {
		out = append(out, string(p))
	}
	return out
}

func TestKeysAreMadeByThoseWhoMayAndShownOnce(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	owner, teamAdmin := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "teamadmin@example.com")
	member, outsider := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "outsider@example.com")
	member.want(403, member.get(keysOf(a.team)))
	member.want(403, member.post(keysOf(a.team), newKey("Mine", nil)))
	outsider.want(404, outsider.get(keysOf(a.team)))
	// The platform's administrators have no way into a team's keys.
	admin := a.signedInAs(t, "superadmin@example.com")
	admin.want(404, admin.get(keysOf(a.team)))

	refusedWith(t, owner.post(keysOf(a.team), newKey("x", nil, object{"currentPassword": "wrong"})), 422, "currentPassword", "")
	for field, body := range map[string]object{
		"name":          newKey(" ", nil),
		"expiresInDays": newKey("x", nil, object{"expiresInDays": 366}),
		"ratePerMinute": newKey("x", nil, object{"ratePerMinute": 1001}),
	} {
		refusedWith(t, owner.post(keysOf(a.team), body), 422, field, "")
	}
	for _, never := range []string{
		"team:teams.team.delete", "team:teams.ownership.update", "team:authorization.role.update", "team:integrations.key.update",
		"platform:users.user.read", "own:profile.profile.read", "nonsense",
	} {
		refusedWith(t, owner.post(keysOf(a.team), newKey("x", []string{never})), 422, "permissions", "")
	}
	// Someone who may make keys gives only what they hold.
	limited := a.customRole(t, owner, "Keys only", "team:teams.team.read", "team:integrations.key.read", "team:integrations.key.update")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": limited}))
	refusedWith(t, member.post(keysOf(a.team), newKey("x", []string{"team:members.member.read"})), 422, "permissions", "yourself")
	if got := member.keys(a.team).grantable(); !slices.Equal(got, []string{"team:teams.team.read"}) {
		t.Errorf("grantable %v", got)
	}

	secret := teamAdmin.makeKey(a.team, "  Nightly\nsync ", []string{"team:members.member.read", "team:members.member.read"})
	if !strings.HasPrefix(secret, "sk_") || len(secret) < 40 {
		t.Fatalf("%q", secret)
	}
	list := owner.keys(a.team)
	if len(list.Items) != 1 || list.Items[0].Name != "Nightly sync" || list.Items[0].Prefix != secret[:9] || list.Items[0].RatePerMinute != 120 ||
		list.Items[0].Status != "active" || list.Items[0].CreatedBy == "" ||
		!slices.Equal(list.Items[0].Permissions, []string{"team:members.member.read", "team:teams.team.read"}) {
		t.Fatalf("%+v", list.Items)
	}
	if r := owner.get(keysOf(a.team)); strings.Contains(r.raw, secret) {
		t.Error("the key can be seen again")
	}
	if n := a.count(t, `SELECT count(*) FROM api_keys WHERE position($1::bytea in secret_hash) > 0 OR prefix = $2`, []byte(secret), secret); n != 0 {
		t.Error("the key is stored")
	}
	// Twenty that work, and no more.
	for range 19 {
		owner.makeKey(a.team, "one more", nil)
	}
	refusedWith(t, owner.post(keysOf(a.team), newKey("too many", nil)), 409, "", "as many keys")
}

func TestAKeyDoesWhatItAllowsAndNothingElse(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	reading := a.program(t, owner.makeKey(a.team, "Reader", []string{"team:members.member.read"}))
	managing := a.program(t, owner.makeKey(a.team, "Manager", everything()))

	if r := reading.get(at(a.team)); r.status != 200 || !strings.Contains(r.raw, `"Acme"`) {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if r := reading.get(at(a.team, "/members")); r.status != 200 || !strings.Contains(r.raw, "member@example.com") {
		t.Errorf("%d %s", r.status, r.raw)
	}
	if has("billing") {
		refusedKey(t, reading.get(at(a.team, "/billing")), 403, "")
	}
	for _, r := range []reply{
		reading.get(at(a.team, "/roles")),
		reading.call(http.MethodPost, at(a.team, "/invitations"), object{"email": "new@example.com", "roleId": a.memberRole}),
		reading.call(http.MethodDelete, at(a.team, "/members/", a.member.String()), nil),
		reading.call(http.MethodPatch, at(a.team), object{"name": "Taken", "description": "", "invitationDays": 7}),
	} {
		refusedKey(t, r, 403, "")
	}
	// Another team is as unknown to a key as to a stranger, whatever its maker may do there.
	outsider := a.signedInAs(t, "outsider@example.com")
	theirs := a.program(t, outsider.makeKey(a.globex, "Globex", everything()))
	for _, p := range []program{reading, managing} {
		if r := p.get(at(a.globex)); r.status != 404 {
			t.Errorf("another team: %d %s", r.status, r.raw)
		}
		if r := p.get(at(a.globex, "/members")); r.status != 404 {
			t.Errorf("another team's members: %d", r.status)
		}
	}
	if r := theirs.get(at(a.team)); r.status != 404 {
		t.Errorf("%d", r.status)
	}

	// What it is allowed, it changes, without anything a browser would send.
	a.sent(t)
	if r := managing.call(http.MethodPost, at(a.team, "/invitations"), object{"email": "new@example.com", "roleId": a.memberRole}); r.status != 201 && r.status != 200 {
		t.Fatalf("invite: %d %s", r.status, r.raw)
	}
	if r := managing.call(http.MethodPatch, at(a.team), object{"name": "Acme Ltd", "description": "", "invitationDays": 7}); r.status != 200 {
		t.Fatalf("rename: %d %s", r.status, r.raw)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action IN ('team.member_invited', 'team.updated')
		AND metadata->>'apiKeyName' = 'Manager' AND actor_user_id = $1`, a.user(t, "owner@example.com")); n != 2 {
		t.Errorf("%d records of what the key did", n)
	}
	// Never, whatever it holds: these stay with people.
	for _, never := range [][2]string{
		{"DELETE", at(a.team)}, {"POST", at(a.team, "/archive")}, {"POST", at(a.team, "/ownership")}, {"POST", at(a.team, "/leave")},
		{"POST", at(a.team, "/switch")}, {"POST", at(a.team, "/roles")}, {"POST", keysOf(a.team)}, {"GET", keysOf(a.team)},
		{"GET", at(a.team, "/webhooks")}, {"GET", "/api/v1/auth/me"}, {"GET", "/api/v1/profile"}, {"GET", "/api/v1/teams"},
		{"POST", "/api/v1/teams"}, {"GET", adminUsers}, {"GET", "/api/v1/notifications"}, {"GET", "/api/v1/security/sessions"},
	} {
		refusedKey(t, managing.call(never[0], never[1], nil), 403, "cannot be used for this")
	}
}

// Every address that needs a sign-in refuses a key unless it is one a key may call, and every one a key may call
// exists: an address added to the application is closed to keys until someone decides otherwise.
func TestEveryAddressIsClosedToKeysUnlessListed(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	// The most powerful maker there is: owner of the team and super administrator.
	a.exec(t, `UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE key = 'super_admin') WHERE user_id = $1`, a.user(t, "owner@example.com"))
	owner := a.signedInAs(t, "owner@example.com")
	key := a.program(t, owner.makeKey(a.team, "All", everything(), object{"ratePerMinute": 1000}))
	found := map[string]bool{}
	for _, route := range everyRoute(t, a.site) {
		name := route[0] + " " + route[1]
		if slices.Contains(open, name) {
			continue
		}
		found[name] = true
		if apikeys.Reachable(opened())[name] {
			continue
		}
		// The key's own team, so that only the listing keeps the key out.
		path := strings.ReplaceAll(route[1], "{teamId}", a.team.String())
		path = placeholder.ReplaceAllStringFunc(path, func(string) string { return uuid.NewString() })
		if r := key.call(route[0], path, nil); r.status != 403 || !strings.Contains(r.body.Error.Message, "cannot be used for this") {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	for name := range apikeys.Reachable(opened()) {
		if !found[name] {
			t.Errorf("%s is listed for keys, and is no address", name)
		}
	}
}

func TestAKeyEndsWithItsReasons(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	owner, teamAdmin := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "teamadmin@example.com")
	secret := teamAdmin.makeKey(a.team, "Theirs", []string{"team:members.member.read", "team:members.member.remove"})
	key := a.program(t, secret)
	works := func(path string, want int) {
		t.Helper()
		if r := key.get(path); r.status != want {
			t.Errorf("%s: %d %s, want %d", path, r.status, r.raw, want)
		}
	}
	works(at(a.team, "/members"), 200)
	if owner.keys(a.team).Items[0].LastUsedAt == nil {
		t.Error("its use is not noted")
	}
	// A key does no more than its maker still can.
	owner.want(200, owner.patch(at(a.team, "/members/", a.admin.String()), object{"roleId": a.memberRole}))
	works(at(a.team, "/members"), 200)
	if r := key.call(http.MethodDelete, at(a.team, "/members/", a.member.String()), nil); r.status != 403 {
		t.Errorf("removing after its maker lost the right: %d %s", r.status, r.raw)
	}
	// Nor anything, once the maker is gone from the team.
	owner.want(204, owner.remove(at(a.team, "/members/", a.admin.String()), nil))
	works(at(a.team, "/members"), 401)
	if got := owner.keys(a.team).Items[0].Status; got != "stopped" {
		t.Errorf("shown as %q", got)
	}
	// Nor once the maker is suspended altogether.
	mine := a.program(t, owner.makeKey(a.team, "Mine", nil))
	a.exec(t, `UPDATE users SET status = 'suspended' WHERE id = $1`, a.user(t, "owner@example.com"))
	if r := mine.get(at(a.team)); r.status != 401 {
		t.Errorf("a suspended maker: %d", r.status)
	}
	a.exec(t, `UPDATE users SET status = 'active' WHERE id = $1`, a.user(t, "owner@example.com"))
	if r := mine.get(at(a.team)); r.status != 200 {
		t.Errorf("%d", r.status)
	}

	// Time runs out; someone ends it.
	id := owner.keys(a.team).Items[0].ID
	a.exec(t, `UPDATE api_keys SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`, id)
	if r := mine.get(at(a.team)); r.status != 401 {
		t.Errorf("expired: %d", r.status)
	}
	// Made earlier now, so listed after the other.
	if list := owner.keys(a.team); list.Items[1].ID != id || list.Items[1].Status != "expired" {
		t.Errorf("%+v", list.Items)
	}
	again := owner.makeKey(a.team, "Again", nil)
	id = owner.keys(a.team).Items[0].ID
	revoke := keysOf(a.team, "/", id.String())
	member := a.signedInAs(t, "member@example.com")
	member.want(403, member.remove(revoke, nil))
	// A key that has got out can be stopped while the team is put away, too.
	owner.want(200, owner.post(at(a.team, "/archive"), nil))
	if r := a.program(t, again).get(at(a.team)); r.status != 200 {
		t.Errorf("reading an archived team: %d %s", r.status, r.raw)
	}
	owner.want(204, owner.remove(revoke, nil))
	owner.want(404, owner.remove(revoke, nil))
	if r := a.program(t, again).get(at(a.team)); r.status != 401 {
		t.Errorf("revoked: %d", r.status)
	}
	owner.want(200, owner.post(at(a.team, "/restore"), nil))

	// A deleted team's keys open nothing.
	last := a.program(t, owner.makeKey(a.team, "Last", nil))
	a.exec(t, `UPDATE teams SET deleted_at = now() WHERE id = $1`, a.team)
	if r := last.get(at(a.team)); r.status != 401 {
		t.Errorf("deleted team: %d", r.status)
	}
	for action, want := range map[string]int{"integration.key_created": 4, "integration.key_revoked": 1} {
		if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = $1`, action); n != want {
			t.Errorf("%s: %d records, want %d", action, n, want)
		}
	}
}

func TestKeysAreLimitedAndSwitchedOff(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	owner, root := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "superadmin@example.com")
	slow := a.program(t, owner.makeKey(a.team, "Slow", nil, object{"ratePerMinute": 3}))
	for i := range 4 {
		r := slow.get(at(a.team))
		if want := map[bool]int{true: 200, false: 429}[i < 3]; r.status != want {
			t.Errorf("request %d: %d", i+1, r.status)
		} else if want == 429 && r.header.Get("Retry-After") == "" {
			t.Error("no word of when to try again")
		}
	}
	key := a.program(t, owner.makeKey(a.team, "Quick", everything()))
	// Both a browser's cookies and a key: the key alone is judged.
	request, err := http.NewRequest(http.MethodGet, a.url+at(a.globex), nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+key.key)
	outsider := a.signedInAs(t, "outsider@example.com")
	if r := outsider.send(request); r.status != 404 {
		t.Errorf("cookies were believed beside a key: %d %s", r.status, r.raw)
	}
	// Maintenance stops a key's changes: it has nobody's leave to carry on.
	a.exec(t, `UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE key = 'super_admin') WHERE user_id = $1`, a.user(t, "owner@example.com"))
	if has("maintenance") {
		root.want(200, root.maintain(true))
		underMaintenance(t, key.call(http.MethodPatch, at(a.team), object{"name": "Held", "description": "", "invitationDays": 7}))
		if r := key.get(at(a.team)); r.status != 200 {
			t.Errorf("looking during maintenance: %d", r.status)
		}
		root.want(200, root.maintain(false))
	}

	root.switchFeature("integrations", false)
	switchedOff(t, key.get(at(a.team)))
	switchedOff(t, owner.get(keysOf(a.team)))
	switchedOff(t, owner.get(at(a.team, "/webhooks")))
	root.switchFeature("integrations", true)
	if r := key.get(at(a.team)); r.status != 200 {
		t.Errorf("%d", r.status)
	}

	// Guessing is limited by caller, and a key that is right is then refused too.
	guesser := a.program(t, "sk_wrong")
	guesser.ip = "203.0.113.99"
	for i := range 31 {
		r := guesser.get(at(a.team))
		if want := map[bool]int{true: 401, false: 429}[i < 30]; r.status != want {
			t.Fatalf("guess %d: %d %s", i+1, r.status, r.raw)
		}
	}
	known := key
	known.ip = guesser.ip
	if r := known.get(at(a.team)); r.status != 429 {
		t.Errorf("after too many guesses: %d", r.status)
	}
	if r := key.get(at(a.team)); r.status != 200 {
		t.Errorf("from elsewhere: %d", r.status)
	}
	// Something else in the header is no key: the request is judged by its cookies.
	other, err := http.NewRequest(http.MethodGet, a.url+at(a.team), nil)
	if err != nil {
		t.Fatal(err)
	}
	other.Header.Set("Authorization", "Basic abc")
	if r := owner.send(other); r.status != 200 {
		t.Errorf("%d", r.status)
	}
}
