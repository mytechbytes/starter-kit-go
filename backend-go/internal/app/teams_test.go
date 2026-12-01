package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// acme is the sample team the tests work in, with the ids its addresses need.
type acme struct {
	site
	team, globex                         uuid.UUID
	owner, admin, member                 uuid.UUID // memberships in Acme
	teamAdminRole, memberRole, ownerRole uuid.UUID
}

func withAcme(t *testing.T) acme {
	t.Helper()
	return withAcmeOn(t)
}

// withAcmeOn is withAcme with something changed in what the server stands on.
func withAcmeOn(t *testing.T, change ...func(*world, string)) acme {
	t.Helper()
	s := serve(t, seeded(t), change...)
	a := acme{site: s, team: s.team(t, "Acme"), globex: s.team(t, "Globex")}
	a.owner = a.membership(t, a.team, "owner@example.com")
	a.admin = a.membership(t, a.team, "teamadmin@example.com")
	a.member = a.membership(t, a.team, "member@example.com")
	a.ownerRole, a.teamAdminRole, a.memberRole = s.role(t, "team_owner"), s.role(t, "team_admin"), s.role(t, "member")
	return a
}

func (a acme) membership(t *testing.T, team uuid.UUID, email string) uuid.UUID {
	t.Helper()
	return a.id(t, `SELECT m.id FROM team_members m JOIN users u ON u.id = m.user_id WHERE m.team_id = $1 AND u.email = $2`, team, email)
}

// at is an address within a team.
func at(team uuid.UUID, rest ...string) string {
	return "/api/v1/teams/" + team.String() + strings.Join(rest, "")
}

type listed struct {
	ID       uuid.UUID
	Kind     string
	Name     string
	Email    *string
	Status   string
	RoleName string
	IsOwner  bool
	IsYou    bool
	// Manageable is whether the one asking may change them.
	Manageable bool
}

type people struct {
	Items []listed
	Total int
}

func (p people) emails() []string {
	out := []string{}
	for _, item := range p.Items {
		out = append(out, *item.Email)
	}
	slices.Sort(out)
	return out
}

type teamView struct {
	ID          uuid.UUID
	Name        string
	LogoURL     *string
	IsOwner     bool
	RoleName    string
	MemberCount int
	MemberID    uuid.UUID
	ArchivedAt  *string
	Permissions []string
}

type invitationView struct {
	ID     uuid.UUID
	Email  string
	Status string
}

func (b *browser) people(path string) people {
	b.t.Helper()
	var p people
	b.want(200, b.get(path)).into(b.t, &p)
	return p
}

func (b *browser) team(id uuid.UUID) teamView {
	b.t.Helper()
	var v teamView
	b.want(200, b.get(at(id))).into(b.t, &v)
	return v
}

// invite sends an invitation and returns the token in the message.
func (a acme) invite(t *testing.T, b *browser, email string, role uuid.UUID) (invitationView, string) {
	t.Helper()
	var v invitationView
	a.sent(t) // news of earlier changes
	b.want(201, b.post(at(a.team, "/invitations"), object{"email": email, "roleId": role})).into(t, &v)
	message := a.only(t)
	if message.To != email || !strings.Contains(message.Text, a.url+"/team-invitation#token=") {
		t.Fatalf("invitation message: %+v", message)
	}
	return v, tokenIn(t, message)
}

// customRole makes a custom role in Acme.
func (a acme) customRole(t *testing.T, b *browser, name string, permissions ...string) uuid.UUID {
	t.Helper()
	var role struct{ ID uuid.UUID }
	b.want(201, b.post(at(a.team, "/roles"), object{"name": name, "permissions": permissions})).into(t, &role)
	return role.ID
}

