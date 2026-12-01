package app_test

import (
	"net/http"
	"testing"
)

// Someone who lost the confirmation of a new account asks for another; the answer tells nothing about who has one.
func TestAConfirmationIsSentAgain(t *testing.T) {
	a := withAcme(t)
	visitor := a.browser(t)
	visitor.want(200, visitor.post("/api/v1/auth/register", object{
		"firstName": "Nia", "lastName": "Park", "email": "nia@example.com", "password": password, "acceptTerms": true,
	}))
	first := tokenIn(t, a.only(t))
	refusedWith(t, visitor.post("/api/v1/auth/verification/resend", object{"email": "no address"}), 422, "email", "")
	visitor.want(204, visitor.post("/api/v1/auth/verification/resend", object{"email": "stranger@example.com"}))
	visitor.want(204, visitor.post("/api/v1/auth/verification/resend", object{"email": "member@example.com"}))
	if got := a.sent(t); len(got) != 0 {
		t.Fatalf("sent to those not waiting: %+v", got)
	}
	visitor.want(204, visitor.post("/api/v1/auth/verification/resend", object{"email": "NIA@example.com"}))
	second := tokenIn(t, a.only(t))
	if second == first {
		t.Error("the same link again")
	}
	visitor.want(410, visitor.post("/api/v1/auth/email/check", object{"token": first}))

	// An administrator may send it too, only while the account waits.
	admin := a.signedInAs(t, "admin@example.com")
	admin.want(204, admin.post(userAt(a.user(t, "nia@example.com"), "/confirmation"), nil))
	third := tokenIn(t, a.only(t))
	visitor.want(410, visitor.post("/api/v1/auth/email/check", object{"token": second}))
	visitor.want(200, visitor.post("/api/v1/auth/email/verify", object{"token": third, "password": password}))
	refusedWith(t, admin.post(userAt(a.user(t, "nia@example.com"), "/confirmation"), nil), 409, "", "not waiting to be confirmed")
}

func TestRegistrationSaysWhatIsWrong(t *testing.T) {
	a := withAcme(t)
	visitor := a.browser(t)
	long := ""
	for range 90 {
		long += "x"
	}
	r := visitor.post("/api/v1/auth/register", object{
		"firstName": long, "email": "nia@example.com", "password": password, "acceptTerms": true, "country": "Nowhere",
	})
	if r.status != 422 || r.body.Error.Fields["firstName"] == "" || r.body.Error.Fields["country"] == "" {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

func TestAdministratorsTeamChangesAreRefusedWhereTheyMakeNoSense(t *testing.T) {
	a := withAcme(t)
	admin := a.signedInAs(t, "admin@example.com")
	own := a.id(t, `SELECT id FROM teams WHERE owner_user_id = $1 AND is_personal`, a.user(t, "member@example.com"))
	personal := adminTeams + "/" + own.String()
	team := adminTeams + "/" + a.team.String()
	member := a.role(t, "member")
	refusedWith(t, admin.post(personal+"/archive", nil), 409, "", "personal team")
	refusedWith(t, admin.post(personal+"/members", object{"email": "owner@example.com", "roleId": member}), 409, "", "")
	refusedWith(t, admin.post(personal+"/owner", object{"memberId": member}), 409, "", "personal team")
	refusedWith(t, admin.post(team+"/members", object{"email": "no address", "roleId": member}), 422, "email", "")
	refusedWith(t, admin.post(team+"/members", object{"email": "superadmin@example.com", "roleId": a.role(t, "user")}), 422, "roleId", "")
	refusedWith(t, admin.post(team+"/owner", object{"memberId": a.team}), 422, "memberId", "")
	admin.want(404, admin.change(http.MethodDelete, team+"/members/"+a.team.String(), nil))
	admin.want(200, admin.post(team+"/archive", nil))
	admin.want(200, admin.post(team+"/archive", nil)) // again changes nothing
	refusedWith(t, admin.post(team+"/members", object{"email": "superadmin@example.com", "roleId": member}), 409, "", "archived")
	admin.want(200, admin.post(team+"/restore", nil))
}
