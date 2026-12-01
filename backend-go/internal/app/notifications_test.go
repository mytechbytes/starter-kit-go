package app_test

import (
	"bufio"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type notice struct {
	ID       uuid.UUID
	Category string
	Event    string
	Title    string
	Body     string
	Link     *string
	Read     bool
	Archived bool
}

type notices struct {
	Items []notice
	Total int
}

func (b *browser) notices(query string) notices {
	b.t.Helper()
	var n notices
	b.want(200, b.get("/api/v1/notifications"+query)).into(b.t, &n)
	return n
}

// events lists what the inbox holds, oldest first.
func (b *browser) events() []string {
	b.t.Helper()
	var out []string
	for _, n := range b.notices("?sort=createdAt&pageSize=100&status=all").Items {
		out = append(out, n.Event)
	}
	return out
}

func (b *browser) unread() int {
	b.t.Helper()
	var s struct{ Unread int }
	b.want(200, b.get("/api/v1/notifications/summary")).into(b.t, &s)
	return s.Unread
}

// subjects of the messages sent to an address.
func subjects(s site, t *testing.T, to string) []string {
	t.Helper()
	var out []string
	for _, m := range s.sent(t) {
		if m.To == to {
			out = append(out, m.Subject+m.Text)
		}
	}
	return out
}

func TestWelcomeAfterJoining(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	b.want(200, b.post("/api/v1/auth/register", registration("nia@example.com", "a good password")))
	token := tokenIn(t, s.only(t))
	if n := s.count(t, `SELECT count(*) FROM notifications`); n != 0 {
		t.Errorf("told before the account can be used: %d", n)
	}
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": token, "password": "a good password"}))
	got := b.notices("")
	if got.Total != 1 || got.Items[0].Event != "account.welcome" || got.Items[0].Title != "Welcome to Starter Kit" || *got.Items[0].Link != "/profile" {
		t.Errorf("%+v", got)
	}
	if len(s.sent(t)) != 0 {
		t.Error("the welcome stays in the application")
	}
}

func TestTheNotificationCentre(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	path := at(a.team, "/members/", a.member.String())
	owner.want(200, owner.patch(path, object{"roleId": a.teamAdminRole}))
	owner.want(200, owner.post(path+"/suspend", nil))
	owner.want(200, owner.post(path+"/reactivate", nil))

	if got := member.events(); !slices.Equal(got, []string{"team.role_changed", "team.member_suspended", "team.member_reactivated"}) {
		t.Fatalf("%v", got)
	}
	list := member.notices("")
	newest := list.Items[0]
	if newest.Event != "team.member_reactivated" || newest.Category != "team" || *newest.Link != "/teams/"+a.team.String() || newest.Read {
		t.Errorf("%+v", newest)
	}
	if list.Items[2].Body != "You are now Team Admin." {
		t.Errorf("%+v", list.Items[2])
	}
	if n := member.unread(); n != 3 {
		t.Errorf("unread %d", n)
	}
	change := func(action string, want int, ids ...uuid.UUID) {
		t.Helper()
		var r struct{ Changed int }
		member.want(200, member.post("/api/v1/notifications/"+action, object{"ids": ids})).into(t, &r)
		if r.Changed != want {
			t.Errorf("%s changed %d, want %d", action, r.Changed, want)
		}
	}
	change("read", 1, newest.ID)
	change("read", 0, newest.ID)
	if member.unread() != 2 || member.notices("?status=read").Total != 1 || member.notices("?status=unread").Total != 2 {
		t.Error("reading was not counted")
	}
	change("unread", 1, newest.ID)
	change("archive", 1, newest.ID)
	if got := member.notices(""); got.Total != 2 {
		t.Errorf("an archived one is still in the inbox: %+v", got)
	}
	if got := member.notices("?status=archived"); got.Total != 1 || !got.Items[0].Archived || !got.Items[0].Read {
		t.Errorf("%+v", got)
	}
	change("restore", 1, newest.ID)
	change("delete", 1, newest.ID)
	if got := member.notices("?status=all"); got.Total != 2 {
		t.Errorf("a deleted one is listed: %+v", got)
	}
	change("delete", 0, newest.ID)
	if n := worded(a, t, newest.ID); n != 0 {
		t.Error("the words of a deleted notification are kept")
	}

	if got := member.notices("?q=suspended"); got.Total != 1 {
		t.Errorf("%+v", got)
	}
	if got := member.notices("?category=security"); got.Total != 0 {
		t.Errorf("%+v", got)
	}
	if got := member.notices("?pageSize=1&page=2&sort=createdAt"); got.Total != 2 || len(got.Items) != 1 || got.Items[0].Event != "team.member_suspended" {
		t.Errorf("%+v", got)
	}
	for _, query := range []string{"?status=gone", "?category=gossip", "?sort=title"} {
		member.want(422, member.get("/api/v1/notifications"+query))
	}
	member.want(422, member.post("/api/v1/notifications/read", object{"ids": []string{}}))
	var all struct{ Changed int }
	member.want(200, member.post("/api/v1/notifications/read-all", nil)).into(t, &all)
	if all.Changed != 2 || member.unread() != 0 {
		t.Errorf("%+v", all)
	}

	// Nobody reaches another's notifications.
	target := member.notices("").Items[0].ID
	for _, action := range []string{"unread", "archive", "delete"} {
		var r struct{ Changed int }
		owner.want(200, owner.post("/api/v1/notifications/"+action, object{"ids": []uuid.UUID{target}})).into(t, &r)
		if r.Changed != 0 {
			t.Errorf("someone else's was changed by %s", action)
		}
	}
	if got := owner.notices("?status=all"); got.Total != 0 {
		t.Errorf("the one who made the changes was told of them: %+v", got)
	}
	if got := member.notices(""); got.Total != 2 || member.unread() != 0 {
		t.Errorf("%+v", got)
	}
	nobody := a.browser(t)
	for _, r := range []reply{
		nobody.get("/api/v1/notifications"), nobody.get("/api/v1/notifications/summary"), nobody.get("/api/v1/notifications/stream"),
		nobody.post("/api/v1/notifications/read-all", nil), nobody.get("/api/v1/notifications/preferences"),
	} {
		if r.status != 401 {
			t.Errorf("%d %s", r.status, r.raw)
		}
	}
}

// worded counts what is left of a notification's words.
func worded(a acme, t *testing.T, id uuid.UUID) int {
	return a.count(t, `SELECT count(*) FROM notifications WHERE id = $1 AND (title <> '' OR body <> '' OR link IS NOT NULL)`, id)
}

func TestNothingIsToldOfWhatDidNotHappen(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	owner.want(422, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.ownerRole}))
	admin := a.signedInAs(t, "teamadmin@example.com")
	admin.want(403, admin.remove(at(a.team, "/members/", a.owner.String()), nil))
	if n := a.count(t, `SELECT count(*) FROM notifications`) + a.count(t, `SELECT count(*) FROM notification_deliveries`); n != 0 {
		t.Errorf("%d messages for refused changes", n)
	}
}

