package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const deletedTeams = "/api/v1/admin/deleted-teams"

type deletedTeamsView struct {
	Items []struct {
		ID          uuid.UUID
		Name        string
		OwnerName   string
		MemberCount int
		Restorable  bool
	}
	Total int
}

func (b *browser) deletedTeams(query string) deletedTeamsView {
	b.t.Helper()
	var v deletedTeamsView
	b.want(200, b.get(deletedTeams+query)).into(b.t, &v)
	return v
}

func TestADeletedTeamIsBroughtBackWithItsMembers(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	if has("billing") {
		a.billed(t, admin, a.team)
	}
	custom := a.customRole(t, a.signedInAs(t, "owner@example.com"), "Auditor", "team:teams.team.read")
	a.exec(t, `UPDATE team_member_roles SET role_id = $2 WHERE member_id = $1`, a.member, custom)
	members := func() int {
		return a.count(t, `SELECT count(*) FROM team_members m JOIN team_member_roles r ON r.member_id = m.id
			WHERE m.team_id = $1 AND m.status = 'active'`, a.team)
	}
	before := members()
	admin.want(204, admin.remove(adminTeams+"/"+a.team.String(), nil))
	// A person's own team goes with their account, and is not listed.
	a.exec(t, `UPDATE teams SET deleted_at = now() WHERE is_personal AND owner_user_id = $1`, a.user(t, "outsider@example.com"))

	list := admin.deletedTeams("")
	if list.Total != 1 || list.Items[0].ID != a.team || list.Items[0].OwnerName != "Alex Foster" || list.Items[0].MemberCount != before || !list.Items[0].Restorable {
		t.Fatalf("%+v, %d members", list, before)
	}
	if admin.deletedTeams("?q=nothing").Total != 0 {
		t.Error("the search finds everything")
	}
	// Another team has taken the address meanwhile.
	owner := a.signedInAs(t, "owner@example.com")
	owner.want(404, owner.get(at(a.team)))
	owner.want(201, owner.post("/api/v1/teams", object{"name": "Acme"}))
	a.sent(t)

	back := deletedTeams + "/" + a.team.String() + "/restore"
	member := a.signedInAs(t, "member@example.com")
	member.want(403, member.post(back, nil))
	admin.want(204, admin.post(back, nil))
	admin.want(404, admin.post(back, nil))
	if members() != before {
		t.Errorf("%d members, had %d", members(), before)
	}
	owner.want(200, owner.get(at(a.team)))
	member.want(200, member.get(at(a.team)))
	if n := a.count(t, `SELECT count(*) FROM teams WHERE name = 'Acme' AND deleted_at IS NULL`); n != 2 {
		t.Errorf("%d teams of the name", n)
	}
	if has("billing") {
		if n := a.count(t, `SELECT count(*) FROM subscriptions WHERE team_id = $1 AND status = 'active'`, a.team); n != 0 {
			t.Error("its plan came back")
		}
	}
	if m := a.only(t); m.To != "owner@example.com" || !strings.Contains(m.Text, "brought back") {
		t.Errorf("%+v", m)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'team.recovered' AND team_id = $1`, a.team); n != 1 {
		t.Errorf("%d records", n)
	}
}

func TestADeletedTeamGivesARoleToThoseWhoLostTheirs(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	admin.want(204, admin.remove(adminTeams+"/"+a.team.String(), nil))
	// As deleting the role does, while the team is gone.
	a.exec(t, `DELETE FROM team_member_roles WHERE member_id = $1`, a.member)
	admin.want(204, admin.post(deletedTeams+"/"+a.team.String()+"/restore", nil))
	if n := a.count(t, `SELECT count(*) FROM team_member_roles WHERE member_id = $1`, a.member); n != 1 {
		t.Errorf("%d roles", n)
	}
	member := a.signedInAs(t, "member@example.com")
	member.want(200, member.get(at(a.team)))
}

func TestADeletedTeamWaitsForItsOwnersAccount(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	them := a.signedInAs(t, "outsider@example.com")
	var made struct{ ID uuid.UUID }
	them.want(201, them.post("/api/v1/teams", object{"name": "Solo"})).into(t, &made)
	outsider := a.user(t, "outsider@example.com")
	a.exec(t, `UPDATE teams SET owner_user_id = $2 WHERE owner_user_id = $1 AND NOT is_personal AND id <> $3`, outsider, a.user(t, "owner@example.com"), made.ID)
	admin.want(204, admin.change(http.MethodDelete, userAt(outsider), nil))
	list := admin.deletedTeams("?q=Solo")
	if list.Total != 1 || list.Items[0].Restorable {
		t.Fatalf("%+v", list)
	}
	back := deletedTeams + "/" + made.ID.String() + "/restore"
	refusedWith(t, admin.post(back, nil), 409, "", "Bring the account back first")
	admin.want(204, admin.post(deletedUsers+"/"+outsider.String()+"/restore", nil))
	admin.want(204, admin.post(back, nil))
	if n := a.count(t, `SELECT count(*) FROM team_members m JOIN team_member_roles r ON r.member_id = m.id JOIN roles ro ON ro.id = r.role_id
		WHERE m.team_id = $1 AND m.user_id = $2 AND m.status = 'active' AND ro.key = 'team_owner'`, made.ID, outsider); n != 1 {
		t.Error("the owner is not back in it as its owner")
	}
}
