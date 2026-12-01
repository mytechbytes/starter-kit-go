package app_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/app"
)

const (
	adminUsers = "/api/v1/admin/users"
	adminRoles = "/api/v1/admin/roles"
	adminTeams = "/api/v1/admin/teams"
	adminAll   = "/api/v1/admin"
)

func userAt(id uuid.UUID, rest ...string) string {
	return adminUsers + "/" + id.String() + strings.Join(rest, "")
}

type personView struct {
	User struct {
		ID            uuid.UUID
		Name          string
		Email         *string
		EmailVerified bool
		Status        string
		RoleID        *uuid.UUID
		RoleName      string
	}
	Manageable    bool
	EmailProposed bool
	TwoStep       bool
	Consents      []struct{ Document string }
	Registration  struct {
		AddedBy             string
		InvitedAt           *string
		InvitationExpiresAt *string
		AcceptedAt          *string
		FirstMethod         string
	}
}

func (b *browser) person(id uuid.UUID) personView {
	b.t.Helper()
	var v personView
	b.want(200, b.get(userAt(id))).into(b.t, &v)
	return v
}

// edit is an account's form with the changes made to it.
func (b *browser) edit(id uuid.UUID, changes object) reply {
	b.t.Helper()
	v := b.person(id)
	body := object{"name": v.User.Name, "email": "", "roleId": ""}
	if v.User.Email != nil {
		body["email"] = *v.User.Email
	}
	if v.User.RoleID != nil {
		body["roleId"] = *v.User.RoleID
	}
	for k, value := range changes {
		body[k] = value
	}
	return b.patch(userAt(id), body)
}

// platformRole makes a role of the platform holding the permissions, and gives it to an account.
func (s site) platformRole(t *testing.T, root *browser, name, email string, permissions ...string) uuid.UUID {
	t.Helper()
	var role struct{ ID uuid.UUID }
	root.want(201, root.post(adminRoles, object{"scope": "platform", "name": name, "permissions": permissions})).into(t, &role)
	if email != "" {
		root.want(200, root.edit(s.user(t, email), object{"roleId": role.ID}))
	}
	return role.ID
}

func refusedWith(t *testing.T, r reply, status int, field, words string) {
	t.Helper()
	if r.status != status || !strings.Contains(r.raw, words) || (field != "" && r.body.Error.Fields[field] == "") {
		t.Errorf("got %d %s; want %d %s %q", r.status, r.raw, status, field, words)
	}
}

// Nothing of administration opens without the platform's permission. The addresses are read from the router, so a new
// one is covered without anyone remembering to add it here.
func TestEveryAdminAddressNeedsAPermission(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	invoice, payment, billed := a.billedAndPaid(t, admin)
	routes := adminRoutes(t, a.site)
	snapshot := func() string {
		var out string
		if err := a.db.Pool.QueryRow(t.Context(), `SELECT concat_ws('|',
			(SELECT string_agg(concat(id, status, email, deleted_at), ',' ORDER BY id) FROM users),
			(SELECT string_agg(concat(user_id, role_id), ',' ORDER BY user_id) FROM user_roles),
			(SELECT string_agg(concat(id, name), ',' ORDER BY id) FROM roles), (SELECT count(*) FROM role_permissions),
			(SELECT string_agg(concat(id, owner_user_id, archived_at, deleted_at), ',' ORDER BY id) FROM teams),
			(SELECT string_agg(concat(key, value), ',' ORDER BY key) FROM system_settings),
			`+billed+`)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// The team's owner may do everything in their team, and the member nothing; neither may anything here.
	owner, member := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "member@example.com")
	anonymous := a.browser(t)
	before := snapshot()
	for _, route := range routes {
		method := route[0]
		path := a.fill(t, route[1], a.user(t, "teamadmin@example.com"), invoice, payment)
		body := object{"action": "delete", "ids": []uuid.UUID{a.user(t, "teamadmin@example.com")}, "name": "x", "permissions": []string{}}
		for who, b := range map[string]*browser{"a team's owner": owner, "a member": member} {
			if r := b.change(method, path, body); r.status != 403 || r.body.Error.Code != "forbidden" {
				t.Errorf("%s as %s: %d %s", route, who, r.status, r.raw)
			}
		}
		if r := anonymous.change(method, path, body); r.status != 401 {
			t.Errorf("%s signed out: %d %s", route, r.status, r.raw)
		}
	}
	if after := snapshot(); after != before {
		t.Errorf("something changed:\n%s\n%s", before, after)
	}
}

// Holding a permission to look changes nothing, and holding one permission opens no other part.
func TestEachAdminAddressAsksForItsOwnPermission(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	invoice, payment, _ := a.billedAndPaid(t, root)
	var reading []string
	rows, err := a.db.Pool.Query(t.Context(), `SELECT scope || ':' || module || '.' || resource || '.' || action FROM permissions
		WHERE scope = 'platform' AND action = 'read'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		reading = append(reading, p)
	}
	a.platformRole(t, root, "Reader of all", "owner@example.com", reading...)
	a.platformRole(t, root, "Dashboard only", "member@example.com", "platform:dashboard.dashboard.read")
	reader, watcher := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "member@example.com")
	target := a.user(t, "teamadmin@example.com")
	for _, route := range adminRoutes(t, a.site) {
		method := route[0]
		path := a.fill(t, route[1], target, invoice, payment)
		body := object{"action": "delete", "ids": []uuid.UUID{target}, "name": "x", "permissions": []string{}}
		if strings.HasSuffix(route[1], "/users/bulk") {
			// This one asks who may after reading what is to be done, so what it reads must be right.
			body = object{"action": "delete", "ids": []uuid.UUID{target}}
		}
		if method != http.MethodGet {
			if r := reader.change(method, path, body); r.status != 403 {
				t.Errorf("%s with permissions to read: %d %s", route, r.status, r.raw)
			}
			// The maintenance switch has no permission to look: what it says is public, and its screen is for switching.
		} else if r := reader.get(path); r.status == 403 && route[1] != adminAll+"/maintenance" {
			t.Errorf("%s refused to one who may read all", route)
		}
		if route[1] != adminAll+"/dashboard" {
			if r := watcher.change(method, path, body); r.status != 403 {
				t.Errorf("%s with the dashboard's permission alone: %d %s", route, r.status, r.raw)
			}
		}
	}
}

