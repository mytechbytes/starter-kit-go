package app_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

type usageView struct {
	Usage []struct {
		What  string
		Used  int
		Limit *int
	}
}

// used reads what a team has and may have, as "what used/limit".
func (b *browser) used(team uuid.UUID) map[string][2]int {
	b.t.Helper()
	var v usageView
	b.want(200, b.get(at(team, "/billing"))).into(b.t, &v)
	out := map[string][2]int{}
	for _, u := range v.Usage {
		most := -1
		if u.Limit != nil {
			most = *u.Limit
		}
		out[u.What] = [2]int{u.Used, most}
	}
	return out
}

func (b *browser) limitedPlan(code string, limits object) uuid.UUID {
	b.t.Helper()
	var p struct{ ID uuid.UUID }
	b.want(201, b.post(billingAdmin+"/plans", object{
		"code": code, "name": strings.ToUpper(code), "priceMinor": 0, "currency": "USD", "interval": "month", "active": true,
		"limits": limits,
	})).into(b.t, &p)
	return p.ID
}

func noRoomFor(t *testing.T, r reply, what string) {
	t.Helper()
	refusedWith(t, r, 409, "", "no room for another "+what)
}

func TestAPlanLimitsHowManyATeamMayHave(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	if got := owner.used(a.team); got["members"] != [2]int{3, -1} || got["apiKeys"] != [2]int{0, -1} {
		t.Fatalf("%v", got)
	}
	for field, limits := range map[string]object{
		"limits.members": {"members": 0}, "limits.apiKeys": {"apiKeys": -1}, "limits": {"storage": 1},
	} {
		refusedWith(t, root.post(billingAdmin+"/plans", object{"code": "bad", "name": "Bad", "priceMinor": 0, "currency": "USD",
			"interval": "month", "active": true, "limits": limits}), 422, field, "")
	}
	plan := root.limitedPlan("small", object{"members": 4, "apiKeys": 1, "webhooks": 0, "roles": 1})
	root.want(201, root.post(billingAdmin+"/subscriptions", object{"teamId": a.team, "planId": plan}))

	// Keys, webhooks and roles.
	keys := 0
	if has("integrations") {
		keys = 1
		owner.makeKey(a.team, "One", nil)
		noRoomFor(t, owner.post(keysOf(a.team), newKey("Two", nil)), "API key")
		// One revoked makes room.
		owner.want(204, owner.remove(keysOf(a.team, "/", owner.keys(a.team).Items[0].ID.String()), nil))
		owner.makeKey(a.team, "Two", nil)
		noRoomFor(t, owner.post(hooksOf(a.team), newHook("https://hooks.example.com/in", []string{"team.updated"})), "webhook")
	}
	a.customRole(t, owner, "First", "team:teams.team.read")
	noRoomFor(t, owner.post(at(a.team, "/roles"), object{"name": "Second", "permissions": []string{}}), "role")

	// An open invitation holds a seat.
	invitation, _ := a.invite(t, owner, "fourth@example.com", a.memberRole)
	noRoomFor(t, owner.post(at(a.team, "/invitations"), object{"email": "fifth@example.com", "roleId": a.memberRole}), "member")
	a.exec(t, `UPDATE system_settings SET value = '"any"' WHERE key = 'team_direct_add'`)
	noRoomFor(t, owner.post(at(a.team, "/members"), object{"email": "outsider@example.com", "roleId": a.memberRole}), "member")
	noRoomFor(t, root.post(adminTeams+"/"+a.team.String()+"/members", object{"email": "outsider@example.com", "roleId": a.memberRole}), "member")
	// One that ran out holds none, until it is sent again.
	a.exec(t, `UPDATE team_invitations SET expires_at = now() - interval '1 minute', last_sent_at = now() - interval '1 day' WHERE id = $1`, invitation.ID)
	_, token := a.invite(t, owner, "fifth@example.com", a.memberRole)
	noRoomFor(t, owner.post(at(a.team, "/invitations/", invitation.ID.String(), "/resend"), nil), "member")
	if got := owner.used(a.team); got["members"] != [2]int{4, 4} || got["roles"] != [2]int{1, 1} || got["webhooks"] != [2]int{0, 0} {
		t.Errorf("%v", got)
	}

	// A lower limit takes nobody away, and the invited cannot join a team that is full.
	root.want(200, root.patch(billingAdmin+"/plans/"+plan.String(), object{"code": "small", "name": "SMALL", "priceMinor": 0,
		"currency": "USD", "interval": "month", "active": true, "limits": object{"members": 3}}))
	if got := owner.used(a.team); got["members"] != [2]int{4, 3} || got["apiKeys"] != [2]int{keys, -1} {
		t.Errorf("%v", got)
	}
	joining := a.browser(t)
	noRoomFor(t, joining.post("/api/v1/team-invitations/register", object{
		"token": token, "firstName": "Nia", "lastName": "Park", "password": password, "acceptTerms": true,
	}), "member")
	if n := a.count(t, `SELECT count(*) FROM users WHERE email = 'fifth@example.com'`); n != 0 {
		t.Error("an account was left behind")
	}
	// An address that takes the place of its own invitation needs no further seat.
	root.want(200, root.patch(billingAdmin+"/plans/"+plan.String(), object{"code": "small", "name": "SMALL", "priceMinor": 0,
		"currency": "USD", "interval": "month", "active": true, "limits": object{"members": 4}}))
	a.exec(t, `UPDATE team_invitations SET email = 'outsider@example.com' WHERE email = 'fifth@example.com' AND status = 'pending'`)
	root.want(200, root.post(adminTeams+"/"+a.team.String()+"/members", object{"email": "outsider@example.com", "roleId": a.memberRole}))

	// While billing is switched off nothing is limited.
	root.switchFeature("billing", false)
	a.invite(t, owner, "sixth@example.com", a.memberRole)
}

func TestTeamsOnNoPlanHaveTheirOwnLimits(t *testing.T) {
	needs(t, "billing")
	a := withAcme(t)
	root, owner := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "owner@example.com")
	settings := func(limits object) reply {
		return root.change("PUT", billingAdmin+"/settings", object{"currency": "USD", "dueDays": 14,
			"tax": object{"label": "Tax", "rateBps": 0}, "seller": object{"name": ""}, "freeLimits": limits})
	}
	refusedWith(t, settings(object{"members": 0}), 422, "freeLimits.members", "")
	root.want(200, settings(object{"members": 3, "apiKeys": 0}))
	if has("integrations") {
		noRoomFor(t, owner.post(keysOf(a.team), newKey("x", nil)), "API key")
	}
	noRoomFor(t, owner.post(at(a.team, "/invitations"), object{"email": "new@example.com", "roleId": a.memberRole}), "member")
	// A plan takes the place of those limits.
	plan := root.limitedPlan("open", object{})
	root.want(201, root.post(billingAdmin+"/subscriptions", object{"teamId": a.team, "planId": plan}))
	if has("integrations") {
		owner.makeKey(a.team, "x", nil)
	}
	a.invite(t, owner, "new@example.com", a.memberRole)
}
