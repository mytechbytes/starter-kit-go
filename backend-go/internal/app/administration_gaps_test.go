package app_test

import (
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const deletedUsers = "/api/v1/admin/deleted-users"

type deletedView struct {
	Items []struct {
		ID         uuid.UUID
		Name       string
		Email      *string
		Restorable bool
	}
	Total int
}

func (b *browser) deleted(query string) deletedView {
	b.t.Helper()
	var v deletedView
	b.want(200, b.get(deletedUsers+query)).into(b.t, &v)
	return v
}

func TestDeletedAccountsAreRestored(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	admin.want(204, admin.change(http.MethodDelete, userAt(member), nil))
	if list := admin.deleted("?q=member@"); list.Total != 1 || list.Items[0].ID != member || !list.Items[0].Restorable {
		t.Fatalf("list %+v", list)
	}
	a.sent(t)
	admin.want(204, admin.post(deletedUsers+"/"+member.String()+"/restore", nil))
	if got := admin.person(member); got.User.Status != "invited" || got.User.Email == nil || got.User.RoleName == "" {
		t.Fatalf("restored as %+v", got.User)
	}
	if admin.deleted("").Total != 0 {
		t.Error("still listed as deleted")
	}
	// The password went with the deletion: the invitation sets a new one, and the account works again.
	invitation := a.only(t)
	them := a.browser(t)
	them.want(200, them.post("/api/v1/auth/invitations/accept", object{"token": tokenIn(t, invitation), "name": "Member Back", "password": "A-new-passphrase-1", "acceptTerms": true}))
	them.want(200, them.get("/api/v1/profile"))
	if n := a.count(t, `SELECT count(*) FROM teams t WHERE t.owner_user_id = $1 AND t.is_personal AND t.deleted_at IS NULL`, member); n != 1 {
		t.Errorf("%d personal teams", n)
	}
	admin.want(404, admin.post(deletedUsers+"/"+member.String()+"/restore", nil))
}

func TestRestoringKeepsASuspensionAndRefusesATakenAddress(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	admin.want(204, admin.post(userAt(member, "/suspend"), nil))
	admin.want(204, admin.change(http.MethodDelete, userAt(member), nil))
	admin.want(204, admin.post(deletedUsers+"/"+member.String()+"/restore", nil))
	if got := admin.person(member); got.User.Status != "suspended" {
		t.Fatalf("restored as %q", got.User.Status)
	}
	admin.want(204, admin.change(http.MethodDelete, userAt(member), nil))
	admin.want(201, admin.post(adminUsers, object{"name": "Someone Else", "email": "member@example.com", "roleId": ""}))
	refusedWith(t, admin.post(deletedUsers+"/"+member.String()+"/restore", nil), 409, "", "Another account now uses this address")
	if admin.deleted("").Total != 1 {
		t.Error("it should still be deleted")
	}
}

func TestErasingADeletedAccount(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	member := a.user(t, "member@example.com")
	a.signedInAs(t, "member@example.com")
	erase := deletedUsers + "/" + member.String() + "/erase"
	admin.want(404, admin.post(erase, proof(nil))) // not deleted
	admin.want(204, admin.change(http.MethodDelete, userAt(member), nil))
	refusedWith(t, admin.post(erase, object{}), 422, "currentPassword", "")
	admin.want(204, admin.post(erase, proof(nil)))
	for what, query := range map[string]string{
		"address":       `SELECT count(*) FROM users WHERE id = $1 AND (email IS NOT NULL OR phone IS NOT NULL OR erased_at IS NULL)`,
		"name":          `SELECT count(*) FROM user_profiles WHERE user_id = $1 AND display_name <> 'Deleted user'`,
		"sign-ins":      `SELECT count(*) FROM login_history WHERE user_id = $1`,
		"sessions":      `SELECT count(*) FROM user_sessions WHERE user_id = $1`,
		"notifications": `SELECT count(*) FROM notifications WHERE user_id = $1`,
		"messages":      `SELECT count(*) FROM notification_deliveries WHERE user_id = $1`,
	} {
		if n := a.count(t, query, member); n != 0 {
			t.Errorf("%s remain: %d", what, n)
		}
	}
	if admin.deleted("").Total != 0 {
		t.Error("an erased account is still listed")
	}
	admin.want(404, admin.post(deletedUsers+"/"+member.String()+"/restore", nil))
	admin.want(404, admin.post(erase, proof(nil)))
}

// Nobody brings back or erases an account that could do more than they can.
func TestDeletedAccountsKeepTheirRank(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	target := a.user(t, "owner@example.com")
	a.exec(t, `UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE key = 'super_admin') WHERE user_id = $1`, target)
	a.exec(t, `UPDATE users SET deleted_at = now() WHERE id = $1`, target)
	refusedWith(t, admin.post(deletedUsers+"/"+target.String()+"/restore", nil), 403, "", "can do more than you can")
	refusedWith(t, admin.post(deletedUsers+"/"+target.String()+"/erase", proof(nil)), 403, "", "can do more than you can")
}

func TestAdministratorAddsAndRemovesTeamMembers(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	team := adminTeams + "/" + a.team.String()
	var roles struct {
		Items []struct {
			ID   uuid.UUID
			Name string
		}
	}
	admin.want(200, admin.get(team+"/roles")).into(t, &roles)
	var role uuid.UUID
	for _, r := range roles.Items {
		if r.Name == "Owner" || r.Name == "Team Owner" {
			t.Errorf("the owner's role is offered")
		}
		if r.ID == a.role(t, "member") {
			role = r.ID
		}
	}
	add := func(email string) reply { return admin.post(team+"/members", object{"email": email, "roleId": role}) }
	refusedWith(t, add("nobody@example.com"), 422, "email", "No active account")
	refusedWith(t, add("member@example.com"), 422, "email", "already in the team")
	refusedWith(t, add("admin@example.com"), 422, "email", "cannot add yourself")
	refusedWith(t, admin.post(team+"/members", object{"email": "superadmin@example.com", "roleId": a.role(t, "team_owner")}), 422, "roleId", "")
	a.sent(t)
	admin.want(200, add("superadmin@example.com"))
	added := a.user(t, "superadmin@example.com")
	member := a.id(t, `SELECT id FROM team_members WHERE team_id = $1 AND user_id = $2 AND status = 'active'`, a.team, added)
	for _, who := range []uuid.UUID{added, a.user(t, "owner@example.com")} {
		if n := a.count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND team_id = $2 AND event_type IN ('team.member_added', 'admin.team_changed')`, who, a.team); n == 0 {
			t.Errorf("%s was not told", who)
		}
	}
	owner := a.id(t, `SELECT m.id FROM team_members m JOIN teams t ON t.id = m.team_id AND t.owner_user_id = m.user_id WHERE t.id = $1`, a.team)
	refusedWith(t, admin.change(http.MethodDelete, team+"/members/"+owner.String(), nil), 409, "", "owner stays")
	admin.want(200, admin.change(http.MethodDelete, team+"/members/"+member.String(), nil))
	refusedWith(t, admin.change(http.MethodDelete, team+"/members/"+member.String(), nil), 409, "", "no longer")
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE team_id = $1 AND metadata->>'byAdministrator' = 'true' AND action LIKE 'team.member_%'`, a.team); n != 2 {
		t.Errorf("%d records", n)
	}
}

func TestSentMessagesAreListed(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	admin.want(204, admin.post(userAt(a.user(t, "member@example.com"), "/password-reset"), nil))
	list := func(query string) (out struct {
		Items []struct{ Destination, Event, Name, Status, Channel, UserName string }
		Total int
	}) {
		admin.want(200, admin.get("/api/v1/admin/deliveries"+query)).into(t, &out)
		return
	}
	waiting := list("?q=member@example.com&status=pending&channel=email")
	if waiting.Total != 1 || waiting.Items[0].Name != "Reset a password" || waiting.Items[0].UserName == "" {
		t.Fatalf("%+v", waiting)
	}
	a.sent(t)
	if list("?status=pending&q=member@example.com").Total != 0 || list("?status=sent&q=member@example.com").Total != 1 {
		t.Error("the state does not follow")
	}
	r := admin.get("/api/v1/admin/deliveries")
	if strings.Contains(r.raw, "#token=") {
		t.Error("what a message said is shown")
	}
	refusedWith(t, admin.get("/api/v1/admin/deliveries?status=lost"), 422, "status", "")
}

func TestTheAuditLogIsExported(t *testing.T) {
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	root.want(201, root.post(adminRoles, object{"scope": "platform", "name": "=HYPERLINK(1)", "permissions": []string{}}))
	// More than one page of the file.
	if _, err := a.db.Pool.Exec(context.Background(), `INSERT INTO audit_logs (id, category, action, target_type, created_at)
		SELECT gen_random_uuid(), 'account', 'user.edited', 'user', now() - n * interval '1 second' FROM generate_series(1, 2500) n`); err != nil {
		t.Fatal(err)
	}
	total := a.count(t, `SELECT count(*) FROM audit_logs`)
	read := func(query string) [][]string {
		t.Helper()
		r := root.want(200, root.get("/api/v1/admin/audit/export"+query))
		rows, err := csv.NewReader(strings.NewReader(r.raw)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := read("")
	if len(rows) != total+1 {
		t.Fatalf("%d rows for %d entries", len(rows)-1, total)
	}
	seen := map[string]bool{}
	formula := false
	for _, row := range rows[1:] {
		if seen[row[len(row)-1]] {
			t.Fatalf("entry %s twice", row[len(row)-1])
		}
		seen[row[len(row)-1]] = true
		for _, cell := range row {
			if strings.HasPrefix(cell, "=") {
				t.Errorf("a cell reads as a formula: %q", cell)
			}
			formula = formula || cell == "'=HYPERLINK(1)"
		}
	}
	if !formula {
		t.Error("the role's name is not in the file, kept as text")
	}
	if got := read("?category=admin&q=role.created"); len(got) != 2 {
		t.Errorf("filtered: %d rows", len(got)-1)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'audit.exported'`); n != 2 {
		t.Errorf("%d exports recorded", n)
	}
	member := a.signedInAs(t, "member@example.com")
	member.want(403, member.get("/api/v1/admin/audit/export"))
}