// teamRoutes lists every address that names a team, with the other ids it takes.
func teamRoutes(t *testing.T, s site) [][2]string {
	t.Helper()
	var found [][2]string
	router, ok := routerFor(t, s.infra.Config, s.modules).(chi.Router)
	if !ok {
		t.Fatal("not a chi router")
	}
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		// Administration names teams too, and is guarded by the platform's permissions instead (admin_test.go).
		if strings.Contains(route, "{teamId}") && !strings.HasPrefix(route, "/api/v1/admin/") {
			found = append(found, [2]string{method, route})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// Isolation: nobody outside a team learns anything from, or changes anything through, any address that names it. The
// routes are read from the router, so that a new one is covered without anyone remembering to add it here.
func TestEveryTeamAddressIsClosedToOutsiders(t *testing.T) {
	a := withAcme(t)
	ownerB := a.signedInAs(t, "owner@example.com")
	invitation, _ := a.invite(t, ownerB, "pending@example.com", a.memberRole)
	custom := a.customRole(t, ownerB, "Reviewer")
	invoice, _, billed := a.billedAndPaid(t, a.signedInAs(t, "admin@example.com"))
	// A key and a webhook of the team's, and what they have, where the program has them.
	key, hook, delivery := uuid.New(), uuid.New(), uuid.New()
	kept := `''`
	if has("integrations") {
		ownerB.makeKey(a.team, "Program", []string{"team:teams.team.read"})
		key = ownerB.keys(a.team).Items[0].ID
		hook, _ = ownerB.addHook(a.team, "https://hooks.example.com/in", "team.updated")
		ownerB.want(202, ownerB.post(hooksOf(a.team, "/", hook.String(), "/test"), nil))
		delivery = ownerB.deliveries(a.team, hook).Items[0].ID
		kept = `concat_ws('|',
			(SELECT string_agg(concat(id, revoked_at), ',' ORDER BY id) FROM api_keys),
			(SELECT string_agg(concat(id, url, enabled, encode(secret, 'hex')), ',' ORDER BY id) FROM webhooks),
			(SELECT count(*) FROM webhook_deliveries))`
	}
	checkout := uuid.New()
	if has("billing") {
		a.exec(t, `INSERT INTO checkouts (id, invoice_id, team_id, provider, status, amount_minor, currency, expires_at)
			VALUES ($1, $2, $3, 'razorpay', 'open', 100, 'USD', now() + interval '1 day')`, checkout, invoice, a.team)
		billed = `concat_ws('|', ` + billed + `, (SELECT string_agg(concat(id, status, checked_at), ',' ORDER BY id) FROM checkouts))`
	}

	routes := teamRoutes(t, a.site)
	if len(routes) < 22 {
		t.Fatalf("only %d team routes found: %v", len(routes), routes)
	}
	snapshot := func() string {
		var out string
		if err := a.db.Pool.QueryRow(t.Context(), `SELECT concat_ws('|',
			(SELECT string_agg(concat(id, name, owner_user_id, archived_at, deleted_at, logo_file_id), ',' ORDER BY id) FROM teams),
			(SELECT string_agg(concat(id, status), ',' ORDER BY id) FROM team_members),
			(SELECT string_agg(concat(member_id, role_id), ',' ORDER BY member_id) FROM team_member_roles),
			(SELECT string_agg(concat(id, status, sent_count), ',' ORDER BY id) FROM team_invitations),
			(SELECT string_agg(concat(id, name), ',' ORDER BY id) FROM roles),
			(SELECT count(*) FROM role_permissions),
			`+billed+`,
			`+kept+`,
			(SELECT count(*) FROM user_sessions WHERE active_team_id IS NOT NULL))`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	strangers := map[string]*browser{
		"someone in another team": a.signedInAs(t, "outsider@example.com"),
		// The platform's permissions open no team.
		"the super administrator": a.signedInAs(t, "superadmin@example.com"),
	}
	anonymous := a.browser(t)
	before := snapshot()
	for _, route := range routes {
		method := route[0]
		path := strings.NewReplacer(
			"{teamId}", a.team.String(), "{memberId}", a.member.String(),
			"{invitationId}", invitation.ID.String(), "{roleId}", custom.String(), "{invoiceId}", invoice.String(),
			"{keyId}", key.String(), "{webhookId}", hook.String(), "{deliveryId}", delivery.String(), "{checkoutId}", checkout.String(),
			"{creditNoteId}", uuid.NewString(),
		).Replace(route[1])
		if strings.Contains(path, "{") {
			t.Fatalf("this test does not know how to fill %s", route[1])
		}
		body := object{"name": "Mine now", "email": "outsider@example.com", "roleId": a.memberRole, "memberId": a.member,
			"currentPassword": password, "permissions": []string{}}
		for who, b := range strangers {
			r := b.change(method, path, body)
			if r.status != 404 || r.body.Error.Code != "not_found" || strings.Contains(r.raw, "Acme") {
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
	// A team that does not exist, and what is no id, look the same.
	b := strangers["someone in another team"]
	b.want(404, b.get(at(uuid.New())))
	b.want(404, b.get("/api/v1/teams/acme"))

	// A member reads, and changes nothing.
	member := a.signedInAs(t, "member@example.com")
	for _, route := range routes {
		method, pattern := route[0], route[1]
		allowed := method == "GET" && !strings.HasSuffix(pattern, "/invitations") ||
			strings.HasSuffix(pattern, "/switch") || strings.HasSuffix(pattern, "/leave") ||
			// Putting the checklist away changes nothing of the team's: it is the member's own affair.
			strings.HasSuffix(pattern, "/onboarding/dismiss")
		if strings.Contains(pattern, "/billing") {
			allowed = false // what a team pays is for those who run it
		}
		if method == "GET" && strings.HasSuffix(pattern, "/invitations") {
			allowed = true // seeing members includes seeing who is invited
		}
		if allowed {
			continue
		}
		path := strings.NewReplacer(
			"{teamId}", a.team.String(), "{memberId}", a.admin.String(),
			"{invitationId}", invitation.ID.String(), "{roleId}", custom.String(), "{invoiceId}", invoice.String(),
			"{creditNoteId}", uuid.NewString(),
		).Replace(pattern)
		r := member.change(method, path, object{"name": "x", "email": "x@example.com", "roleId": a.memberRole})
		if r.status != 403 {
			t.Errorf("%s as a member: %d %s", route, r.status, r.raw)
		}
	}
	if after := snapshot(); after != before {
		t.Errorf("a member changed something:\n%s\n%s", before, after)
	}
}

// An id belonging to one team is nothing in another, even to that other team's owner.
func TestIdsOfAnotherTeamLeadNowhere(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	invitation, _ := a.invite(t, owner, "pending@example.com", a.memberRole)
	custom := a.customRole(t, owner, "Reviewer")

	stranger := a.signedInAs(t, "outsider@example.com") // owns Globex
	g := a.globex
	for _, r := range []reply{
		stranger.get(at(g, "/members/", a.member.String())),
		stranger.patch(at(g, "/members/", a.member.String()), object{"roleId": a.memberRole}),
		stranger.post(at(g, "/members/", a.member.String(), "/suspend"), nil),
		stranger.remove(at(g, "/members/", a.member.String()), nil),
		stranger.post(at(g, "/invitations/", invitation.ID.String(), "/resend"), nil),
		stranger.remove(at(g, "/invitations/", invitation.ID.String()), nil),
		stranger.patch(at(g, "/roles/", custom.String()), object{"name": "Taken", "permissions": []string{}}),
		stranger.remove(at(g, "/roles/", custom.String()), nil),
		stranger.post(at(g, "/ownership"), object{"memberId": a.member, "currentPassword": password}),
	} {
		if r.status != 404 && !(r.status == 422 && r.body.Error.Fields["memberId"] != "") {
			t.Errorf("%d %s", r.status, r.raw)
		}
	}
	// Acme's role cannot be given in Globex, nor a platform role anywhere.
	for _, role := range []uuid.UUID{custom, a.role(t, "super_admin")} {
		r := stranger.want(422, stranger.post(at(g, "/invitations"), object{"email": "n@example.com", "roleId": role}))
		if r.body.Error.Fields["roleId"] == "" {
			t.Errorf("%s", r.raw)
		}
	}
	if got := stranger.people(at(g, "/members")).emails(); !slices.Equal(got, []string{"outsider@example.com"}) {
		t.Errorf("Globex lists %v", got)
	}
	var roles struct{ Items []struct{ Name string } }
	stranger.want(200, stranger.get(at(g, "/roles"))).into(t, &roles)
	if slices.ContainsFunc(roles.Items, func(r struct{ Name string }) bool { return r.Name == "Reviewer" }) {
		t.Error("another team's role is listed")
	}
	var list struct{ Items []teamView }
	stranger.want(200, stranger.get("/api/v1/teams")).into(t, &list)
	for _, team := range list.Items {
		if team.ID == a.team {
			t.Error("another team is listed")
		}
	}
	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE status = 'pending'`); n != 1 {
		t.Errorf("%d pending invitations", n)
	}
}

func TestCreatingAndSwitchingTeams(t *testing.T) {
	a := withAcme(t)
	b := a.signedInAs(t, "member@example.com")

	b.want(422, b.post("/api/v1/teams", object{"name": "  "}))
	b.want(422, b.post("/api/v1/teams", object{"name": "Fine", "description": strings.Repeat("x", 501)}))
	var made teamView
	b.want(201, b.post("/api/v1/teams", object{"name": "Side project", "description": "Weekends"})).into(t, &made)
	if !made.IsOwner || made.RoleName != "Team Owner" || made.MemberCount != 1 || !slices.Contains(made.Permissions, "team:teams.ownership.update") {
		t.Fatalf("%+v", made)
	}

	// The choice is remembered by this session, and by the next.
	r := b.want(200, b.post(at(made.ID, "/switch"), nil))
	var switched session
	r.into(t, &switched)
	if *switched.ActiveTeamID != made.ID || !slices.Contains(switched.TeamPermissions, "team:teams.team.delete") {
		t.Fatalf("%s", r.raw)
	}
	if got := b.want(200, b.get("/api/v1/auth/me")); !strings.Contains(got.raw, `"activeTeamId":"`+made.ID.String()) {
		t.Errorf("%s", got.raw)
	}
	again := a.signedInAs(t, "member@example.com")
	if got := again.want(200, again.get("/api/v1/auth/me")); !strings.Contains(got.raw, `"activeTeamId":"`+made.ID.String()) {
		t.Errorf("a new sign-in: %s", got.raw)
	}
	b.want(404, b.post(at(a.globex, "/switch"), nil))

	// The list is searched as typed, ordered and paged.
	var list struct {
		Items []teamView
		Total int
	}
	b.want(200, b.get("/api/v1/teams?q=side")).into(t, &list)
	if list.Total != 1 || list.Items[0].Name != "Side project" {
		t.Errorf("%+v", list)
	}
	b.want(200, b.get("/api/v1/teams?q=%25")).into(t, &list)
	if list.Total != 0 {
		t.Errorf("%% is a character, not any text: %+v", list)
	}
	b.want(200, b.get("/api/v1/teams?sort=-name&pageSize=1")).into(t, &list)
	if list.Total != 3 || len(list.Items) != 1 || list.Items[0].Name != "Side project" {
		t.Errorf("%+v", list)
	}
	b.want(422, b.get("/api/v1/teams?sort=owner"))
	b.want(422, b.get("/api/v1/teams?status=gone"))

	var detail teamView
	b.want(200, b.patch(at(made.ID), object{"name": "Main project", "invitationDays": 3, "defaultRoleId": a.teamAdminRole})).into(t, &detail)
	if detail.Name != "Main project" {
		t.Errorf("%+v", detail)
	}
	b.want(422, b.patch(at(made.ID), object{"name": "x", "invitationDays": 31}))
	b.want(422, b.patch(at(made.ID), object{"name": "x", "defaultRoleId": a.ownerRole}))
	b.want(201, b.post(at(made.ID, "/invitations"), object{"email": "default@example.com"}))
	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE email = 'default@example.com' AND role_id = $1
		AND expires_at BETWEEN now() + interval '71 hours' AND now() + interval '73 hours'`, a.teamAdminRole); n != 1 {
		t.Error("the team's default role and time were not used")
	}
}

func TestInvitingSomeoneNew(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	invitation, token := a.invite(t, owner, "nia@example.com", a.teamAdminRole)
	if invitation.Status != "pending" {
		t.Fatalf("%+v", invitation)
	}
	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE token_hash = convert_to($1, 'UTF8')`, token); n != 0 {
		t.Error("the token itself is stored")
	}
	owner.want(409, owner.post(at(a.team, "/invitations"), object{"email": "NIA@example.com"}))
	owner.want(409, owner.post(at(a.team, "/invitations"), object{"email": "member@example.com"}))
	listed := owner.people(at(a.team, "/members?status=invited"))
	if listed.Total != 1 || listed.Items[0].Kind != "invitation" || listed.Items[0].RoleName != "Team Admin" {
		t.Errorf("%+v", listed)
	}

	b := a.browser(t)
	var offer struct {
		Email, TeamName, RoleName, InvitedBy string
		HasAccount                           bool
	}
	b.want(200, b.post("/api/v1/team-invitations/check", object{"token": token})).into(t, &offer)
	if offer.Email != "nia@example.com" || offer.TeamName != "Acme" || offer.RoleName != "Team Admin" || offer.HasAccount {
		t.Fatalf("%+v", offer)
	}
	b.want(401, b.post("/api/v1/team-invitations/accept", object{"token": token}))
	b.want(422, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "Nia", "password": "short", "acceptTerms": true}))
	// The address is the invitation's, whatever is sent.
	r := b.want(200, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "Nia",
		"email": "someone-else@example.com", "password": "a good password", "acceptTerms": true}))
	if r.body.Status != "signed_in" || !b.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	if v := b.team(a.team); v.RoleName != "Team Admin" {
		t.Errorf("%+v", v)
	}
	if n := a.count(t, `SELECT count(*) FROM users WHERE email = 'nia@example.com' AND status = 'active' AND email_verified_at IS NOT NULL`); n != 1 {
		t.Error("the account is not active and confirmed")
	}
	if n := a.count(t, `SELECT count(*) FROM users WHERE email = 'someone-else@example.com'`); n != 0 {
		t.Error("another address was used")
	}
	messages := a.sent(t)
	if len(messages) != 1 || messages[0].To != "owner@example.com" || !strings.Contains(messages[0].Subject, "joined Acme") {
		t.Errorf("%+v", messages)
	}
	b.want(410, b.post("/api/v1/team-invitations/check", object{"token": token}))
	b.want(410, b.post("/api/v1/team-invitations/accept", object{"token": token}))
	b.want(410, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "N", "password": "a good password", "acceptTerms": true}))
}