func adminRoutes(t *testing.T, s site) [][2]string {
	t.Helper()
	var found [][2]string
	err := chi.Walk(routerFor(t, s.infra.Config, s.modules).(chi.Router), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, adminAll+"/") {
			found = append(found, [2]string{method, route})
		}
		return nil
	})
	// Billing adds many of them.
	fewest := 25
	if has("billing") {
		fewest = 55
	}
	if err != nil || len(found) < fewest {
		t.Fatalf("%v: only %d admin routes", err, len(found))
	}
	return found
}

// fill puts ids that exist into an address.
func (a acme) fill(t *testing.T, route string, userID, invoiceID, paymentID uuid.UUID) string {
	t.Helper()
	path := strings.NewReplacer(
		"{userId}", userID.String(), "{roleId}", a.memberRole.String(), "{teamId}", a.team.String(),
		"{planId}", uuid.NewString(), "{subscriptionId}", uuid.NewString(), "{invoiceId}", invoiceID.String(),
		"{couponId}", uuid.NewString(), "{creditNoteId}", uuid.NewString(),
		"{paymentId}", paymentID.String(), "{event}", "account.welcome", "{channel}", "in_app", "{code}", "hi", "{memberId}", uuid.NewString(), "{key}", "billing",
		"{announcementId}", uuid.NewString(), "{checkoutId}", uuid.NewString(),
	).Replace(route)
	if strings.Contains(path, "{") {
		t.Fatalf("this test does not know how to fill %s", route)
	}
	return path
}

func TestNobodyReachesAboveThemselves(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	admin := a.signedInAs(t, "admin@example.com")
	rootID, adminID, member := a.user(t, "superadmin@example.com"), a.user(t, "admin@example.com"), a.user(t, "member@example.com")
	superRole := a.role(t, "super_admin")

	if v := admin.person(rootID); v.Manageable {
		t.Error("offered to manage a super administrator")
	}
	// Whatever would change an account that can do more.
	for _, r := range []reply{
		admin.patch(userAt(rootID), object{"name": "Mine", "email": "mine@example.com", "roleId": a.role(t, "user")}),
		admin.post(userAt(rootID, "/suspend"), nil), admin.post(userAt(rootID, "/deactivate"), nil),
		admin.post(userAt(rootID, "/password-reset"), nil), admin.post(userAt(rootID, "/sign-out"), nil),
		admin.remove(userAt(rootID), nil),
		admin.post(adminUsers+"/bulk", object{"action": "suspend", "ids": []uuid.UUID{member, rootID}}),
	} {
		if r.status != 403 {
			t.Errorf("above: %d %s", r.status, r.raw)
		}
	}
	// Nor give more than one holds, to anyone.
	refusedWith(t, admin.edit(member, object{"roleId": superRole}), 422, "roleId", "cannot do yourself")
	refusedWith(t, admin.post(adminUsers, object{"name": "Eve", "email": "eve@example.com", "roleId": superRole}), 422, "roleId", "cannot do yourself")
	refusedWith(t, admin.edit(member, object{"roleId": a.memberRole}), 422, "roleId", "platform role")
	if got := a.count(t, `SELECT count(*) FROM users WHERE email = 'eve@example.com'`); got != 0 {
		t.Error("an account was left behind")
	}
	// An administrator may not make or change roles at all.
	admin.want(403, admin.post(adminRoles, object{"scope": "platform", "name": "x"}))
	// Nobody does to themself what is meant for others.
	refusedWith(t, admin.edit(adminID, object{"roleId": a.role(t, "user")}), 422, "roleId", "your own role")
	refusedWith(t, admin.edit(adminID, object{"email": "new@example.com"}), 422, "email", "under Security")
	for _, action := range []string{"/suspend", "/deactivate", "/password-reset", "/sign-out"} {
		refusedWith(t, admin.post(userAt(adminID, action), nil), 403, "", "your own account")
	}
	refusedWith(t, root.remove(userAt(rootID), nil), 403, "", "your own account")
	if admin.edit(adminID, object{"name": "Priya M."}).status != 200 {
		t.Error("one's own name cannot be changed")
	}

	// Someone who may only look after people, and holds nothing else of the platform.
	a.platformRole(t, root, "Support", "outsider@example.com", "platform:users.user.read", "platform:users.user.update")
	support := a.signedInAs(t, "outsider@example.com")
	support.want(204, support.post(userAt(member, "/sign-out"), nil))
	support.want(403, support.post(userAt(adminID, "/sign-out"), nil))
	support.want(403, support.remove(userAt(member), nil))
	support.want(403, support.post(adminUsers+"/bulk", object{"action": "delete", "ids": []uuid.UUID{member}}))
	refusedWith(t, support.edit(member, object{"roleId": a.role(t, "administrator")}), 422, "roleId", "cannot do yourself")
	support.want(403, support.post(adminUsers, object{"name": "Eve", "email": "eve@example.com"}))
}

