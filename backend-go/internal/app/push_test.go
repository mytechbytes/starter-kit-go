package app_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"starterkit/internal/platform/config"
	"starterkit/internal/platform/push"
)

const (
	pushState   = "/api/v1/notifications/push"
	pushDevices = pushState + "/devices"
	pushRefresh = pushState + "/refresh"
)

// pushService stands in for the services browsers receive through.
type pushService struct {
	*httptest.Server
	mu       sync.Mutex
	received []string // the paths posted to
	answer   int
}

func (p *pushService) took() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.received
	p.received = nil
	return got
}

func (p *pushService) respond(status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answer = status
}

// pushing is an installation that can push, and the service it pushes through.
func pushing(t *testing.T) (acme, *pushService) {
	t.Helper()
	service := &pushService{answer: http.StatusCreated}
	service.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		service.mu.Lock()
		defer service.mu.Unlock()
		if len(body) > 0 && r.Header.Get("Content-Encoding") == "aes128gcm" && strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
			service.received = append(service.received, r.URL.Path)
		}
		w.WriteHeader(service.answer)
	}))
	t.Cleanup(service.Close)
	private, err := push.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := push.ParseKeys(private)
	if err != nil {
		t.Fatal(err)
	}
	a := withAcmeOn(t, func(w *world, _ string) {
		w.infra.Config.Push = &config.Push{Keys: keys, Subject: "mailto:ops@example.com", AllowPrivate: true}
		w.infra.Push = push.New(push.Options{Keys: keys, Subject: "mailto:ops@example.com", Insecure: true})
		w.build(t)
	})
	return a, service
}

func (p *pushService) subscription(t *testing.T, name string) object {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	return object{
		"endpoint": p.URL + "/" + name, "p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		"auth": base64.RawURLEncoding.EncodeToString(secret),
	}
}

type pushView struct {
	Available bool
	PublicKey string
	Devices   []struct {
		ID      uuid.UUID
		Name    string
		Current bool
	}
}

func (b *browser) push() pushView {
	b.t.Helper()
	var v pushView
	b.want(200, b.get(pushState)).into(b.t, &v)
	return v
}

func (b *browser) registered(body object) bool {
	b.t.Helper()
	var v struct{ Registered bool }
	b.want(200, b.post(pushRefresh, body)).into(b.t, &v)
	return v.Registered
}

// news has an administrator tell the member two things: that they were put in a team, and taken out again.
func (a acme) news(t *testing.T, admin *browser) {
	t.Helper()
	team := adminTeams + "/" + a.globex.String()
	admin.want(200, admin.post(team+"/members", object{"email": "member@example.com", "roleId": a.role(t, "member")}))
	membership := a.membership(t, a.globex, "member@example.com")
	admin.want(200, admin.change(http.MethodDelete, team+"/members/"+membership.String(), nil))
}

func TestNotificationsArePushedToTheBrowsersThatAsked(t *testing.T) {
	a, service := pushing(t)
	member := a.signedInAs(t, "member@example.com")
	state := member.push()
	if !state.Available || len(state.PublicKey) != 87 || len(state.Devices) != 0 {
		t.Fatalf("%+v", state)
	}
	channel := func() string {
		r := member.want(200, member.get("/api/v1/notifications/preferences"))
		return r.raw
	}
	if !strings.Contains(channel(), `"channel":"push","enabled":true,"locked":false,"unavailable":true`) {
		t.Errorf("without a browser: %s", channel())
	}
	phone := service.subscription(t, "phone")
	if member.registered(phone) {
		t.Error("a browser nobody registered was taken up")
	}
	member.want(204, member.post(pushDevices, phone))
	member.want(204, member.post(pushDevices, phone))
	member.want(204, member.post(pushDevices, service.subscription(t, "laptop")))
	state = member.push()
	if len(state.Devices) != 2 || !state.Devices[0].Current || state.Devices[0].Name == "" {
		t.Fatalf("%+v", state)
	}
	if !strings.Contains(channel(), `"channel":"push","enabled":true,"locked":false,"unavailable":false`) {
		t.Errorf("with a browser: %s", channel())
	}
	// The address works like a password: it is not readable where it is kept.
	if n := a.count(t, `SELECT count(*) FROM push_subscriptions WHERE position($1::bytea IN subscription) > 0`, []byte(service.URL)); n != 0 {
		t.Error("the address is stored readable")
	}

	admin := a.signedInAs(t, "admin@example.com")
	a.sent(t)
	service.took()
	a.news(t, admin)
	a.sent(t)
	if got := service.took(); len(got) != 4 {
		t.Fatalf("two pieces of news to two browsers: %v", got)
	}
	if n := a.count(t, `SELECT count(*) FROM notification_deliveries WHERE channel = 'push' AND status = 'sent' AND destination NOT LIKE 'http%'`); n != 4 {
		t.Errorf("%d recorded", n)
	}
	admin.want(200, admin.get("/api/v1/admin/deliveries?channel=push"))

	// Once the sign-in is ended, nothing more goes to its browsers until they are used again.
	admin.want(204, admin.post(userAt(a.user(t, "member@example.com"), "/sign-out"), nil))
	a.news(t, admin)
	a.sent(t)
	if got := service.took(); len(got) != 0 {
		t.Errorf("pushed to a browser whose sign-in was ended: %v", got)
	}
	member = a.signedInAs(t, "member@example.com")
	if len(member.push().Devices) != 0 {
		t.Error("listed without a sign-in")
	}
	if !member.registered(phone) {
		t.Fatal("their own browser is not taken up again")
	}
	a.news(t, admin)
	a.sent(t)
	if got := service.took(); len(got) != 2 || got[0] != "/phone" || got[1] != "/phone" {
		t.Errorf("%v", got)
	}
}