func TestInvitingSomeoneWithAnAccount(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	_, token := a.invite(t, owner, "outsider@example.com", a.memberRole)

	b := a.browser(t)
	if r := b.want(200, b.post("/api/v1/team-invitations/check", object{"token": token})); !strings.Contains(r.raw, `"hasAccount":true`) {
		t.Errorf("%s", r.raw)
	}
	b.want(409, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "X", "password": "a good password", "acceptTerms": true}))
	wrong := a.signedInAs(t, "member@example.com")
	if r := wrong.want(403, wrong.post("/api/v1/team-invitations/accept", object{"token": token})); !strings.Contains(r.body.Error.Message, "outsider@example.com") {
		t.Errorf("%s", r.raw)
	}
	invitee := a.signedInAs(t, "outsider@example.com")
	invitee.want(404, invitee.get(at(a.team)))
	a.exec(t, `UPDATE users SET email_verified_at = NULL WHERE email = 'outsider@example.com'`)
	invitee.want(403, invitee.post("/api/v1/team-invitations/accept", object{"token": token}))
	a.exec(t, `UPDATE users SET email_verified_at = now() WHERE email = 'outsider@example.com'`)
	invitee.want(200, invitee.post("/api/v1/team-invitations/accept", object{"token": token}))
	if v := invitee.team(a.team); v.RoleName != "Member" || v.MemberCount != 4 {
		t.Errorf("%+v", v)
	}
	invitee.want(410, invitee.post("/api/v1/team-invitations/accept", object{"token": token}))
}

