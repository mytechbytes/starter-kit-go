package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMaintenanceStopsChangesButNotAdministrators(t *testing.T) {
	needs(t, "maintenance")
	a := withAcme(t)
	root, admin, member := a.signedInAs(t, "superadmin@example.com"), a.signedInAs(t, "admin@example.com"), a.signedInAs(t, "member@example.com")
	visitor := a.browser(t)
	if r := visitor.want(200, visitor.get(maintenanceNow)); !strings.Contains(r.raw, `"enabled":false`) {
		t.Errorf("%s", r.raw)
	}
	member.want(403, member.maintain(true))
	member.want(403, member.get(adminMaintenance))
	end := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	refusedWith(t, root.maintain(true, object{"expectedEnd": "2000-01-01T00:00:00Z"}), 422, "expectedEnd", "")
	refusedWith(t, root.maintain(true, object{"messages": object{"xx": "Hello"}}), 422, "messages", "")
	refusedWith(t, root.maintain(true, object{"messages": object{"en": strings.Repeat("x", 501)}}), 422, "messages.en", "")
	// What is being prepared is not told while it is off.
	root.want(200, root.maintain(false, object{"messages": object{"en": "Moving house."}}))
	if r := visitor.want(200, visitor.get(maintenanceNow)); strings.Contains(r.raw, "Moving") {
		t.Errorf("%s", r.raw)
	}
	root.want(200, root.maintain(true, object{"messages": object{"en": "Moving house.", "hi": " "}, "expectedEnd": end}))
	if r := visitor.want(200, visitor.get(maintenanceNow)); !strings.Contains(r.raw, `"en":"Moving house."`) || strings.Contains(r.raw, `"hi"`) || !strings.Contains(r.raw, `"expectedEnd":"2`) {
		t.Errorf("%s", r.raw)
	}

	// Looking goes on; changing does not, in any part, signed in or not.
	member.want(200, member.get("/api/v1/profile"))
	member.want(200, member.get(at(a.team)))
	underMaintenance(t, member.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}))
	underMaintenance(t, member.post("/api/v1/teams", object{"name": "Mine"}))
	underMaintenance(t, member.post("/api/v1/notifications/read-all", nil))
	underMaintenance(t, visitor.post("/api/v1/auth/register", object{"firstName": "Nia", "email": "nia@example.com", "password": password, "acceptTerms": true}))
	underMaintenance(t, visitor.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	if n := a.count(t, `SELECT count(*) FROM users WHERE email = 'nia@example.com'`); n != 0 {
		t.Error("an account was made")
	}
	// Getting in and out goes on.
	other := a.signedInAs(t, "owner@example.com")
	other.want(204, other.post("/api/v1/auth/logout", nil))
	// Those allowed to keep working do.
	admin.want(201, admin.post("/api/v1/teams", object{"name": "Made during maintenance"}))
	root.want(201, root.post("/api/v1/teams", object{"name": "Also made"}))

	root.want(200, root.maintain(false))
	member.want(204, member.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}))
	for action, want := range map[string]int{"maintenance.started": 1, "maintenance.ended": 1, "maintenance.notice_changed": 1} {
		if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = $1`, action); n != want {
			t.Errorf("%s: %d records, want %d", action, n, want)
		}
	}
}

// The permission to switch is enough to switch off, so that nobody who could end it is shut out of doing so.
func TestWhoeverMaySwitchMaintenanceCanSwitchItOff(t *testing.T) {
	needs(t, "maintenance")
	a := withAcme(t)
	root := a.signedInAs(t, "superadmin@example.com")
	a.platformRole(t, root, "Switcher", "member@example.com", "platform:maintenance.mode.update")
	switcher := a.signedInAs(t, "member@example.com")
	switcher.want(200, switcher.maintain(true))
	underMaintenance(t, switcher.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}))
	switcher.want(200, switcher.maintain(false))
}
