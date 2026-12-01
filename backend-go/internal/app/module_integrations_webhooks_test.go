package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/app"
	"starterkit/internal/modules/integrations/webhooks"
	webhookspg "starterkit/internal/modules/integrations/webhooks/postgres"
	"starterkit/internal/platform/secrets"
)

func TestWebhooksAreSetUpByThoseWhoMay(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	owner, member := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "member@example.com")
	member.want(403, member.get(hooksOf(a.team)))
	member.want(403, member.post(hooksOf(a.team), newHook(to.URL, []string{"team.updated"})))
	outsider := a.signedInAs(t, "outsider@example.com")
	outsider.want(404, outsider.get(hooksOf(a.team)))

	refusedWith(t, owner.post(hooksOf(a.team), object{"url": to.URL, "events": []string{"team.updated"}, "currentPassword": "wrong"}), 422, "currentPassword", "")
	refusedWith(t, owner.post(hooksOf(a.team), newHook("ftp://example.com", []string{"team.updated"})), 422, "url", "")
	refusedWith(t, owner.post(hooksOf(a.team), newHook(to.URL, nil)), 422, "events", "at least one")
	refusedWith(t, owner.post(hooksOf(a.team), newHook(to.URL, []string{"team.deleted"})), 422, "events", "no such")
	// One who may set webhooks up, but not see invoices, cannot have them sent anywhere.
	limited := a.customRole(t, owner, "Hooks", "team:teams.team.read", "team:integrations.webhook.read", "team:integrations.webhook.update")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": limited}))
	if has("billing") {
		refusedWith(t, member.post(hooksOf(a.team), newHook(to.URL, []string{"billing.invoice_issued"})), 422, "events", "see yourself")
	}
	if got := member.hooks(a.team).Events; !slices.Equal(got, []string{"team.updated", "team.archived", "team.restored"}) {
		t.Errorf("offered %v", got)
	}

	id, secret := owner.addHook(a.team, to.URL+"/in?token=hidden", "team.updated", "team.updated")
	if !strings.HasPrefix(secret, "whsec_") || len(secret) < 40 {
		t.Fatalf("%q", secret)
	}
	if r := owner.get(hooksOf(a.team)); strings.Contains(r.raw, secret) {
		t.Error("the secret can be seen again")
	}
	if n := a.count(t, `SELECT count(*) FROM webhooks WHERE position(convert_to($1, 'UTF8') in secret) > 0`, secret); n != 0 {
		t.Error("the secret is stored readable")
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'integration.webhook_added' AND metadata::text LIKE '%hidden%'`); n != 0 {
		t.Error("the address's secret is in the audit log")
	}
	// One who may only look sees where it leads, no more.
	looking := a.customRole(t, owner, "Looking", "team:teams.team.read", "team:integrations.webhook.read")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": looking}))
	if got := member.hooks(a.team); strings.Contains(got.Items[0].URL, "hidden") || len(got.Events) != 0 {
		t.Errorf("%+v", got)
	}
	member.want(403, member.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
	// Switching it on and off asks no password; changing where it leads does.
	one := hooksOf(a.team, "/", id.String())
	owner.want(204, owner.patch(one, object{"enabled": false}))
	refusedWith(t, owner.patch(one, object{"url": to.URL}), 422, "currentPassword", "")
	refusedWith(t, owner.post(one+"/test", nil), 409, "", "switched off")
	owner.want(204, owner.patch(one, object{"enabled": true, "description": " Our  system "}))
	for range 9 {
		owner.addHook(a.team, to.URL+"/"+uuid.NewString(), "team.updated")
	}
	refusedWith(t, owner.post(hooksOf(a.team), newHook(to.URL, []string{"team.updated"})), 409, "", "as many webhooks")
	owner.want(204, owner.remove(one, nil))
	owner.want(404, owner.remove(one, nil))
	owner.want(404, owner.get(one+"/deliveries"))
}

func TestEventsAreSentSignedToWhoeverAskedForThem(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	owner := a.signedInAs(t, "owner@example.com")
	id, secret := owner.addHook(a.team, to.URL+"/in", "team.member_invited", "team.updated")
	other, _ := owner.addHook(a.team, to.URL+"/other", "team.member_removed")

	owner.want(201, owner.post(at(a.team, "/invitations"), object{"email": "new@example.com", "roleId": a.memberRole}))
	// A change that is refused tells nobody.
	owner.want(422, owner.post(at(a.team, "/invitations"), object{"email": "not an address", "roleId": a.memberRole}))
	// Nor does what happens in another team.
	outsider := a.signedInAs(t, "outsider@example.com")
	outsider.want(201, outsider.post(at(a.globex, "/invitations"), object{"email": "new@example.com", "roleId": a.memberRole}))
	if got := to.took(); len(got) != 0 {
		t.Fatal("sent before the worker ran")
	}
	a.send(t)
	got := to.took()
	if len(got) != 1 {
		t.Fatalf("%d deliveries", len(got))
	}
	d := got[0]
	// What a receiver checks, and that it can tell a forgery.
	signature := d.header.Get(webhooks.SignatureHeader)
	if err := webhooks.Verify(secret, signature, d.body, time.Now(), 5*time.Minute); err != nil {
		t.Errorf("%v: %s", err, signature)
	}
	for name, err := range map[string]error{
		"another secret": webhooks.Verify("whsec_other", signature, d.body, time.Now(), 5*time.Minute),
		"a changed body": webhooks.Verify(secret, signature, append(bytes.Clone(d.body), ' '), time.Now(), 5*time.Minute),
		"an old one":     webhooks.Verify(secret, signature, d.body, time.Now().Add(10*time.Minute), 5*time.Minute),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	var sent struct {
		ID, TeamID, ActorID uuid.UUID
		Type, CreatedAt     string
		Data                struct {
			Target  struct{ Type, ID string }
			Details map[string]any
		}
	}
	if err := json.Unmarshal(d.body, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Type != "team.member_invited" || sent.TeamID != a.team || sent.ActorID != a.user(t, "owner@example.com") ||
		sent.Data.Target.Type != "invitation" || sent.Data.Details["roleId"] != a.memberRole.String() {
		t.Errorf("%s", d.body)
	}
	if strings.Contains(string(d.body), "new@example.com") {
		t.Errorf("an address was passed on: %s", d.body)
	}
	if d.header.Get("Webhook-Event") != "team.member_invited" || d.header.Get("Content-Type") != "application/json" {
		t.Errorf("%v", d.header)
	}
	list := owner.deliveries(a.team, id)
	if list.Total != 1 || list.Items[0].Status != "sent" || *list.Items[0].ResponseStatus != 200 || list.Items[0].Attempts != 1 {
		t.Fatalf("%+v", list)
	}
	if r := owner.get(hooksOf(a.team, "/", id.String(), "/deliveries")); strings.Contains(r.raw, "the receiver holds") {
		t.Error("what the receiver answered is kept")
	}
	if owner.deliveries(a.team, other).Total != 0 {
		t.Error("sent to one that did not ask")
	}
	a.send(t)
	if len(to.took()) != 0 {
		t.Error("sent twice")
	}

	// A test, and sending one again with the same event id.
	owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
	owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/deliveries/", list.Items[0].ID.String(), "/redeliver"), nil))
	owner.want(404, owner.post(hooksOf(a.team, "/", other.String(), "/deliveries/", list.Items[0].ID.String(), "/redeliver"), nil))
	a.send(t)
	got = to.took()
	if len(got) != 2 {
		t.Fatalf("%d", len(got))
	}
	types := []string{got[0].header.Get("Webhook-Event"), got[1].header.Get("Webhook-Event")}
	slices.Sort(types)
	if !slices.Equal(types, []string{"team.member_invited", "webhook.ping"}) {
		t.Errorf("%v", types)
	}
	for _, again := range got {
		if again.header.Get("Webhook-Event") == "team.member_invited" && !bytes.Equal(again.body, d.body) {
			t.Errorf("sent again differently: %s", again.body)
		}
	}
}

func TestDeliveriesAreTriedAgainAndGivenUp(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	owner := a.signedInAs(t, "owner@example.com")
	id, _ := owner.addHook(a.team, to.URL, "team.updated")
	for _, status := range []int{http.StatusInternalServerError, http.StatusFound} {
		to.respond(status)
		owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
		a.send(t)
		first := owner.deliveries(a.team, id).Items[0]
		if first.Status != "pending" || first.Attempts != 1 || *first.ResponseStatus != status || first.NextAttemptAt == nil ||
			time.Until(*first.NextAttemptAt) < 20*time.Second || !strings.Contains(first.LastError, "answered") {
			t.Fatalf("%d: %+v", status, first)
		}
		// Not before its time.
		a.send(t)
		if n := len(to.took()); n != 1 {
			t.Fatalf("%d requests: a redirect was followed, or it was tried early", n)
		}
		for range 5 {
			a.exec(t, `UPDATE webhook_deliveries SET next_attempt_at = now() WHERE status = 'pending'`)
			a.send(t)
		}
		last := owner.deliveries(a.team, id).Items[0]
		if last.Status != "failed" || last.Attempts != 6 || last.NextAttemptAt != nil {
			t.Fatalf("%+v", last)
		}
		to.took()
	}
	// One whose worker never reported back is taken up again once its lease ends.
	to.respond(http.StatusOK)
	owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
	a.exec(t, `UPDATE webhook_deliveries SET status = 'sending', attempts = 1, next_attempt_at = now() - interval '1 second' WHERE status = 'pending'`)
	a.send(t)
	if got := owner.deliveries(a.team, id).Items[0]; got.Status != "sent" || got.Attempts != 2 {
		t.Errorf("%+v", got)
	}
	// More than are taken up at once all go.
	to.took()
	for range 90 {
		owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
	}
	a.send(t)
	if n := len(to.took()); n != 90 {
		t.Errorf("%d of 90", n)
	}
}

func TestAWebhookSendsOnlyWhileItsReasonsHold(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	owner, teamAdmin := a.signedInAs(t, "owner@example.com"), a.signedInAs(t, "teamadmin@example.com")
	root := a.signedInAs(t, "superadmin@example.com")
	id, _ := teamAdmin.addHook(a.team, to.URL, "team.updated", "team.member_role_changed")
	rename := func(name string) {
		t.Helper()
		owner.want(200, owner.patch(at(a.team), object{"name": name, "description": "", "invitationDays": 7}))
	}
	last := func() (string, string) {
		t.Helper()
		got := owner.deliveries(a.team, id).Items[0]
		return got.Status, got.LastError
	}
	// The news that its keeper lost the right does not go out either.
	owner.want(200, owner.patch(at(a.team, "/members/", a.admin.String()), object{"roleId": a.memberRole}))
	a.send(t)
	if status, why := last(); status != "skipped" || !strings.Contains(why, "no longer") || len(to.took()) != 0 {
		t.Errorf("%s %s", status, why)
	}
	if got := owner.hooks(a.team).Items[0]; !got.Stopped {
		t.Errorf("%+v", got)
	}
	refusedWith(t, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil), 409, "", "stopped")
	// Saving it again takes it over.
	owner.want(204, owner.patch(hooksOf(a.team, "/", id.String()), object{"enabled": true}))
	if got := owner.hooks(a.team).Items[0]; got.Stopped || got.KeptBy != "Alex Foster" {
		t.Errorf("%+v", got)
	}
	rename("One")
	a.send(t)
	if status, _ := last(); status != "sent" || len(to.took()) != 1 {
		t.Errorf("%s", status)
	}

	// While the team is put away, what happened is still told.
	rename("Two")
	owner.want(200, owner.post(at(a.team, "/archive"), nil))
	a.send(t)
	if status, why := last(); status != "sent" {
		t.Errorf("archived: %s %s", status, why)
	}
	owner.want(200, owner.post(at(a.team, "/restore"), nil))
	a.send(t)
	to.took()

	rename("Three")
	root.switchFeature("integrations", false)
	a.send(t)
	if n := a.count(t, `SELECT count(*) FROM webhook_deliveries WHERE status = 'skipped' AND last_error = 'integrations are switched off'`); n != 1 {
		t.Errorf("%d", n)
	}
	before := a.count(t, `SELECT count(*) FROM webhook_deliveries`)
	rename("Four")
	if n := a.count(t, `SELECT count(*) FROM webhook_deliveries`); n != before {
		t.Error("queued while off")
	}
	root.switchFeature("integrations", true)

	rename("Five")
	owner.want(204, owner.patch(hooksOf(a.team, "/", id.String()), object{"enabled": false}))
	a.send(t)
	if status, why := last(); status != "skipped" || !strings.Contains(why, "switched off") {
		t.Errorf("%s %s", status, why)
	}
	owner.want(204, owner.patch(hooksOf(a.team, "/", id.String()), object{"enabled": true}))
	rename("Six")
	a.exec(t, `UPDATE teams SET deleted_at = now() WHERE id = $1`, a.team)
	a.send(t)
	if n := a.count(t, `SELECT count(*) FROM webhook_deliveries WHERE status = 'skipped' AND last_error = 'the team is gone'`); n != 1 {
		t.Errorf("%d", n)
	}
	if got := to.took(); len(got) != 0 {
		t.Errorf("%d sent", len(got))
	}
}

// Built for people to use, the server calls nothing inside its own surroundings.
func TestWebhooksCannotReachIntoThePrivateNetwork(t *testing.T) {
	needs(t, "integrations")
	a := withAcme(t)
	var asked int
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked++ }))
	defer inside.Close()
	owner := a.signedInAs(t, "owner@example.com")
	for _, address := range []string{inside.URL, "https://localhost/x", "https://10.0.0.1/x", "https://169.254.169.254/latest", "http://example.com/x"} {
		refusedWith(t, owner.post(hooksOf(a.team), newHook(address, []string{"team.updated"})), 422, "url", "public internet")
	}
	id, _ := owner.addHook(a.team, "https://hooks.example.com/in", "team.updated")
	// As an address would be that was let in somehow: it is refused again when sending.
	a.exec(t, `UPDATE webhooks SET url = $2 WHERE id = $1`, id, inside.URL)
	owner.want(202, owner.post(hooksOf(a.team, "/", id.String(), "/test"), nil))
	a.send(t)
	got := owner.deliveries(a.team, id).Items[0]
	if asked != 0 || got.Status != "pending" || !strings.Contains(got.LastError, "may not be called") {
		t.Errorf("asked %d, %+v", asked, got)
	}
}

func TestWebhookSecretsAreReplacedAndMoveToANewKey(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	owner := a.signedInAs(t, "owner@example.com")
	id, first := owner.addHook(a.team, to.URL, "team.updated")
	one := hooksOf(a.team, "/", id.String())
	refusedWith(t, owner.post(one+"/secret", object{"currentPassword": "wrong"}), 422, "currentPassword", "")
	var next struct{ Secret string }
	owner.want(200, owner.post(one+"/secret", proof(nil))).into(t, &next)
	changed := a.world
	changed.infra.Config.EncryptionKey, changed.infra.Config.OtherKeys = bytes.Repeat([]byte{9}, 32), [][]byte{a.infra.Config.EncryptionKey}
	changed.build(t)
	box, err := secrets.NewBox(changed.infra.Config.EncryptionKey, changed.infra.Config.OtherKeys...)
	if err != nil {
		t.Fatal(err)
	}
	done, err := (&webhooks.Service{Repository: webhookspg.NewRepository(changed.db), Box: box}).Reseal(context.Background())
	if err != nil || done.Moved != 1 || len(done.Unreadable) != 0 {
		t.Fatalf("%+v %v", done, err)
	}
	changed.infra.Config.OtherKeys = nil
	changed.build(t)
	owner.want(202, owner.post(one+"/test", nil))
	changed.runJob(t, "webhooks")
	got := to.took()
	if len(got) != 1 {
		t.Fatalf("%d", len(got))
	}
	signature := got[0].header.Get(webhooks.SignatureHeader)
	if webhooks.Verify(next.Secret, signature, got[0].body, time.Now(), time.Minute) != nil || webhooks.Verify(first, signature, got[0].body, time.Now(), time.Minute) == nil {
		t.Error("not signed with the new secret alone")
	}
}

func TestOldWebhookDeliveriesAreRemoved(t *testing.T) {
	needs(t, "integrations")
	a, to := hooked(t)
	hook, _ := a.signedInAs(t, "owner@example.com").addHook(a.team, to.URL, "team.updated")
	now := time.Now()
	for _, days := range []int{31, 29} {
		for _, status := range []string{"sent", "failed", "skipped", "pending"} {
			a.exec(t, `INSERT INTO webhook_deliveries (id, webhook_id, event, payload, status, created_at)
				VALUES ($1, $2, 'team.updated', '{}', $3, $4)`, uuid.New(), hook, status, now.Add(-time.Duration(days)*24*time.Hour))
		}
	}
	removed, err := app.Prune(context.Background(), a.modules, now)
	if err != nil {
		t.Fatal(err)
	}
	// One still waiting to be sent stays, however old.
	if removed["webhook deliveries"] != 3 || a.count(t, `SELECT count(*) FROM webhook_deliveries`) != 5 {
		t.Errorf("removed %d, %d left", removed["webhook deliveries"], a.count(t, `SELECT count(*) FROM webhook_deliveries`))
	}
}
