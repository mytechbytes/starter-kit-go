package app_test

import (
	"strings"
	"testing"
)

type checklist struct {
	Steps []struct {
		Key  string
		Done bool
	}
	Dismissed bool
}

// text writes a list as "profile- protect+": done or not.
func (c checklist) text() string {
	out := []string{}
	for _, s := range c.Steps {
		mark := "-"
		if s.Done {
			mark = "+"
		}
		out = append(out, s.Key+mark)
	}
	if c.Dismissed {
		out = append(out, "(put away)")
	}
	return strings.Join(out, " ")
}

func (b *browser) checklist(path string) string {
	b.t.Helper()
	var c checklist
	b.want(200, b.get(path)).into(b.t, &c)
	return c.text()
}

const myChecklist = "/api/v1/onboarding"

func TestAPersonsChecklistFollowsWhatIsDone(t *testing.T) {
	needs(t, "onboarding")
	a := withAcme(t)
	member := a.signedInAs(t, "member@example.com")
	if got := member.checklist(myChecklist); got != "profile- protect- team+" {
		t.Fatalf("a member: %q", got)
	}
	id := a.user(t, "member@example.com")
	a.exec(t, `UPDATE users SET phone = '+919800000043' WHERE id = $1`, id)
	a.exec(t, `INSERT INTO files (id, owner_user_id, kind, storage_key, content_type, size_bytes)
		SELECT gen_random_uuid(), $1, 'avatar', 'test/avatar', 'image/png', 1`, id)
	a.exec(t, `UPDATE user_profiles SET company = 'Acme', country = 'IN',
		avatar_file_id = (SELECT id FROM files WHERE storage_key = 'test/avatar') WHERE user_id = $1`, id)
	a.exec(t, `INSERT INTO user_passkeys (id, user_id, name, credential_id, credential) VALUES (gen_random_uuid(), $1, 'Key', '\x01', '{}')`, id)
	if got := member.checklist(myChecklist); got != "profile+ protect+ team+" {
		t.Errorf("all done: %q", got)
	}

	// Someone in no shared team is asked to make one only while they may.
	alone := a.signedInAs(t, "superadmin@example.com")
	if got := alone.checklist(myChecklist); got != "profile- protect- team-" {
		t.Errorf("alone: %q", got)
	}
	alone.switchFeature("team_creation", false)
	if got := alone.checklist(myChecklist); got != "profile- protect-" {
		t.Errorf("with creating teams off: %q", got)
	}

	// Putting it away is one's own affair, and may be said twice.
	member.want(204, member.post(myChecklist+"/dismiss", nil))
	member.want(204, member.post(myChecklist+"/dismiss", nil))
	if got := member.checklist(myChecklist); !strings.HasSuffix(got, "(put away)") {
		t.Errorf("put away: %q", got)
	}
	if got := alone.checklist(myChecklist); strings.Contains(got, "put away") {
		t.Errorf("another's: %q", got)
	}
	if r := member.want(200, member.get("/api/v1/profile/export")); !strings.Contains(r.raw, "hiddenChecklists") || !strings.Contains(r.raw, "hiddenAt") {
		t.Error("the copy of one's data leaves out what was put away")
	}
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.get(myChecklist))
}

func TestATeamsChecklistShowsWhatOneMayDo(t *testing.T) {
	needs(t, "onboarding")
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	path := at(a.team, "/onboarding")
	if got := owner.checklist(path); got != "describe+ logo- invite+" {
		t.Errorf("owner: %q", got)
	}
	member := a.signedInAs(t, "member@example.com")
	if got := member.checklist(path); got != "" {
		t.Errorf("a member who may change nothing: %q", got)
	}
	inviter := a.customRole(t, owner, "Inviter", "team:teams.team.read", "team:members.member.invite")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": inviter}))
	if got := member.checklist(path); got != "invite+" {
		t.Errorf("an inviter: %q", got)
	}

	// A new team has everything to do; inviting someone does the last step.
	var made struct{ ID string }
	owner.want(201, owner.post("/api/v1/teams", object{"name": "Initech"})).into(t, &made)
	fresh := "/api/v1/teams/" + made.ID + "/onboarding"
	if got := owner.checklist(fresh); got != "describe- logo- invite-" {
		t.Errorf("a new team: %q", got)
	}
	owner.want(201, owner.post("/api/v1/teams/"+made.ID+"/invitations", object{"email": "new@example.com", "roleId": a.memberRole}))
	if got := owner.checklist(fresh); got != "describe- logo- invite+" {
		t.Errorf("after an invitation: %q", got)
	}

	// Putting one team's list away leaves the others, and other people's, as they were.
	owner.want(204, owner.post(path+"/dismiss", nil))
	if got := owner.checklist(path); !strings.HasSuffix(got, "(put away)") {
		t.Errorf("put away: %q", got)
	}
	for _, other := range []string{fresh, myChecklist} {
		if got := owner.checklist(other); strings.Contains(got, "put away") {
			t.Errorf("%s: %q", other, got)
		}
	}
	if got := a.signedInAs(t, "teamadmin@example.com").checklist(path); strings.Contains(got, "put away") {
		t.Errorf("another member's: %q", got)
	}

	// A personal team has none, and a stranger is told nothing.
	personal := a.id(t, `SELECT id FROM teams WHERE is_personal AND owner_user_id = $1`, a.user(t, "owner@example.com"))
	if got := owner.checklist(at(personal, "/onboarding")); got != "" {
		t.Errorf("personal: %q", got)
	}
	outsider := a.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.get(path))
	outsider.want(404, outsider.post(path+"/dismiss", nil))
}