// A role made to hold every platform permission reaches the highest rank, and still cannot leave the platform without
// anyone whose access cannot be edited away.
func TestTheOnlyAdministratorStaysEvenAgainstAnEqual(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	var every []string
	rows, err := a.db.Pool.Query(t.Context(), `SELECT scope || ':' || module || '.' || resource || '.' || action FROM permissions WHERE scope = 'platform'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		every = append(every, p)
	}
	a.platformRole(t, root, "Equal", "admin@example.com", every...)
	equal := a.signedInAs(t, "admin@example.com")
	only := a.user(t, "superadmin@example.com")
	form := equal.person(only)
	for name, r := range map[string]reply{
		"suspend": equal.post(userAt(only, "/suspend"), nil), "deactivate": equal.post(userAt(only, "/deactivate"), nil),
		"delete": equal.remove(userAt(only), nil),
		"demote": equal.patch(userAt(only), object{"name": form.User.Name, "email": *form.User.Email, "roleId": a.role(t, "user")}),
	} {
		if r.status != 409 || !strings.Contains(r.raw, "only administrator") {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	if !root.signedIn() {
		t.Error("the administrator was signed out")
	}
}

// Two administrators of the highest rank turning on each other at once leave one standing.
func TestOneAdministratorAlwaysRemains(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	first, second := a.user(t, "superadmin@example.com"), a.user(t, "admin@example.com")
	superRole := a.role(t, "super_admin")
	root.want(200, root.edit(second, object{"roleId": superRole}))
	other := a.signedInAs(t, "admin@example.com")
	for _, action := range []string{"suspend", "demote", "delete"} {
		var wg sync.WaitGroup
		try := func(by *browser, target uuid.UUID) func() {
			form := by.person(target)
			return func() {
				switch action {
				case "suspend":
					by.post(userAt(target, "/suspend"), nil)
				case "delete":
					by.remove(userAt(target), nil)
				default:
					by.patch(userAt(target), object{"name": form.User.Name, "email": *form.User.Email, "roleId": a.role(t, "user")})
				}
			}
		}
		one, two := try(root, second), try(other, first)
		wg.Go(one)
		wg.Go(two)
		wg.Wait()
		left := a.count(t, `SELECT count(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id
			WHERE ur.role_id = $1 AND u.status = 'active' AND u.deleted_at IS NULL`, superRole)
		if left != 1 {
			t.Fatalf("after both tried to %s: %d administrators", action, left)
		}
		if action == "delete" {
			break // nothing is left to put back for: it is the last
		}
		// Put things back for the next.
		a.exec(t, `UPDATE users SET status = 'active', deleted_at = NULL WHERE id IN ($1, $2)`, first, second)
		a.exec(t, `UPDATE user_roles SET role_id = $3 WHERE user_id IN ($1, $2)`, first, second, superRole)
		root, other = a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "admin@example.com")
	}
}

func TestAddingAPersonByInvitation(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	a.sent(t)
	add := func(name, email string) personView {
		t.Helper()
		var v personView
		admin.want(201, admin.post(adminUsers, object{"name": name, "email": email})).into(t, &v)
		return v
	}
	made := add("Iris Quinn", "iris@example.com")
	if made.User.Status != "invited" || made.User.RoleName != "User" || made.Registration.AddedBy != "Priya Menon" || made.Registration.InvitationExpiresAt == nil {
		t.Errorf("%+v", made)
	}
	message := a.only(t)
	if message.To != "iris@example.com" || !strings.Contains(message.Text, a.url+"/accept-invitation#token=") || !strings.Contains(message.Text, "Priya Menon") {
		t.Fatalf("%+v", message)
	}
	first := tokenIn(t, message)
	refusedWith(t, admin.post(adminUsers, object{"name": "Again", "email": "IRIS@example.com"}), 422, "email", "Another account")
	refusedWith(t, admin.post(adminUsers, object{"name": "", "email": "nope"}), 422, "name", "name")

	// Until taken up it signs nobody in, by any way round.
	visitor := a.browser(t)
	visitor.want(401, visitor.signIn("iris@example.com", password))
	visitor.want(204, visitor.post("/api/v1/auth/password/forgot", object{"email": "iris@example.com"}))
	if got := a.sent(t); len(got) != 0 {
		t.Errorf("a password link for an invited account: %v", got)
	}

	// Sent again, the earlier link stops working.
	admin.want(204, admin.post(userAt(made.User.ID, "/invite"), nil))
	second := tokenIn(t, a.only(t))
	check := func(token string) reply {
		return visitor.post("/api/v1/auth/invitations/check", object{"token": token})
	}
	visitor.want(410, check(first))
	offer := visitor.want(200, check(second))
	if !strings.Contains(offer.raw, "iris@example.com") || !strings.Contains(offer.raw, `"roleName":"User"`) {
		t.Errorf("%s", offer.raw)
	}
	// A corrected address gets a new link, and the one sent to the wrong address dies.
	admin.want(200, admin.edit(made.User.ID, object{"email": "iris.q@example.com"}))
	moved := a.only(t)
	if moved.To != "iris.q@example.com" {
		t.Fatalf("%+v", moved)
	}
	third := tokenIn(t, moved)
	visitor.want(410, check(second))

	accept := func(b *browser, token string, changes object) reply {
		body := object{"token": token, "name": "Iris Q.", "password": password, "acceptTerms": true}
		for k, v := range changes {
			body[k] = v
		}
		return b.post("/api/v1/auth/invitations/accept", body)
	}
	refusedWith(t, accept(visitor, third, object{"password": "short"}), 422, "password", "")
	refusedWith(t, accept(visitor, third, object{"acceptTerms": false}), 422, "acceptTerms", "")
	refusedWith(t, accept(visitor, third, object{"name": " "}), 422, "name", "")
	// Registration being closed does not stop someone asked for.
	a.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	// Twice at once: one account taken up, once.
	others := []*browser{a.browser(t), a.browser(t), a.browser(t)}
	var wg sync.WaitGroup
	got := make([]int, len(others))
	for i, b := range others {
		wg.Go(func() { got[i] = accept(b, third, nil).status })
	}
	wg.Wait()
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 410, 410}) {
		t.Fatalf("accepted at once: %v", got)
	}
	v := admin.person(made.User.ID)
	if v.User.Status != "active" || !v.User.EmailVerified || v.User.Name != "Iris Q." || len(v.Consents) != 2 || v.Registration.AcceptedAt == nil || v.Registration.FirstMethod != "password" {
		t.Errorf("%+v", v)
	}
	visitor.want(200, visitor.signIn("iris.q@example.com", password))
	if n := a.count(t, `SELECT count(*) FROM teams WHERE owner_user_id = $1 AND is_personal`, made.User.ID); n != 1 {
		t.Errorf("personal teams: %d", n)
	}
	refusedWith(t, admin.post(userAt(made.User.ID, "/invite"), nil), 409, "", "not waiting")

	// Withdrawn with the account.
	gone := add("Short Stay", "stay@example.com")
	left := tokenIn(t, a.only(t))
	admin.want(204, admin.remove(userAt(gone.User.ID), nil))
	visitor.want(410, check(left))
}

func TestSuspendingActivatingAndDeleting(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.signedInAs(t, "member@example.com")
	memberID, ownerID, outsiderID := a.user(t, "member@example.com"), a.user(t, "owner@example.com"), a.user(t, "outsider@example.com")
	visitor := a.browser(t)
	visitor.want(204, visitor.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	waiting := tokenIn(t, a.only(t))

	admin.want(204, admin.post(userAt(memberID, "/suspend"), nil))
	if member.signedIn() {
		t.Error("still signed in after being suspended")
	}
	visitor.want(403, visitor.signIn("member@example.com", password))
	visitor.want(410, visitor.post("/api/v1/auth/password/check", object{"token": waiting}))
	if m := a.only(t); m.To != "member@example.com" || !strings.Contains(m.Subject, "suspended") {
		t.Errorf("%+v", m)
	}
	refusedWith(t, admin.post(userAt(memberID, "/suspend"), nil), 409, "", "active account")
	refusedWith(t, admin.post(userAt(memberID, "/password-reset"), nil), 409, "", "active account")
	admin.want(204, admin.post(userAt(memberID, "/deactivate"), nil))
	admin.want(204, admin.post(userAt(memberID, "/activate"), nil))
	refusedWith(t, admin.post(userAt(memberID, "/activate"), nil), 409, "", "suspended or deactivated")
	// Being let back brings back neither the sign-in nor the link sent before.
	if member.signedIn() {
		t.Error("the sign-in from before came back")
	}
	visitor.want(410, visitor.post("/api/v1/auth/password/check", object{"token": waiting}))
	member = a.signedInAs(t, "member@example.com")
	a.sent(t)

	// A link for a new password, which the administrator never sees.
	r := admin.want(204, admin.post(userAt(memberID, "/password-reset"), nil))
	link := a.only(t)
	if link.To != "member@example.com" || r.raw != "" {
		t.Errorf("%+v %q", link, r.raw)
	}
	visitor.want(204, visitor.post("/api/v1/auth/password/reset", object{"token": tokenIn(t, link), "password": "another long password"}))
	if member.signedIn() {
		t.Error("the reset left a sign-in")
	}

	// All of them, or none: and which one stopped it.
	both := object{"action": "suspend", "ids": []uuid.UUID{outsiderID, memberID, uuid.New()}}
	admin.want(404, admin.post(adminUsers+"/bulk", both))
	admin.want(204, admin.post(userAt(memberID, "/suspend"), nil))
	refusedWith(t, admin.post(adminUsers+"/bulk", object{"action": "suspend", "ids": []uuid.UUID{outsiderID, memberID}}), 409, "", "Jordan Lee: ")
	if v := admin.person(outsiderID); v.User.Status != "active" {
		t.Errorf("half done: %s", v.User.Status)
	}
	var changed struct{ Changed int }
	admin.want(200, admin.post(adminUsers+"/bulk", object{"action": "deactivate", "ids": []uuid.UUID{outsiderID, memberID}})).into(t, &changed)
	if changed.Changed != 2 {
		t.Errorf("%+v", changed)
	}
	admin.want(422, admin.post(adminUsers+"/bulk", object{"action": "password-reset", "ids": []uuid.UUID{memberID}}))
	admin.want(422, admin.post(adminUsers+"/bulk", object{"action": "delete", "ids": []uuid.UUID{}}))

	// The owner of a team others are in cannot go until it is handed on.
	refusedWith(t, admin.remove(userAt(ownerID), nil), 409, "", "Acme")
	admin.want(204, admin.remove(userAt(memberID), nil))
	admin.want(404, admin.get(userAt(memberID)))
	admin.want(404, admin.remove(userAt(memberID), nil))
	for query, want := range map[string]int{
		`SELECT count(*) FROM team_members WHERE user_id = $1 AND status <> 'removed'`:              0,
		`SELECT count(*) FROM teams WHERE owner_user_id = $1 AND deleted_at IS NULL`:                0,
		`SELECT count(*) FROM user_credentials WHERE user_id = $1`:                                  0,
		`SELECT count(*) FROM user_sessions WHERE user_id = $1 AND revoked_at IS NULL`:              0,
		`SELECT count(*) FROM users WHERE id = $1 AND deleted_at IS NOT NULL AND email IS NOT NULL`: 1,
	} {
		if got := a.count(t, query, memberID); got != want {
			t.Errorf("%s: %d, want %d", query, got, want)
		}
	}
	// The address is free again.
	var again personView
	admin.want(201, admin.post(adminUsers, object{"name": "New Jordan", "email": "member@example.com"})).into(t, &again)
	if again.User.ID == memberID {
		t.Error("the old account came back")
	}
	// Teams, sessions and activity of an account.
	for _, rest := range []string{"/teams", "/sessions", "/activity"} {
		admin.want(200, admin.get(userAt(ownerID, rest)))
		admin.want(404, admin.get(userAt(memberID, rest)))
	}
	if r := admin.get(userAt(ownerID, "/teams")); !strings.Contains(r.raw, "Acme") || !strings.Contains(r.raw, `"isOwner":true`) {
		t.Errorf("%s", r.raw)
	}
	activity := admin.want(200, admin.get(userAt(outsiderID, "/activity")))
	if !strings.Contains(activity.raw, "deactivated this account") && !strings.Contains(activity.raw, "user.deactivated") {
		t.Errorf("%s", activity.raw)
	}
}

func TestAnAdministratorCannotMoveAnAccountToAnotherAddress(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.signedInAs(t, "member@example.com")
	id := a.user(t, "member@example.com")
	a.sent(t)
	refusedWith(t, admin.edit(id, object{"email": "owner@example.com"}), 422, "email", "Another account")
	refusedWith(t, admin.edit(id, object{"email": ""}), 422, "email", "taken away")
	var v personView
	admin.want(200, admin.edit(id, object{"email": "taken.over@example.com", "name": "Jordan L"})).into(t, &v)
	if !v.EmailProposed || *v.User.Email != "member@example.com" || v.User.Name != "Jordan L" {
		t.Errorf("%+v", v)
	}
	link := a.only(t)
	if link.To != "taken.over@example.com" {
		t.Fatalf("%+v", link)
	}
	token := tokenIn(t, link)
	// Whoever receives the link, the administrator included, cannot use it without being the account's person.
	if r := admin.post("/api/v1/auth/email/verify", object{"token": token}); r.status != 403 {
		t.Errorf("followed by someone else: %d %s", r.status, r.raw)
	}
	stranger := a.browser(t)
	stranger.want(401, stranger.post("/api/v1/auth/email/verify", object{"token": token}))
	if got := admin.person(id); *got.User.Email != "member@example.com" {
		t.Fatalf("moved: %s", *got.User.Email)
	}
	member.want(200, member.post("/api/v1/auth/email/verify", object{"token": token}))
	if got := admin.person(id); *got.User.Email != "taken.over@example.com" {
		t.Errorf("not moved: %s", *got.User.Email)
	}
}

type adminRole struct {
	ID          uuid.UUID
	Name        string
	Scope       string
	System      bool
	Locked      bool
	Permissions []string
	UserCount   int
}

func (b *browser) role(id uuid.UUID) adminRole {
	b.t.Helper()
	var r adminRole
	b.want(200, b.get(adminRoles+"/"+id.String())).into(b.t, &r)
	return r
}

func TestManagingRoles(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	at := func(id uuid.UUID, rest ...string) string {
		return adminRoles + "/" + id.String() + strings.Join(rest, "")
	}
	set := func(b *browser, id uuid.UUID, permissions ...string) reply {
		if permissions == nil {
			permissions = []string{}
		}
		return b.change(http.MethodPut, at(id, "/permissions"), object{"permissions": permissions})
	}
	refusedWith(t, root.post(adminRoles, object{"scope": "galaxy", "name": "x"}), 422, "scope", "")
	refusedWith(t, root.post(adminRoles, object{"scope": "platform", "name": "administrator"}), 422, "name", "exists")
	refusedWith(t, root.post(adminRoles, object{"scope": "platform", "name": "x", "permissions": []string{"team:teams.team.read"}}), 422, "permissions", "cannot hold")
	refusedWith(t, root.post(adminRoles, object{"scope": "platform", "name": "x", "permissions": []string{"platform:moon.rock.read"}}), 422, "permissions", "no such")
	refusedWith(t, root.post(adminRoles, object{"scope": "team", "name": "x", "permissions": []string{"team:teams.ownership.update"}}), 422, "permissions", "owner")

	// A permission works at the holder's next request, and stops as soon.
	auditor := a.platformRole(t, root, "Auditor", "member@example.com", "own:profile.profile.read")
	member := a.signedInAs(t, "member@example.com")
	member.want(403, member.get(adminAll+"/audit"))
	root.want(200, set(root, auditor, "platform:audit.log.read", "own:profile.profile.read"))
	member.want(200, member.get(adminAll+"/audit"))
	root.want(200, set(root, auditor))
	member.want(403, member.get(adminAll+"/audit"))

	var members struct {
		Total int
		Items []struct{ Name string }
	}
	root.want(200, root.get(at(auditor, "/members"))).into(t, &members)
	if members.Total != 1 || members.Items[0].Name != "Jordan Lee" || root.role(auditor).UserCount != 1 {
		t.Errorf("%+v", members)
	}
	refusedWith(t, root.remove(at(auditor), nil), 409, "", "still have")
	root.want(200, root.edit(a.user(t, "member@example.com"), object{"roleId": a.role(t, "user")}))
	root.want(204, root.remove(at(auditor), nil))
	root.want(404, root.get(at(auditor)))

	// Fixed and built-in roles.
	superRole, userRole, administrator := a.role(t, "super_admin"), a.role(t, "user"), a.role(t, "administrator")
	refusedWith(t, set(root, superRole), 403, "", "fixed")
	refusedWith(t, set(root, a.ownerRole, "team:teams.team.read"), 403, "", "fixed")
	refusedWith(t, root.patch(at(administrator), object{"name": "Boss"}), 422, "name", "keeps its name")
	root.want(200, root.patch(at(administrator), object{"name": "Administrator", "description": "Runs things."}))
	refusedWith(t, root.remove(at(administrator), nil), 403, "", "built-in")
	// The role everyone who joins gets cannot be given power over the platform.
	refusedWith(t, set(root, userRole, "platform:users.user.read"), 422, "permissions", "Everyone who joins")
	root.want(200, set(root, userRole, "own:profile.profile.read"))

	// A team role every team shares carries what it is no use without, and reaches members at once.
	var shared adminRole
	root.want(201, root.post(adminRoles, object{"scope": "team", "name": "Greeter", "permissions": []string{"team:members.member.invite"}})).into(t, &shared)
	for _, want := range []string{"team:teams.team.read", "team:members.member.read", "team:authorization.role.read", "team:members.member.invite"} {
		if !slices.Contains(shared.Permissions, want) {
			t.Errorf("without %s: %v", want, shared.Permissions)
		}
	}
	owner := a.signedInAs(t, "owner@example.com")
	owner.want(200, owner.patch("/api/v1/teams/"+a.team.String()+"/members/"+a.member.String(), object{"roleId": shared.ID}))
	refusedWith(t, root.remove(at(shared.ID), nil), 409, "", "still have")
	root.want(200, set(root, a.memberRole, "team:teams.team.read", "team:members.member.read"))
	// A role a setting gives cannot be deleted.
	var other adminRole
	root.want(201, root.post(adminRoles, object{"scope": "team", "name": "Starter"})).into(t, &other)
	var settings object
	root.want(200, root.get(adminAll+"/settings")).into(t, &settings)
	settings["defaultTeamRoleId"] = other.ID
	root.want(200, root.change(http.MethodPut, adminAll+"/settings", settings))
	refusedWith(t, root.remove(at(other.ID), nil), 409, "", "settings")
	// A team's own roles are the team's business.
	own := a.customRole(t, owner, "Reviewer")
	root.want(404, root.get(at(own)))
	root.want(404, root.remove(at(own), nil))
	if r := root.get(adminRoles + "?pageSize=100"); strings.Contains(r.raw, "Reviewer") {
		t.Errorf("a team's own role listed: %s", r.raw)
	}

	// Someone who may manage roles, and not much else: nothing they lack goes into a role, or out of one.
	keeper := a.platformRole(t, root, "Role keeper", "outsider@example.com",
		"platform:authorization.role.read", "platform:authorization.role.create", "platform:authorization.role.update", "platform:authorization.role.delete")
	b := a.signedInAs(t, "outsider@example.com")
	refusedWith(t, set(b, keeper), 403, "", "role you hold")
	refusedWith(t, b.post(adminRoles, object{"scope": "platform", "name": "Stronger", "permissions": []string{"platform:users.user.delete"}}), 422, "permissions", "you have yourself")
	refusedWith(t, set(b, administrator), 403, "", "more than you")
	refusedWith(t, b.patch(at(administrator), object{"name": "Administrator"}), 403, "", "more than you")
	var weak adminRole
	b.want(201, b.post(adminRoles, object{"scope": "platform", "name": "Weak", "permissions": []string{"platform:authorization.role.read"}})).into(t, &weak)
	refusedWith(t, set(b, weak.ID, "platform:audit.log.read"), 422, "permissions", "you have yourself")
	b.want(204, b.remove(at(weak.ID), nil))

	var catalogue struct {
		Items []struct{ Key, Scope, Group, Label string }
	}
	root.want(200, root.get(adminAll+"/permissions")).into(t, &catalogue)
	// Modules add their own, billing many of them.
	fewest := 40
	if has("billing") {
		fewest = 50
	}
	if len(catalogue.Items) < fewest {
		t.Errorf("%d permissions", len(catalogue.Items))
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'role.permissions_changed'`); n < 4 {
		t.Errorf("%d changes recorded", n)
	}
}

func TestAdministeringTeams(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	if has("billing") {
		a.billed(t, admin, a.team)
	}
	team := adminTeams + "/" + a.team.String()
	a.sent(t)
	var list struct {
		Total int
		Items []struct{ Name, OwnerName, PlanName string }
	}
	admin.want(200, admin.get(adminTeams+"?q=acme")).into(t, &list)
	if list.Total != 1 || list.Items[0].OwnerName != "Alex Foster" || (list.Items[0].PlanName == "") == has("billing") {
		t.Errorf("%+v", list)
	}
	if r := admin.want(200, admin.get(team+"/members")); !strings.Contains(r.raw, "member@example.com") || strings.Contains(r.raw, "outsider@example.com") {
		t.Errorf("%s", r.raw)
	}
	admin.want(200, admin.post(team+"/archive", nil))
	if has("billing") {
		if n := a.count(t, `SELECT count(*) FROM subscriptions WHERE status = 'active'`); n != 0 {
			t.Error("an archived team is still on a plan")
		}
	}
	if m := a.only(t); m.To != "owner@example.com" || !strings.Contains(m.Text, "archived") {
		t.Errorf("%+v", m)
	}
	admin.want(200, admin.get(adminTeams+"?status=archived"))
	admin.want(200, admin.post(team+"/restore", nil))
	a.sent(t)

	refusedWith(t, admin.post(team+"/owner", object{"memberId": a.owner}), 422, "memberId", "")
	refusedWith(t, admin.post(team+"/owner", object{"memberId": a.membership(t, a.globex, "outsider@example.com")}), 422, "memberId", "")
	admin.want(200, admin.post(team+"/owner", object{"memberId": a.admin}))
	for query, want := range map[string]uuid.UUID{
		`SELECT owner_user_id FROM teams WHERE id = $1`: a.user(t, "teamadmin@example.com"),
	} {
		if got := a.id(t, query, a.team); got != want {
			t.Errorf("owner: %s", got)
		}
	}
	told := map[string]bool{}
	for _, m := range a.sent(t) {
		told[m.To] = true
	}
	if !told["owner@example.com"] || !told["teamadmin@example.com"] {
		t.Errorf("told: %v", told)
	}
	// The former owner can now go.
	admin.want(204, admin.remove(userAt(a.user(t, "owner@example.com")), nil))

	personal := a.id(t, `SELECT id FROM teams WHERE owner_user_id = $1 AND is_personal`, a.user(t, "member@example.com"))
	for _, r := range []reply{
		admin.post(adminTeams+"/"+personal.String()+"/archive", nil), admin.remove(adminTeams+"/"+personal.String(), nil),
	} {
		refusedWith(t, r, 409, "", "personal team")
	}
	admin.want(204, admin.remove(team, nil))
	admin.want(404, admin.get(team))
	admin.want(404, admin.post(team+"/restore", nil))
}

func TestTheAuditLog(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	id := a.user(t, "member@example.com")
	admin.want(204, admin.post(userAt(id, "/suspend"), nil))
	type page struct {
		Total int
		Items []struct{ Action, Category, Actor, TargetName, Description, IP string }
	}
	read := func(query string) page {
		t.Helper()
		var p page
		admin.want(200, admin.get(adminAll+"/audit?"+query)).into(t, &p)
		return p
	}
	found := read("q=suspended&category=account")
	if found.Total != 1 || found.Items[0].Actor != "Priya Menon" || found.Items[0].TargetName != "Jordan Lee" || found.Items[0].Description == "" {
		t.Errorf("%+v", found)
	}
	if got := read("userId=" + id.String()); got.Total == 0 {
		t.Error("nothing about the person")
	}
	if got := read("actorId=" + a.user(t, "admin@example.com").String() + "&from=" + today() + "&to=" + today()); got.Total == 0 {
		t.Error("nothing by the administrator today")
	}
	if got := read("to=2001-01-01"); got.Total != 0 {
		t.Errorf("before time: %d", got.Total)
	}
	for _, query := range []string{"category=gossip", "from=yesterday", "teamId=acme", "sort=action"} {
		admin.want(422, admin.get(adminAll+"/audit?"+query))
	}
}

func TestPlatformSettings(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	admin := a.signedInAs(t, "admin@example.com")
	var settings object
	admin.want(200, admin.get(adminAll+"/settings")).into(t, &settings)
	admin.want(403, admin.change(http.MethodPut, adminAll+"/settings", settings))
	save := func(changes object) reply {
		body := object{}
		for k, v := range settings {
			body[k] = v
		}
		for k, v := range changes {
			body[k] = v
		}
		return root.change(http.MethodPut, adminAll+"/settings", body)
	}
	for field, value := range map[string]any{
		"workspaceName": " ", "supportEmail": "nobody", "timezone": "Mars/Base", "language": "xx", "sessionTimeoutMinutes": 1,
		"teamDirectAdd": "strangers", "requiredFields": []string{"password"}, "termsVersion": "",
		"defaultPlatformRoleId": a.role(t, "administrator"), "defaultTeamRoleId": a.ownerRole, "formerOwnerRoleId": a.role(t, "user"),
	} {
		refusedWith(t, save(object{field: value}), 422, field, "")
	}
	refusedWith(t, save(object{"defaultPlatformRoleId": a.role(t, "super_admin")}), 422, "defaultPlatformRoleId", "")
	bad := []object{{"key": "Size", "label": "Size", "type": "text"}, {"key": "colour", "label": "", "type": "select"}}
	r := save(object{"profileFields": bad})
	for _, field := range []string{"profileFields.0.key", "profileFields.1.label", "profileFields.1.options"} {
		if r.body.Error.Fields[field] == "" {
			t.Errorf("%s: %s", field, r.raw)
		}
	}
	root.want(200, save(object{
		"allowRegistration": false, "timezone": "Asia/Kolkata", "language": "hi",
		"profileFields": []object{{"key": "size", "label": "Shirt size", "type": "select", "options": []string{"S", " M ", "S"}, "required": false}},
	}))
	visitor := a.browser(t)
	if c := visitor.want(200, visitor.get("/api/v1/auth/config")); !strings.Contains(c.raw, `"allowRegistration":false`) {
		t.Errorf("%s", c.raw)
	}
	var made personView
	admin.want(201, admin.post(adminUsers, object{"name": "Zed", "email": "zed@example.com"})).into(t, &made)
	if n := a.count(t, `SELECT count(*) FROM user_profiles WHERE user_id = $1 AND timezone = 'Asia/Kolkata' AND language = 'hi'`, made.User.ID); n != 1 {
		t.Error("the new account did not start with the installation's time zone")
	}
	member := a.signedInAs(t, "member@example.com")
	if p := member.want(200, member.get("/api/v1/profile")); !strings.Contains(p.raw, "Shirt size") || !strings.Contains(p.raw, `["S","M"]`) {
		t.Errorf("%s", p.raw)
	}
	// A field taken away keeps what people wrote, and shows none of it.
	a.exec(t, `UPDATE user_profiles SET custom_fields = '{"size": "M"}' WHERE user_id = $1`, a.user(t, "member@example.com"))
	root.want(200, save(object{"profileFields": []object{}}))
	if p := member.want(200, member.get("/api/v1/profile")); !strings.Contains(p.raw, `"customFields":{}`) {
		t.Errorf("%s", p.raw)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'settings.changed'`); n != 2 {
		t.Errorf("%d changes recorded", n)
	}
}

type dashboard struct {
	Totals        struct{ Users, ActiveUsers, Teams, Invitations int }
	Users         struct{ Trend []int }
	Registrations []struct{ Current, Previous int }
	SignIns       struct{ Total int }
	Payments      []struct {
		Currency                                   string
		ReceivedMinor, AwaitedMinor, RefundedMinor int64
	}
	RecentUsers  []struct{ Name string }
	Activity     []struct{ Action string }
	LargestTeams []struct {
		Name    string
		Members int
	}
	Health []struct{ Name, Status string }
}

func TestTheDashboard(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	if has("billing") {
		invoice := a.billed(t, root, a.team)
		first := root.pay(invoice.ID, cash(3000))
		root.giveBack(first.ID, 500)
		waiting := cash(100)
		waiting["status"] = "pending"
		root.pay(invoice.ID, waiting)
	}
	owner := a.signedInAs(t, "owner@example.com")
	a.invite(t, owner, "pending@example.com", a.memberRole)
	read := func(b *browser, query string) (dashboard, string) {
		t.Helper()
		var d dashboard
		r := b.want(200, b.get(adminAll+"/dashboard"+query))
		r.into(t, &d)
		return d, r.raw
	}
	d, raw := read(root, "?range=7d")
	if strings.Contains(raw, `"payments"`) != has("billing") {
		t.Errorf("payments belong to billing: %s", raw)
	}
	if d.Totals.Users != 6 || d.Totals.Teams != 2 || d.Totals.Invitations != 1 || d.Totals.ActiveUsers < 2 {
		t.Errorf("totals: %+v", d.Totals)
	}
	if len(d.Registrations) != 7 || d.Registrations[6].Current != 6 || len(d.Users.Trend) != 7 || d.Users.Trend[6] != 6 || d.Users.Trend[0] != 0 || d.SignIns.Total < 2 {
		t.Errorf("series: %+v %+v %+v", d.Registrations, d.Users, d.SignIns)
	}
	if has("billing") && (len(d.Payments) != 1 || d.Payments[0].ReceivedMinor != 2500 || d.Payments[0].AwaitedMinor != 100 || d.Payments[0].RefundedMinor != 500) {
		t.Errorf("payments: %+v", d.Payments)
	}
	if len(d.RecentUsers) != 5 || len(d.Activity) == 0 || len(d.LargestTeams) != 2 || d.LargestTeams[0].Name != "Acme" || d.LargestTeams[0].Members != 3 {
		t.Errorf("lists: %+v %+v %+v", d.RecentUsers, d.Activity, d.LargestTeams)
	}
	state := func(d dashboard, name string) string {
		for _, h := range d.Health {
			if h.Name == name {
				return h.Status
			}
		}
		return "absent"
	}
	if state(d, "worker") != "down" || state(d, "messages") != "ok" {
		t.Errorf("health: %+v", d.Health)
	}
	if err := app.Beat(context.Background(), a.infra.Redis); err != nil {
		t.Fatal(err)
	}
	a.exec(t, `UPDATE notification_deliveries SET status = 'failed' WHERE id = (SELECT id FROM notification_deliveries LIMIT 1)`)
	d, _ = read(root, "")
	if state(d, "worker") != "ok" || state(d, "messages") != "degraded" || len(d.Registrations) != 30 {
		t.Errorf("health: %+v", d.Health)
	}
	root.want(422, root.get(adminAll+"/dashboard?range=1y"))

	// Each part is for those who may see what it counts.
	a.platformRole(t, root, "Watcher", "outsider@example.com", "platform:dashboard.dashboard.read")
	watcher := a.signedInAs(t, "outsider@example.com")
	d, raw = read(watcher, "")
	parts := []string{`"recentUsers":null`, `"activity":null`, `"largestTeams":null`}
	if has("billing") {
		parts = append(parts, `"payments":null`)
	}
	for _, part := range parts {
		if !strings.Contains(raw, part) {
			t.Errorf("without %s: %s", part, raw)
		}
	}
	if d.Totals.Users != 6 || strings.Contains(raw, "Acme") || strings.Contains(raw, "Jordan") {
		t.Errorf("%s", raw)
	}
}