func TestAnUnconfirmedAccountGivesWayToTheInvited(t *testing.T) {
	a := withAcme(t)
	stranger := a.browser(t)
	stranger.want(200, stranger.post("/api/v1/auth/register", registration("nia@example.com", "the stranger's password")))
	a.sent(t)
	owner := a.signedInAs(t, "owner@example.com")
	_, token := a.invite(t, owner, "nia@example.com", a.memberRole)

	b := a.browser(t)
	b.want(200, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "Nia", "password": "a good password", "acceptTerms": true}))
	stranger.want(401, stranger.signIn("nia@example.com", "the stranger's password"))
	b.want(200, a.browser(t).signIn("nia@example.com", "a good password"))
}

func TestClosedRegistrationHoldsForTheInvited(t *testing.T) {
	a := withAcme(t)
	a.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	owner := a.signedInAs(t, "owner@example.com")
	_, token := a.invite(t, owner, "nia@example.com", a.memberRole)
	b := a.browser(t)
	r := b.want(403, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "Nia", "password": "a good password", "acceptTerms": true}))
	if r.body.Error.Code != "registration_closed" {
		t.Errorf("%s", r.raw)
	}
}

func TestTheLifeOfAnInvitation(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	b := a.browser(t)
	check := func(status int, token string) {
		t.Helper()
		b.want(status, b.post("/api/v1/team-invitations/check", object{"token": token}))
	}
	standing := func(id uuid.UUID) string {
		t.Helper()
		var list struct{ Items []invitationView }
		owner.want(200, owner.get(at(a.team, "/invitations"))).into(t, &list)
		for _, item := range list.Items {
			if item.ID == id {
				return item.Status
			}
		}
		return "missing"
	}

	invitation, first := a.invite(t, owner, "nia@example.com", a.memberRole)
	path := at(a.team, "/invitations/", invitation.ID.String())
	if r := owner.want(429, owner.post(path+"/resend", nil)); r.header.Get("Retry-After") == "" {
		t.Error("no wait given")
	}

	a.exec(t, `UPDATE team_invitations SET expires_at = now() - interval '1 second', last_sent_at = now() - interval '2 minutes'`)
	check(410, first)
	if standing(invitation.ID) != "expired" {
		t.Error(standing(invitation.ID))
	}
	if p := owner.people(at(a.team, "/members?status=expired")); p.Total != 1 {
		t.Errorf("%+v", p)
	}
	owner.want(200, owner.post(path+"/resend", nil))
	second := tokenIn(t, a.only(t))
	check(410, first)
	check(200, second)

	owner.want(204, owner.remove(path, nil))
	check(410, second)
	if standing(invitation.ID) != "cancelled" {
		t.Error(standing(invitation.ID))
	}
	owner.want(409, owner.post(path+"/resend", nil))
	owner.want(409, owner.remove(path, nil))

	// Cancelled, so the address can be invited afresh; and it can decline.
	declined, third := a.invite(t, owner, "nia@example.com", a.memberRole)
	b.want(204, b.post("/api/v1/team-invitations/reject", object{"token": third}))
	check(410, third)
	if standing(declined.ID) != "rejected" {
		t.Error(standing(declined.ID))
	}

	// An expired one does not stand in the way of a new one.
	old, _ := a.invite(t, owner, "other@example.com", a.memberRole)
	a.exec(t, `UPDATE team_invitations SET expires_at = now() - interval '1 second' WHERE id = $1`, old.ID)
	a.invite(t, owner, "other@example.com", a.memberRole)
	if standing(old.ID) != "cancelled" {
		t.Error(standing(old.ID))
	}

	// Nobody's inbox can be filled.
	for i := 0; ; i++ {
		var v invitationView
		r := owner.post(at(a.team, "/invitations"), object{"email": "flood@example.com"})
		if r.status == 429 {
			break
		}
		if i > 10 {
			t.Fatal("invitations to one address are not limited")
		}
		owner.want(201, r).into(t, &v)
		owner.want(204, owner.remove(at(a.team, "/invitations/", v.ID.String()), nil))
	}
}

