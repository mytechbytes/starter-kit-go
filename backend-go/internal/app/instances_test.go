package app_test

import (
	"net/http"
	"testing"
	"time"

	"starterkit/internal/platform/storage"
	"starterkit/internal/testsupport"
)

// two serves the same installation twice, as two servers behind a proxy do: one database, one Redis and one bucket, and
// nothing else in common.
func two(t *testing.T) (first, second acme) {
	t.Helper()
	bucket := testsupport.ObjectStorage(t, "two-instances/"+t.Name()+"/")
	w := seeded(t)
	instance := func() acme {
		files, err := storage.NewS3(bucket)
		if err != nil {
			t.Fatal(err)
		}
		s := serve(t, w, func(w *world, _ string) { w.infra.Storage = files })
		a := acme{site: s, team: s.team(t, "Acme"), globex: s.team(t, "Globex")}
		a.memberRole = s.role(t, "member")
		return a
	}
	return instance(), instance()
}

// at is the same browser, cookies and all, with its requests going to another instance.
func (b *browser) on2(s site) *browser {
	moved := *b
	moved.site = s
	return &moved
}

// soon waits briefly for what travels between instances: far less than the time a cache takes to grow stale by itself.
func soon(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not on the other instance: %s", what)
		}
	}
}

func TestTwoInstancesAreOneApplication(t *testing.T) {
	first, second := two(t)
	member := first.signedInAs(t, "member@example.com")
	there := member.on2(second.site)

	// A sign-in made at one holds at the other, and either can renew it.
	there.want(200, there.get("/api/v1/auth/me"))
	there.want(204, there.post("/api/v1/auth/refresh", nil))
	member.want(200, member.get("/api/v1/auth/me"))

	// A file saved by one is served by the other.
	var profile struct{ User struct{ AvatarURL string } }
	member.want(200, member.upload("/api/v1/profile/avatar", "picture", picture(t, 40, 40))).into(t, &profile)
	served := there.want(200, there.get(profile.User.AvatarURL))
	if served.raw != member.want(200, member.get(profile.User.AvatarURL)).raw || len(served.raw) == 0 {
		t.Error("the two serve different files")
	}

	// A screen listening to one hears of what the other does.
	listening := there.listen(t)
	if got := listening.next(5 * time.Second); got != "ready" {
		t.Fatalf("the stream: %q", got)
	}
	root := first.signedInAs(t, "superadmin@example.com")
	team := adminTeams + "/" + first.globex.String()
	root.want(200, root.post(team+"/members", object{"email": "member@example.com", "roleId": first.memberRole}))
	if got := listening.next(5 * time.Second); got != "changed" {
		t.Errorf("heard %q", got)
	}
	listening.close()

	// What an administrator changes at one is in force at the other at once, though both had remembered what was before.
	rootThere := root.on2(second.site)
	visitor := second.browser(t)
	if !visitor.on()["team_creation"] || has("maintenance") && rootThere.want(200, rootThere.get(maintenanceNow)).raw == "" {
		t.Fatal("not as it started")
	}
	root.switchFeature("team_creation", false)
	soon(t, "a feature switched off", func() bool { return !visitor.on()["team_creation"] })
	switchedOff(t, there.post("/api/v1/teams", object{"name": "Mine"}))
	if has("maintenance") {
		root.want(200, root.maintain(true))
		soon(t, "maintenance mode", func() bool {
			return there.change(http.MethodPut, "/api/v1/profile/language", object{"language": "en"}).status == 503
		})
		rootThere.want(200, rootThere.maintain(false))
		home := member
		soon(t, "maintenance mode switched off at the other", func() bool {
			return home.change(http.MethodPut, "/api/v1/profile/language", object{"language": "en"}).status == 204
		})
	}
	wording := func() string { return visitor.want(200, visitor.get("/api/v1/i18n/web/hi")).raw }
	before := wording()
	root.want(204, root.setWording("web", "hi", "Settings", "विन्यास"))
	soon(t, "reworded text", func() bool { return wording() != before })

	// Tries are counted together: spreading them over both buys no more.
	guesser := first.browser(t)
	for i := range 5 {
		b := guesser
		if i%2 == 1 {
			b = guesser.on2(second.site)
		}
		b.signIn("owner@example.com", "wrong")
	}
	if r := guesser.on2(second.site).signIn("owner@example.com", password); r.status != 429 {
		t.Errorf("the sixth try: %d %s", r.status, r.raw)
	}

	// A sign-in ended at one is ended at the other at once.
	member.want(204, member.post("/api/v1/auth/logout", nil))
	there.want(401, there.get("/api/v1/auth/me"))
}