type choices struct {
	Categories []struct {
		Key      string
		Channels []struct {
			Channel     string
			Enabled     bool
			Locked      bool
			Unavailable bool
		}
	}
}

// says reads one box of the preferences as "on", "off", with "locked" or "unavailable".
func (c choices) says(category, channel string) string {
	for _, cat := range c.Categories {
		for _, box := range cat.Channels {
			if cat.Key == category && box.Channel == channel {
				out := "off"
				if box.Enabled {
					out = "on"
				}
				if box.Locked {
					out += " locked"
				}
				if box.Unavailable {
					out += " unavailable"
				}
				return out
			}
		}
	}
	return "absent"
}

func TestWhatPeopleChooseDecidesWhatTheyGet(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	read := func() choices {
		var c choices
		member.want(200, member.get("/api/v1/notifications/preferences")).into(t, &c)
		return c
	}
	box := func(category, channel string, enabled bool) object {
		return object{"category": category, "channel": channel, "enabled": enabled}
	}
	choose := func(status int, changes ...object) reply {
		t.Helper()
		return member.want(status, member.change(http.MethodPut, "/api/v1/notifications/preferences", object{"changes": changes}))
	}
	c := read()
	offered := map[[2]string]string{
		{"security", "in_app"}: "on locked", {"security", "email"}: "on locked", {"security", "sms"}: "off unavailable",
		{"team", "in_app"}: "on", {"team", "email"}: "on", {"team", "sms"}: "off unavailable",
		{"account", "email"}: "absent", {"administration", "email"}: "on",
	}
	if has("billing") {
		offered[[2]string{"billing", "in_app"}], offered[[2]string{"billing", "email"}] = "on", "on"
	}
	for key, want := range offered {
		if got := c.says(key[0], key[1]); got != want {
			t.Errorf("%v: %q, want %q", key, got, want)
		}
	}
	choose(422, box("security", "email", false))
	choose(422, box("security", "in_app", false))
	choose(422, box("account", "email", false))
	choose(422, box("team", "carrier_pigeon", true))
	// All of them, or none.
	choose(422, box("team", "email", false), box("security", "email", false))
	if got := read().says("team", "email"); got != "on" {
		t.Errorf("part of a refused change was kept: %q", got)
	}
	choose(200, box("security", "email", true), box("team", "email", false))

	path := at(a.team, "/members/", a.member.String())
	owner.want(200, owner.patch(path, object{"roleId": a.teamAdminRole}))
	if got := subjects(a.site, t, "member@example.com"); len(got) != 0 {
		t.Errorf("email was turned off: %v", got)
	}
	if got := member.events(); !slices.Equal(got, []string{"team.role_changed"}) {
		t.Errorf("%v", got)
	}

	choose(200, box("team", "email", true), box("team", "in_app", false))
	owner.want(200, owner.patch(path, object{"roleId": a.memberRole}))
	if got := subjects(a.site, t, "member@example.com"); len(got) != 1 {
		t.Errorf("%v", got)
	}
	if got := member.events(); len(got) != 1 {
		t.Errorf("the application was turned off: %v", got)
	}

	// Text messages go to a number that has been shown, once asked for.
	a.exec(t, `UPDATE users SET phone = $1, phone_verified_at = now() WHERE email = 'member@example.com'`, number)
	if got := read().says("team", "sms"); got != "off" {
		t.Errorf("%q", got)
	}
	choose(200, box("team", "sms", true), box("security", "sms", true))
	owner.want(204, owner.remove(path, nil))
	owner.want(201, owner.post("/api/v1/teams", object{"name": "Second"}))
	a.sent(t)
	member.want(204, member.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "the next password"}))
	var texts, mails int
	for _, m := range a.sent(t) {
		switch m.To {
		case number:
			texts++
			if !strings.Contains(m.Text, "password was changed") {
				t.Errorf("%+v", m)
			}
		case "member@example.com":
			mails++
		}
	}
	if texts != 1 || mails != 1 {
		t.Errorf("%d texts, %d emails", texts, mails)
	}
}

const chrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
const newerChrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36"
const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile Safari/604.1"

func TestASignInFromANewDeviceIsToldOf(t *testing.T) {
	s := serve(t, seeded(t))
	from := func(agent string) *browser {
		b := s.browser(t)
		b.agent = agent
		b.want(200, b.signIn("member@example.com", password))
		return b
	}
	first := from(chrome)
	from(chrome)
	from(newerChrome) // the same device, brought up to date
	if got := first.events(); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	// A wrong password makes no device familiar.
	stranger := s.browser(t)
	stranger.agent = phone
	stranger.want(401, stranger.signIn("member@example.com", "wrong password"))

	other := from(phone)
	got := other.notices("")
	if got.Total != 1 || got.Items[0].Event != "security.new_sign_in" || got.Items[0].Body != "Safari on iOS, from 198.51.100.10." {
		t.Errorf("%+v", got)
	}
	mail := subjects(s, t, "member@example.com")
	if len(mail) != 1 || !strings.Contains(mail[0], "Safari on iOS") || !strings.Contains(mail[0], "/forgot-password") {
		t.Errorf("%v", mail)
	}
	from(phone)
	if got := first.events(); len(got) != 1 {
		t.Errorf("told again: %v", got)
	}
}

func TestACopiedSessionKeyIsToldOf(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	stolen := b.held("/api/v1/auth/refresh", "refresh_token")
	b.want(204, b.post("/api/v1/auth/refresh", nil))
	s.exec(t, `UPDATE refresh_tokens SET used_at = now() - interval '1 minute' WHERE used_at IS NOT NULL`)
	if r := refreshWith(s, t, stolen); r.status != 401 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	mail := subjects(s, t, "member@example.com")
	if len(mail) != 1 || !strings.Contains(mail[0], "used twice") {
		t.Errorf("%v", mail)
	}
	again := s.signedInAs(t, "member@example.com")
	if got := again.events(); !slices.Equal(got, []string{"security.session_reused"}) {
		t.Errorf("%v", got)
	}
}