func TestOneInvitationAcceptedTwiceAtOnce(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	_, token := a.invite(t, owner, "outsider@example.com", a.memberRole)
	first, second := a.signedInAs(t, "outsider@example.com"), a.signedInAs(t, "outsider@example.com")

	results := make(chan int, 2)
	for _, b := range []*browser{first, second} {
		go func() { results <- b.post("/api/v1/team-invitations/accept", object{"token": token}).status }()
	}
	got := []int{<-results, <-results}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 410}) {
		t.Errorf("%v", got)
	}
	if n := a.count(t, `SELECT count(*) FROM team_members WHERE team_id = $1`, a.team); n != 4 {
		t.Errorf("%d memberships", n)
	}
}

func TestInvitationsDoNotOutliveTheRightToSendThem(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	admin := a.signedInAs(t, "teamadmin@example.com")
	b := a.browser(t)
	check := func(status int, token string) {
		t.Helper()
		b.want(status, b.post("/api/v1/team-invitations/check", object{"token": token}))
	}
	asMember := object{"roleId": a.memberRole}
	asAdmin := object{"roleId": a.teamAdminRole}
	memberPath := at(a.team, "/members/", a.admin.String())

	_, token := a.invite(t, admin, "one@example.com", a.teamAdminRole)
	check(200, token)
	// Demoted: the link would give more than its sender now may.
	owner.want(200, owner.patch(memberPath, asMember))
	check(410, token)
	b.want(410, b.post("/api/v1/team-invitations/register", object{"token": token, "firstName": "X", "password": "a good password", "acceptTerms": true}))
	owner.want(200, owner.patch(memberPath, asAdmin))
	check(200, token)

	// Suspended or removed: what they sent is cancelled, and stays so.
	owner.want(200, owner.post(memberPath+"/suspend", nil))
	owner.want(200, owner.post(memberPath+"/reactivate", nil))
	check(410, token)
	_, token = a.invite(t, admin, "two@example.com", a.memberRole)
	owner.want(204, owner.remove(memberPath, nil))
	check(410, token)

	// An account that is switched off no longer invites.
	a.sent(t)
	_, token = a.invite(t, owner, "three@example.com", a.memberRole)
	a.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'owner@example.com'`)
	check(410, token)
}

func TestNobodyGivesMoreThanTheyHave(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	admin := a.signedInAs(t, "teamadmin@example.com")
	refused := func(status int, r reply) {
		t.Helper()
		admin.want(status, r)
	}
	asMember := object{"roleId": a.memberRole}

	refused(403, admin.patch(at(a.team, "/members/", a.owner.String()), asMember))
	refused(403, admin.remove(at(a.team, "/members/", a.owner.String()), nil))
	refused(403, admin.patch(at(a.team, "/members/", a.admin.String()), asMember))
	refused(403, admin.post(at(a.team, "/members/", a.admin.String(), "/suspend"), nil))
	refused(422, admin.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.ownerRole}))
	refused(422, admin.post(at(a.team, "/invitations"), object{"email": "x@example.com", "roleId": a.ownerRole}))
	refused(403, admin.post(at(a.team, "/roles"), object{"name": "Mine", "permissions": []string{}}))
	refused(403, admin.post(at(a.team, "/ownership"), object{"memberId": a.admin, "currentPassword": password}))
	// Not even the owner gives the owner's role away like any other.
	owner.want(422, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.ownerRole}))
	owner.want(403, owner.patch(at(a.team, "/members/", a.owner.String()), asMember))
	owner.want(409, owner.post(at(a.team, "/leave"), nil))
	// The owner is protected for being the owner, whatever role they happen to hold.
	ownersRole := `UPDATE team_member_roles SET role_id = $2 WHERE member_id = $1`
	a.exec(t, ownersRole, a.owner, a.memberRole)
	refused(403, admin.patch(at(a.team, "/members/", a.owner.String()), asMember))
	refused(403, admin.post(at(a.team, "/members/", a.owner.String(), "/suspend"), nil))
	refused(403, admin.remove(at(a.team, "/members/", a.owner.String()), nil))
	a.exec(t, ownersRole, a.owner, a.ownerRole)

	var list people
	admin.want(200, admin.get(at(a.team, "/members"))).into(t, &list)
	for _, p := range list.Items {
		if want := *p.Email == "member@example.com"; p.Manageable != want {
			t.Errorf("%s manageable = %v", *p.Email, p.Manageable)
		}
	}

	// Someone who manages people can do no more with them than their own role allows.
	inviter := a.customRole(t, owner, "Inviter", "team:members.member.invite")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": inviter}))
	member := a.signedInAs(t, "member@example.com")
	member.want(422, member.post(at(a.team, "/invitations"), object{"email": "x@example.com", "roleId": a.teamAdminRole}))
	member.want(201, member.post(at(a.team, "/invitations"), object{"email": "x@example.com", "roleId": a.memberRole}))
	// Nor send again an invitation to a role above their own.
	a.sent(t)
	invitation, _ := a.invite(t, owner, "boss@example.com", a.teamAdminRole)
	a.exec(t, `UPDATE team_invitations SET last_sent_at = now() - interval '2 minutes'`)
	member.want(403, member.post(at(a.team, "/invitations/", invitation.ID.String(), "/resend"), nil))

	people := a.customRole(t, owner, "People", "team:members.member.update", "team:members.member.remove")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": people}))
	member.want(403, member.patch(at(a.team, "/members/", a.admin.String()), asMember))
	member.want(403, member.post(at(a.team, "/members/", a.admin.String(), "/suspend"), nil))
	member.want(403, member.remove(at(a.team, "/members/", a.admin.String()), nil))
}

func TestTeamRoles(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	roles := at(a.team, "/roles")

	var made struct {
		ID          uuid.UUID
		Permissions []string
		Editable    bool
	}
	owner.want(201, owner.post(roles, object{"name": "Keeper", "permissions": []string{
		"team:authorization.role.create", "team:authorization.role.update", "team:authorization.role.delete"}})).into(t, &made)
	// What the choice is no use without comes with it.
	for _, p := range []string{"team:teams.team.read", "team:authorization.role.read"} {
		if !slices.Contains(made.Permissions, p) {
			t.Errorf("%s missing from %v", p, made.Permissions)
		}
	}
	if !made.Editable {
		t.Error("not editable by the owner")
	}
	for _, body := range []object{
		{"name": "keeper", "permissions": []string{}},
		{"name": "MEMBER", "permissions": []string{}},
		{"name": "", "permissions": []string{}},
		{"name": "Other", "permissions": []string{"team:teams.ownership.update"}},
		{"name": "Other", "permissions": []string{"platform:users.user.read"}},
		{"name": "Other", "permissions": []string{"team:nothing.at.all"}},
	} {
		owner.want(422, owner.post(roles, body))
	}

	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": made.ID}))
	keeper := a.signedInAs(t, "member@example.com")
	// They hold nothing about members beyond what came with the role, so can give nothing about them.
	keeper.want(422, keeper.post(roles, object{"name": "Boss", "permissions": []string{"team:members.member.remove"}}))
	weak := a.customRole(t, keeper, "Reader")
	keeper.want(403, keeper.patch(at(a.team, "/roles/", made.ID.String()), object{"name": "Keeper", "permissions": []string{}}))
	keeper.want(403, keeper.remove(at(a.team, "/roles/", made.ID.String()), nil))
	keeper.want(403, keeper.patch(at(a.team, "/roles/", a.memberRole.String()), object{"name": "Member", "permissions": []string{}}))
	owner.want(403, owner.remove(at(a.team, "/roles/", a.memberRole.String()), nil))
	strong := a.customRole(t, owner, "Strong", "team:members.member.remove")
	keeper.want(403, keeper.patch(at(a.team, "/roles/", strong.String()), object{"name": "Strong", "permissions": []string{}}))
	keeper.want(200, keeper.patch(at(a.team, "/roles/", weak.String()), object{"name": "Readers", "permissions": []string{}}))

	// A change applies at the holder's next request.
	owner.want(200, owner.patch(at(a.team, "/roles/", made.ID.String()), object{"name": "Keeper", "permissions": []string{}}))
	keeper.want(403, keeper.post(roles, object{"name": "Late", "permissions": []string{}}))

	owner.want(409, owner.remove(at(a.team, "/roles/", made.ID.String()), nil))
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.memberRole}))
	owner.want(204, owner.remove(at(a.team, "/roles/", made.ID.String()), nil))

	// An open invitation keeps its role; an answered one, and a removed member, do not.
	invitation, _ := a.invite(t, owner, "x@example.com", weak)
	owner.want(409, owner.remove(at(a.team, "/roles/", weak.String()), nil))
	owner.want(204, owner.remove(at(a.team, "/invitations/", invitation.ID.String()), nil))
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": weak}))
	owner.want(204, owner.remove(at(a.team, "/members/", a.member.String()), nil))
	owner.want(204, owner.remove(at(a.team, "/roles/", weak.String()), nil))
	owner.want(200, owner.get(at(a.team, "/invitations")))
	if p := owner.people(at(a.team, "/members?status=removed")); p.Total != 1 || p.Items[0].RoleName != "" {
		t.Errorf("%+v", p)
	}
}

func TestMembership(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	members := at(a.team, "/members")
	add := func(email string) reply {
		return owner.post(members, object{"email": email, "roleId": a.memberRole})
	}

	// Someone the owner does not know, an address with no account and an unconfirmed one are answered alike.
	stranger, nobody := owner.want(422, add("outsider@example.com")), owner.want(422, add("nobody@example.com"))
	if stranger.raw != nobody.raw {
		t.Errorf("accounts can be told apart:\n%s\n%s", stranger.raw, nobody.raw)
	}
	owner.want(409, add("member@example.com"))

	// Someone known through another team is added at once.
	var other teamView
	owner.want(201, owner.post("/api/v1/teams", object{"name": "Second"})).into(t, &other)
	var added listed
	owner.want(201, owner.post(at(other.ID, "/members"), object{"email": "Member@Example.com", "roleId": a.memberRole})).into(t, &added)
	if added.Status != "active" || added.RoleName != "Member" {
		t.Errorf("%+v", added)
	}
	if m := a.only(t); m.To != "member@example.com" || !strings.Contains(m.Subject, "added to Second") {
		t.Errorf("%+v", m)
	}
	// An installation may let anyone with an account be added.
	a.exec(t, `UPDATE system_settings SET value = '"any"' WHERE key = 'team_direct_add'`)
	owner.want(201, add("outsider@example.com"))
	owner.want(422, add("nobody@example.com"))
	a.sent(t)

	member := a.signedInAs(t, "member@example.com")
	path := members + "/" + a.member.String()
	var p listed
	owner.want(200, owner.post(path+"/suspend", nil)).into(t, &p)
	if p.Status != "suspended" {
		t.Errorf("%+v", p)
	}
	member.want(404, member.get(at(a.team)))
	if r := member.want(200, member.get("/api/v1/auth/me")); strings.Contains(r.raw, a.team.String()) {
		t.Errorf("a suspended team is still offered: %s", r.raw)
	}
	owner.want(409, owner.post(at(a.team, "/invitations"), object{"email": "member@example.com"}))
	owner.want(200, owner.post(path+"/reactivate", nil))
	member.want(200, member.get(at(a.team)))

	a.sent(t)
	owner.want(204, owner.remove(path, nil))
	if m := a.only(t); m.To != "member@example.com" || !strings.Contains(m.Subject, "removed from Acme") {
		t.Errorf("%+v", m)
	}
	member.want(404, member.get(at(a.team)))
	owner.want(409, owner.remove(path, nil))
	owner.want(409, owner.patch(path, object{"roleId": a.memberRole}))
	if got := owner.people(members).emails(); slices.Contains(got, "member@example.com") {
		t.Errorf("removed members are listed unasked: %v", got)
	}
	if p := owner.people(members + "?status=removed"); p.Total != 1 {
		t.Errorf("%+v", p)
	}

	// Coming back uses the same membership.
	_, token := a.invite(t, owner, "member@example.com", a.teamAdminRole)
	member.want(200, member.post("/api/v1/team-invitations/accept", object{"token": token}))
	if v := member.team(a.team); v.MemberID != a.member || v.RoleName != "Team Admin" {
		t.Errorf("%+v", v)
	}
	a.sent(t)

	// Leaving.
	member.want(204, member.post(at(a.team, "/leave"), nil))
	member.want(404, member.get(at(a.team)))

	// Search, filter, order, pages.
	if p := owner.people(members + "?q=reyes"); p.Total != 1 || *p.Items[0].Email != "teamadmin@example.com" {
		t.Errorf("%+v", p)
	}
	if p := owner.people(members + "?roleId=" + a.teamAdminRole.String()); p.Total != 1 {
		t.Errorf("%+v", p)
	}
	if p := owner.people(members + "?sort=-name&pageSize=2&page=2"); p.Total != 3 || len(p.Items) != 1 {
		t.Errorf("%+v", p)
	}
	owner.want(422, owner.get(members+"?status=banned"))
	owner.want(422, owner.get(members+"?roleId=boss"))
}

func TestAPersonalTeamStaysOnePersons(t *testing.T) {
	a := withAcme(t)
	b := a.signedInAs(t, "owner@example.com")
	own := a.id(t, `SELECT t.id FROM teams t JOIN users u ON u.id = t.owner_user_id WHERE t.is_personal AND u.email = 'owner@example.com'`)
	b.want(409, b.post(at(own, "/invitations"), object{"email": "x@example.com"}))
	b.want(409, b.post(at(own, "/members"), object{"email": "member@example.com", "roleId": a.memberRole}))
	b.want(409, b.post(at(own, "/archive"), nil))
	b.want(409, b.remove(at(own), object{"currentPassword": password}))
	b.want(409, b.post(at(own, "/leave"), nil))
}

func TestOwnershipIsHandedOn(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	path := at(a.team, "/ownership")

	if r := owner.want(422, owner.post(path, object{"memberId": a.member, "currentPassword": "wrong"})); r.body.Error.Fields["currentPassword"] == "" {
		t.Errorf("%s", r.raw)
	}
	owner.want(422, owner.post(path, object{"memberId": a.owner, "currentPassword": password}))
	owner.want(200, owner.post(at(a.team, "/members/", a.member.String(), "/suspend"), nil))
	owner.want(422, owner.post(path, object{"memberId": a.member, "currentPassword": password}))
	owner.want(200, owner.post(at(a.team, "/members/", a.member.String(), "/reactivate"), nil))
	// The account cannot go while others depend on it.
	owner.want(409, owner.post("/api/v1/profile/delete", object{"currentPassword": password}))
	a.sent(t)

	var after teamView
	owner.want(200, owner.post(path, object{"memberId": a.member, "currentPassword": password})).into(t, &after)
	if after.IsOwner || after.RoleName != "Team Admin" {
		t.Errorf("the former owner: %+v", after)
	}
	if m := a.only(t); m.To != "member@example.com" || !strings.Contains(m.Subject, "Acme is now yours") {
		t.Errorf("%+v", m)
	}
	member := a.signedInAs(t, "member@example.com")
	if v := member.team(a.team); !v.IsOwner || v.RoleName != "Team Owner" {
		t.Errorf("the new owner: %+v", v)
	}
	owner.want(403, owner.post(path, object{"memberId": a.admin, "currentPassword": password}))
	owner.want(204, owner.post("/api/v1/profile/delete", object{"currentPassword": password}))
	if n := a.count(t, `SELECT count(*) FROM teams WHERE id = $1 AND deleted_at IS NULL`, a.team); n != 1 {
		t.Error("the team went with its former owner")
	}
}

func TestDeletingAnAccountForgetsItsInvitations(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	a.invite(t, owner, "outsider@example.com", a.memberRole)
	outsider := a.signedInAs(t, "outsider@example.com")
	var made teamView
	outsider.want(201, outsider.post("/api/v1/teams", object{"name": "Short lived"})).into(t, &made)
	outsider.want(201, outsider.post(at(made.ID, "/invitations"), object{"email": "x@example.com"}))
	outsider.want(204, outsider.post("/api/v1/profile/delete", object{"currentPassword": password}))

	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE email = 'outsider@example.com'`); n != 0 {
		t.Error("the address is still kept in an invitation")
	}
	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE status = 'pending'`); n != 0 {
		t.Error("an invitation from a deleted account or team is open")
	}
	if n := a.count(t, `SELECT count(*) FROM teams WHERE deleted_at IS NULL AND (id = $1 OR id = $2)`, made.ID, a.globex); n != 0 {
		t.Error("teams that were theirs alone remain")
	}
}

func TestArchivingAndDeleting(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	_, token := a.invite(t, owner, "x@example.com", a.memberRole)
	owner.want(200, owner.post(at(a.team, "/switch"), nil))

	admin := a.signedInAs(t, "teamadmin@example.com")
	admin.want(403, admin.post(at(a.team, "/archive"), nil))
	var v teamView
	owner.want(200, owner.post(at(a.team, "/archive"), nil)).into(t, &v)
	if v.ArchivedAt == nil || slices.Contains(v.Permissions, "team:members.member.invite") || !slices.Contains(v.Permissions, "team:teams.team.delete") {
		t.Errorf("%+v", v)
	}
	member.want(200, member.get(at(a.team, "/members")))
	owner.want(403, owner.patch(at(a.team), object{"name": "Changed"}))
	owner.want(403, owner.post(at(a.team, "/invitations"), object{"email": "y@example.com"}))
	admin.want(403, admin.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.memberRole}))
	owner.want(409, owner.post(at(a.team, "/switch"), nil))
	if r := owner.want(200, owner.get("/api/v1/auth/me")); strings.Contains(r.raw, `"name":"Acme"`) {
		t.Errorf("an archived team is offered: %s", r.raw)
	}
	b := a.browser(t)
	b.want(410, b.post("/api/v1/team-invitations/check", object{"token": token}))
	var list struct{ Items []teamView }
	owner.want(200, owner.get("/api/v1/teams?status=archived")).into(t, &list)
	if len(list.Items) != 1 || list.Items[0].ID != a.team {
		t.Errorf("%+v", list)
	}

	owner.want(200, owner.post(at(a.team, "/restore"), nil))
	b.want(200, b.post("/api/v1/team-invitations/check", object{"token": token}))

	if r := owner.want(422, owner.remove(at(a.team), object{"currentPassword": "wrong"})); r.body.Error.Fields["currentPassword"] == "" {
		t.Errorf("%s", r.raw)
	}
	admin.want(403, admin.remove(at(a.team), object{"currentPassword": password}))
	owner.want(204, owner.remove(at(a.team), object{"currentPassword": password}))
	owner.want(404, owner.get(at(a.team)))
	member.want(404, member.get(at(a.team, "/members")))
	b.want(410, b.post("/api/v1/team-invitations/check", object{"token": token}))
	if r := owner.want(200, owner.get("/api/v1/auth/me")); strings.Contains(r.raw, a.team.String()) {
		t.Errorf("a deleted team is offered: %s", r.raw)
	}
	// Its address is free again.
	var again teamView
	owner.want(201, owner.post("/api/v1/teams", object{"name": "Acme"})).into(t, &again)
	if n := a.count(t, `SELECT count(*) FROM teams WHERE slug = 'acme' AND id = $1`, again.ID); n != 1 {
		t.Error("the address was not freed")
	}
}

func TestSensitiveTeamChangesAskForARecentSignInWithoutAPassword(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.byPhone(t)
	var made teamView
	b.want(201, b.post("/api/v1/teams", object{"name": "Phone team"})).into(t, &made)
	s.stale(t)
	if r := b.want(403, b.remove(at(made.ID), object{})); r.body.Error.Code != "reauthentication_required" {
		t.Errorf("%s", r.raw)
	}
	s.exec(t, `UPDATE user_sessions SET created_at = now()`)
	b.want(204, b.remove(at(made.ID), object{}))
}

func TestTeamLogo(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	logo := at(a.team, "/logo")
	owner.want(422, owner.upload(logo, "picture", []byte("not a picture")))
	var v teamView
	owner.want(200, owner.upload(logo, "picture", picture(t, 400, 300))).into(t, &v)
	if v.LogoURL == nil {
		t.Fatalf("%+v", v)
	}
	first := *v.LogoURL
	member := a.signedInAs(t, "member@example.com")
	if r := member.want(200, member.get(first)); r.header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("%v", r.header)
	}
	member.want(403, member.upload(logo, "picture", picture(t, 10, 10)))
	stranger := a.signedInAs(t, "outsider@example.com")
	stranger.want(404, stranger.get(first))
	stranger.want(404, stranger.upload(logo, "picture", picture(t, 10, 10)))
	a.browser(t).want(401, a.browser(t).get(first))
	// Those who may see every team may see its logo.
	admin := a.signedInAs(t, "admin@example.com")
	admin.want(200, admin.get(first))

	owner.want(200, owner.upload(logo, "picture", picture(t, 20, 20))).into(t, &v)
	if *v.LogoURL == first {
		t.Error("the address did not change")
	}
	owner.want(404, owner.get(first))
	if a.stored(t) != 1 {
		t.Errorf("%d files kept", a.stored(t))
	}
	owner.want(200, owner.remove(logo, nil)).into(t, &v)
	if v.LogoURL != nil || a.stored(t) != 0 {
		t.Errorf("%+v, %d files", v, a.stored(t))
	}
	owner.want(200, owner.upload(logo, "picture", picture(t, 20, 20)))
	owner.want(204, owner.remove(at(a.team), object{"currentPassword": password}))
	if a.stored(t) != 0 {
		t.Error("a deleted team keeps its logo")
	}
}