func TestPushedNotificationsFollowTheChoiceAndForgetGoneBrowsers(t *testing.T) {
	a, service := pushing(t)
	member, admin := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "admin@example.com")
	phone := service.subscription(t, "phone")
	member.want(204, member.post(pushDevices, phone))
	a.sent(t)
	add := func() { a.news(t, admin) }
	member.want(200, member.change(http.MethodPut, "/api/v1/notifications/preferences",
		object{"changes": []object{{"category": "team", "channel": "push", "enabled": false}}}))
	add()
	a.sent(t)
	if got := service.took(); len(got) != 0 {
		t.Errorf("pushed although turned off: %v", got)
	}
	member.want(200, member.change(http.MethodPut, "/api/v1/notifications/preferences",
		object{"changes": []object{{"category": "team", "channel": "push", "enabled": true}}}))
	// Security alerts reach the application and the mailbox come what may; a browser is the person's to choose.
	member.want(200, member.change(http.MethodPut, "/api/v1/notifications/preferences",
		object{"changes": []object{{"category": "security", "channel": "push", "enabled": false}}}))
	service.respond(http.StatusGone)
	add()
	a.sent(t)
	if n := a.count(t, `SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Error("a browser that is gone is still kept")
	}
	if n := a.count(t, `SELECT count(*) FROM notification_deliveries WHERE channel = 'push' AND status = 'skipped'`); n == 0 {
		t.Error("not recorded as skipped")
	}
}

func TestPushDevicesAreOnesOwnAndFew(t *testing.T) {
	a, service := pushing(t)
	member, owner := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "owner@example.com")
	shared := service.subscription(t, "shared")
	member.want(204, member.post(pushDevices, shared))
	device := member.push().Devices[0].ID
	owner.want(404, owner.change(http.MethodDelete, pushDevices+"/"+device.String(), nil))
	// Someone else on the same browser takes it over only by asking to.
	if owner.registered(shared) {
		t.Error("taken over by being used")
	}
	owner.want(204, owner.post(pushDevices, shared))
	if len(member.push().Devices) != 0 || len(owner.push().Devices) != 1 {
		t.Error("a browser sends to whoever asked last, and only to them")
	}
	for i := range 12 {
		owner.want(204, owner.post(pushDevices, service.subscription(t, strings.Repeat("d", i+1))))
	}
	if n := len(owner.push().Devices); n != 10 {
		t.Errorf("%d devices", n)
	}
	owner.want(204, owner.change(http.MethodDelete, pushDevices+"/"+owner.push().Devices[0].ID.String(), nil))
	refusedWith(t, owner.post(pushDevices, object{"endpoint": "nowhere", "p256dh": "x", "auth": "y"}), 422, "endpoint", "")
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.post(pushDevices, shared))
	// Signing out ends it.
	owner.want(204, owner.post("/api/v1/auth/logout", nil))
	again := a.signedInAs(t, "owner@example.com")
	if n := len(again.push().Devices); n != 0 {
		t.Errorf("%d devices after signing out", n)
	}
}

func TestPushSubscriptionsMoveToANewKey(t *testing.T) {
	a, service := pushing(t)
	member := a.signedInAs(t, "member@example.com")
	member.want(204, member.post(pushDevices, service.subscription(t, "phone")))
	changed := a.world
	changed.infra.Config.EncryptionKey, changed.infra.Config.OtherKeys = bytes.Repeat([]byte{9}, 32), [][]byte{a.infra.Config.EncryptionKey}
	changed.build(t)
	done, err := changed.modules.Center.Devices.Reseal(context.Background())
	if err != nil || done.Moved != 1 || len(done.Unreadable) != 0 {
		t.Fatalf("%+v %v", done, err)
	}
	// Under the new key alone it is still sent to.
	changed.infra.Config.OtherKeys = nil
	changed.build(t)
	only := serve(t, changed)
	admin := only.signedInAs(t, "admin@example.com")
	service.took()
	acme{site: only, team: a.team, globex: a.globex}.news(t, admin)
	only.sent(t)
	if got := service.took(); len(got) != 2 {
		t.Errorf("%v", got)
	}
}

func TestWithoutAKeyNothingIsPushed(t *testing.T) {
	a := withAcme(t)
	member := a.signedInAs(t, "member@example.com")
	if state := member.push(); state.Available || state.PublicKey != "" {
		t.Errorf("%+v", state)
	}
	refusedWith(t, member.post(pushDevices, object{"endpoint": "https://push.example.com/x", "p256dh": "x", "auth": "y"}), 409, "", "not set up")
	if r := member.want(200, member.get("/api/v1/notifications/preferences")); strings.Contains(r.raw, `"push"`) {
		t.Errorf("%s", r.raw)
	}
}