func TestChangesToAnAccountAreToldInTheApplication(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	b.turnOn()
	b.want(204, b.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "the next password"}))
	if got := b.events(); !slices.Equal(got, []string{"auth.two_step_on", "auth.password_changed"}) {
		t.Errorf("%v", got)
	}
	if got := b.notices("?category=security"); got.Total != 2 || *got.Items[0].Link != "/settings/security" {
		t.Errorf("%+v", got)
	}
}

func TestTeamNewsReachesThoseItConcerns(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	reviewer := a.customRole(t, owner, "Reviewer")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": reviewer}))
	// A new name changes nothing anyone may do.
	owner.want(200, owner.patch(at(a.team, "/roles/", reviewer.String()), object{"name": "Checker", "permissions": []string{}}))
	owner.want(200, owner.patch(at(a.team, "/roles/", reviewer.String()), object{"name": "Checker", "permissions": []string{"team:members.member.invite"}}))
	owner.want(200, owner.post(at(a.team, "/ownership"), object{"memberId": a.member, "currentPassword": password}))
	if got := member.events(); !slices.Equal(got, []string{"team.role_changed", "team.permissions_changed", "team.ownership"}) {
		t.Errorf("%v", got)
	}
	owner.want(204, owner.post(at(a.team, "/leave"), nil))
	if got := owner.events(); len(got) != 0 {
		t.Errorf("told of what they did themself: %v", got)
	}
}

type waiting struct {
	Items []struct {
		ID       uuid.UUID
		TeamID   uuid.UUID
		TeamName string
		RoleName string
	}
}

func TestInvitationsFindPeopleInTheApplication(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	invitee := a.signedInAs(t, "outsider@example.com")
	sent, token := a.invite(t, owner, "outsider@example.com", a.memberRole)
	got := invitee.notices("")
	if got.Total != 1 || got.Items[0].Event != "team.invitation_received" || *got.Items[0].Link != "/settings/teams" ||
		strings.Contains(got.Items[0].Body+got.Items[0].Title, token) {
		t.Fatalf("%+v", got)
	}
	// Someone without an account has nowhere to be told but the email.
	a.invite(t, owner, "nia@example.com", a.memberRole)
	if n := a.count(t, `SELECT count(*) FROM notifications`); n != 1 {
		t.Errorf("%d notifications", n)
	}

	list := func(b *browser) waiting {
		var w waiting
		b.want(200, b.get("/api/v1/team-invitations")).into(t, &w)
		return w
	}
	mine := list(invitee)
	if len(mine.Items) != 1 || mine.Items[0].ID != sent.ID || mine.Items[0].TeamName != "Acme" || mine.Items[0].RoleName != "Member" {
		t.Fatalf("%+v", mine)
	}
	answer := "/api/v1/team-invitations/" + sent.ID.String()
	// Someone else's invitation is nothing to anyone else, its sender included.
	for _, b := range []*browser{owner, a.signedInAs(t, "member@example.com"), a.signedInAs(t, "superadmin@example.com")} {
		if len(list(b).Items) != 0 {
			t.Error("another's invitation is listed")
		}
		b.want(404, b.post(answer+"/accept", nil))
		b.want(404, b.post(answer+"/reject", nil))
	}
	a.browser(t).want(401, a.browser(t).post(answer+"/accept", nil))
	invitee.want(404, invitee.post("/api/v1/team-invitations/"+uuid.NewString()+"/accept", nil))
	// An address not shown to be one's own gets nothing.
	a.exec(t, `UPDATE users SET email_verified_at = NULL WHERE email = 'outsider@example.com'`)
	if len(list(invitee).Items) != 0 {
		t.Error("listed for an unconfirmed address")
	}
	invitee.want(404, invitee.post(answer+"/accept", nil))
	a.exec(t, `UPDATE users SET email_verified_at = now() WHERE email = 'outsider@example.com'`)

	a.sent(t)
	invitee.want(200, invitee.post(answer+"/accept", nil))
	if v := invitee.team(a.team); v.RoleName != "Member" {
		t.Errorf("%+v", v)
	}
	invitee.want(410, invitee.post(answer+"/accept", nil))
	if len(list(invitee).Items) != 0 {
		t.Error("an answered invitation still waits")
	}
	if got := owner.events(); !slices.Equal(got, []string{"team.invitation_accepted"}) {
		t.Errorf("%v", got)
	}
	if mail := subjects(a.site, t, "owner@example.com"); len(mail) != 1 || !strings.Contains(mail[0], "/teams/"+a.team.String()+"/members") {
		t.Errorf("%v", mail)
	}
}

