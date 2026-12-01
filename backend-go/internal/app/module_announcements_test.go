package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	myAnnouncements    = "/api/v1/announcements"
	adminAnnouncements = "/api/v1/admin/announcements"
)

type shownView struct {
	Items []struct {
		ID    uuid.UUID
		Level string
		Texts map[string]struct{ Title, Body string }
	}
}

func (b *browser) announced() []string {
	b.t.Helper()
	var v shownView
	b.want(200, b.get(myAnnouncements)).into(b.t, &v)
	titles := []string{}
	for _, a := range v.Items {
		titles = append(titles, a.Texts["en"].Title)
	}
	return titles
}

func news(title string, extra ...object) object {
	body := object{"level": "info", "texts": object{"en": object{"title": title, "body": "Read this."}}}
	for _, e := range extra {
		for k, v := range e {
			body[k] = v
		}
	}
	return body
}

func TestAnnouncementsReachThoseTheyAreForWhileTheyRun(t *testing.T) {
	needs(t, "announcements")
	a := withAcme(t)
	root, admin, member := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "admin@example.com"), a.signedInAs(t, "member@example.com")
	member.want(403, member.get(adminAnnouncements))
	member.want(403, member.post(adminAnnouncements, news("Mine")))
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.get(myAnnouncements))

	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	administrators := a.role(t, "administrator")
	admin.want(201, admin.post(adminAnnouncements, news("For everyone", object{
		"texts": object{"en": object{"title": " For\neveryone ", "body": "Read this."}, "hi": object{"title": "सबके लिए", "body": "पढ़ें।"}},
	})))
	admin.want(201, admin.post(adminAnnouncements, news("For administrators", object{"roleId": administrators, "level": "warning"})))
	admin.want(201, admin.post(adminAnnouncements, news("Later", object{"startsAt": at(time.Hour)})))
	admin.want(201, admin.post(adminAnnouncements, news("Over", object{"startsAt": at(-2 * time.Hour), "endsAt": at(time.Hour)})))
	a.exec(t, `UPDATE announcements SET ends_at = now() - interval '1 minute' WHERE texts->'en'->>'title' = 'Over'`)

	if got := member.announced(); len(got) != 1 || got[0] != "For everyone" {
		t.Errorf("a member is shown %v", got)
	}
	if got := admin.announced(); len(got) != 2 || got[0] != "For administrators" {
		t.Errorf("an administrator is shown %v", got)
	}
	if got := root.announced(); len(got) != 1 {
		t.Errorf("the super administrator, who has another role, is shown %v", got)
	}

	var list struct {
		Total int
		Items []struct {
			ID                  uuid.UUID
			RoleName, CreatedBy string
			Texts               map[string]struct{ Title string }
		}
	}
	admin.want(200, admin.get(adminAnnouncements)).into(t, &list)
	if list.Total != 4 || list.Items[0].Texts["en"].Title != "Later" || list.Items[0].CreatedBy == "" {
		t.Fatalf("%+v", list)
	}
	ids := map[string]uuid.UUID{}
	for _, item := range list.Items {
		ids[item.Texts["en"].Title] = item.ID
	}

	// Putting one away is for oneself, and only for what one is shown.
	dismiss := func(b *browser, title string) reply {
		return b.post(myAnnouncements+"/"+ids[title].String()+"/dismiss", nil)
	}
	member.want(404, dismiss(member, "For administrators"))
	member.want(404, dismiss(member, "Later"))
	member.want(204, dismiss(member, "For everyone"))
	if got := member.announced(); len(got) != 0 {
		t.Errorf("still shown: %v", got)
	}
	if got := admin.announced(); len(got) != 2 {
		t.Errorf("put away for others too: %v", got)
	}

	one := adminAnnouncements + "/" + ids["Later"].String()
	admin.want(204, admin.change(http.MethodPut, one, news("Now", object{"startsAt": at(-time.Minute)})))
	if got := member.announced(); len(got) != 1 || got[0] != "Now" {
		t.Errorf("after the change: %v", got)
	}
	admin.want(204, admin.change(http.MethodDelete, one, nil))
	admin.want(404, admin.change(http.MethodDelete, one, nil))
	admin.want(404, admin.change(http.MethodPut, one, news("Gone")))
	if got := member.announced(); len(got) != 0 {
		t.Errorf("after removal: %v", got)
	}
	for action, want := range map[string]int{"announcement.published": 4, "announcement.changed": 1, "announcement.removed": 1} {
		if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = $1`, action); n != want {
			t.Errorf("%s: %d records, want %d", action, n, want)
		}
	}
}

func TestAnnouncementsAreChecked(t *testing.T) {
	needs(t, "announcements")
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	long := strings.Repeat("x", 1001)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for field, body := range map[string]object{
		"level":          news("T", object{"level": "loud"}),
		"roleId":         news("T", object{"roleId": a.role(t, "team_owner")}),
		"texts":          news("T", object{"texts": object{"en": object{"title": "T", "body": "B"}, "xx": object{"title": "T", "body": "B"}}}),
		"texts.en.title": news(" "),
		"texts.en.body":  news("T", object{"texts": object{"en": object{"title": "T", "body": long}}}),
		"texts.hi.body":  news("T", object{"texts": object{"en": object{"title": "T", "body": "B"}, "hi": object{"title": "T"}}}),
		"endsAt":         news("T", object{"startsAt": past, "endsAt": past}),
	} {
		refusedWith(t, admin.post(adminAnnouncements, body), 422, field, "")
	}
	// Without English there is nothing to show most readers.
	refusedWith(t, admin.post(adminAnnouncements, object{"level": "info", "texts": object{"hi": object{"title": "T", "body": "B"}}}), 422, "texts.en.title", "")
	if n := a.count(t, `SELECT count(*) FROM announcements`); n != 0 {
		t.Errorf("%d made", n)
	}
}

// A role that is deleted takes what was said to it along.
func TestAnnouncementsToADeletedRoleGoWithIt(t *testing.T) {
	needs(t, "announcements")
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	role := a.platformRole(t, root, "Testers", "member@example.com", "platform:dashboard.dashboard.read")
	root.want(201, root.post(adminAnnouncements, news("To testers", object{"roleId": role})))
	root.want(204, root.change(http.MethodDelete, userAt(a.user(t, "member@example.com")), nil))
	r := root.change(http.MethodDelete, "/api/v1/admin/roles/"+role.String(), nil)
	if r.status != 200 && r.status != 204 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if n := a.count(t, `SELECT count(*) FROM announcements`); n != 0 {
		t.Errorf("%d remain", n)
	}
}