func TestAnInvitationCanBeDeclinedInTheApplication(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	admin := a.signedInAs(t, "teamadmin@example.com")
	invitee := a.signedInAs(t, "outsider@example.com")
	first, _ := a.invite(t, admin, "outsider@example.com", a.memberRole)
	invitee.want(204, invitee.post("/api/v1/team-invitations/"+first.ID.String()+"/reject", nil))
	if n := a.count(t, `SELECT count(*) FROM team_invitations WHERE status = 'rejected'`); n != 1 {
		t.Error("not declined")
	}
	second, _ := a.invite(t, admin, "outsider@example.com", a.memberRole)
	owner.want(204, owner.remove(at(a.team, "/members/", a.admin.String()), nil))
	var w waiting
	invitee.want(200, invitee.get("/api/v1/team-invitations")).into(t, &w)
	if len(w.Items) != 0 {
		t.Errorf("%+v", w)
	}
	invitee.want(410, invitee.post("/api/v1/team-invitations/"+second.ID.String()+"/accept", nil))
	invitee.want(404, invitee.get(at(a.team)))
}

// live is an open stream, read line by line.
type live struct {
	lines  chan string
	status int
	close  func()
}

func (b *browser) listen(t *testing.T) live {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, b.site.url+"/api/v1/notifications/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	l := live{lines: make(chan string, 100), status: response.StatusCode, close: func() {
		cancel()
		_ = response.Body.Close()
	}}
	t.Cleanup(l.close)
	if l.status == 200 && (!strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") || response.Header.Get("X-Accel-Buffering") != "no") {
		t.Errorf("%v", response.Header)
	}
	go func() {
		defer close(l.lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			if line := scanner.Text(); strings.HasPrefix(line, "event: ") {
				l.lines <- strings.TrimPrefix(line, "event: ")
			}
		}
	}()
	return l
}

// next waits for an event; "" if the stream ends, "nothing" if none comes in time.
func (l live) next(wait time.Duration) string {
	select {
	case event := <-l.lines:
		return event
	case <-time.After(wait):
		return "nothing"
	}
}

func TestOpenScreensHearAtOnce(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	mine, others := member.listen(t), owner.listen(t)
	for _, l := range []live{mine, others} {
		if l.status != 200 || l.next(5*time.Second) != "ready" {
			t.Fatalf("the stream did not start: %d", l.status)
		}
	}
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.teamAdminRole}))
	if got := mine.next(5 * time.Second); got != "changed" {
		t.Fatalf("%q", got)
	}
	if got := others.next(300 * time.Millisecond); got != "nothing" {
		t.Errorf("someone else heard: %q", got)
	}
	// Reading on one screen tells the others.
	member.want(200, member.post("/api/v1/notifications/read-all", nil))
	if got := mine.next(5 * time.Second); got != "changed" {
		t.Errorf("%q", got)
	}
	// The stream ends with the sign-in.
	member.want(204, member.post("/api/v1/auth/logout", nil))
	if got := mine.next(5 * time.Second); got != "" {
		t.Errorf("still open after signing out: %q", got)
	}
}

func TestOnePersonCannotHoldEndlessStreams(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	var open []live
	for range 8 {
		l := b.listen(t)
		if l.status != 200 || l.next(5*time.Second) != "ready" {
			t.Fatalf("%d", l.status)
		}
		open = append(open, l)
	}
	if l := b.listen(t); l.status != 429 {
		t.Errorf("a ninth: %d", l.status)
	}
	open[0].close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		l := b.listen(t)
		if l.status == 200 {
			break
		}
		l.close()
		if time.Now().After(deadline) {
			t.Fatal("a closed stream still counts")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type templateView struct {
	Event, Channel, Subject, Body string
	Changed                       bool
	Required                      []string
	Variables                     []struct{ Name, Example string }
}

func TestAdministratorsRewordMessages(t *testing.T) {
	s := serve(t, seeded(t))
	admin := s.signedInAs(t, "superadmin@example.com")
	const base = "/api/v1/admin/notification-templates"
	find := func(event, channel string) templateView {
		var list struct{ Items []templateView }
		admin.want(200, admin.get(base)).into(t, &list)
		for _, item := range list.Items {
			if item.Event == event && item.Channel == channel {
				return item
			}
		}
		t.Fatalf("no %s %s", event, channel)
		return templateView{}
	}
	reset := find("auth.reset_password", "email")
	if reset.Changed || !slices.Equal(reset.Required, []string{"Link"}) || len(reset.Variables) != 3 {
		t.Errorf("%+v", reset)
	}
	path := base + "/auth.reset_password/email"
	for _, body := range []string{"No link here", "{{.Link}} {{.Password}}", "{{.Link}}{{range .Name}}{{end}}"} {
		if r := admin.want(422, admin.change(http.MethodPut, path, object{"subject": "Reset", "body": body})); r.body.Error.Fields["body"] == "" {
			t.Errorf("%s", r.raw)
		}
	}
	admin.want(404, admin.change(http.MethodPut, base+"/auth.reset_password/sms", object{"body": "{{.Link}}"}))
	admin.want(404, admin.change(http.MethodPut, base+"/auth.nothing/email", object{"subject": "x", "body": "x"}))

	var preview struct{ Subject, Body string }
	admin.want(200, admin.post(path+"/preview", object{"subject": "{{.App}} password", "body": "Dear {{.Name}}: {{.Link}}"})).into(t, &preview)
	if preview.Subject != "Starter Kit password" || !strings.HasPrefix(preview.Body, "Dear Sam Taylor: https://") {
		t.Errorf("%+v", preview)
	}
	if find("auth.reset_password", "email").Changed {
		t.Error("looking saved it")
	}

	admin.want(200, admin.change(http.MethodPut, path, object{"subject": "Our own words", "body": "Dear {{.Name}}: {{.Link}}"}))
	if v := find("auth.reset_password", "email"); !v.Changed || v.Subject != "Our own words" {
		t.Errorf("%+v", v)
	}
	b := s.browser(t)
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	if m := s.only(t); m.Subject != "Our own words" || !strings.Contains(m.Text, "Dear Jordan Lee: "+s.url+"/reset-password#token=") {
		t.Errorf("%+v", m)
	}
	admin.want(200, admin.remove(path, nil))
	if v := find("auth.reset_password", "email"); v.Changed || v.Subject != reset.Subject {
		t.Errorf("%+v", v)
	}

	// Wording inside the application too.
	admin.want(200, admin.change(http.MethodPut, base+"/auth.password_changed/in_app", object{"subject": "New password", "body": "Done, {{.Name}}."}))
	member := s.signedInAs(t, "member@example.com")
	member.want(204, member.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "the next password"}))
	if got := member.notices(""); got.Items[0].Title != "New password" || got.Items[0].Body != "Done, Jordan Lee." {
		t.Errorf("%+v", got)
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE category = 'admin' AND action LIKE 'notification.template_%'`); n != 3 {
		t.Errorf("%d entries in the audit trail", n)
	}

	// Seeing is one permission, changing another; people have neither.
	operator := s.signedInAs(t, "admin@example.com")
	operator.want(200, operator.get(base))
	for _, r := range []reply{member.get(base), member.change(http.MethodPut, path, object{"subject": "x", "body": "{{.Link}}"}), member.remove(path, nil)} {
		if r.status != 403 {
			t.Errorf("%d %s", r.status, r.raw)
		}
	}
	s.browser(t).want(401, s.browser(t).get(base))
}

func TestDeletingAnAccountErasesWhatItWasTold(t *testing.T) {
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	member := a.signedInAs(t, "member@example.com")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": a.teamAdminRole}))
	member.want(200, member.change(http.MethodPut, "/api/v1/notifications/preferences",
		object{"changes": []object{{"category": "team", "channel": "email", "enabled": false}}}))
	export := member.want(200, member.get("/api/v1/profile/export"))
	for _, part := range []string{`"notifications"`, "Your role in Acme changed", `"notificationChoices"`} {
		if !strings.Contains(export.raw, part) {
			t.Errorf("the export lacks %s", part)
		}
	}
	id := a.user(t, "member@example.com")
	member.want(204, member.post("/api/v1/profile/delete", object{"currentPassword": password}))
	for _, table := range []string{"notifications", "notification_preferences", "notification_deliveries"} {
		if n := a.count(t, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, id); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
}
