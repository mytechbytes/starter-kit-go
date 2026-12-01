package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

type enrolled struct {
	secret string
	codes  []string
	// first is the code that switched it on.
	first string
}

// turnOn switches two-step verification on for the signed-in browser.
func (b *browser) turnOn() enrolled {
	b.t.Helper()
	var setup struct{ Secret, URL, QR string }
	b.want(200, b.post("/api/v1/security/mfa/setup", object{"currentPassword": password})).into(b.t, &setup)
	if !strings.HasPrefix(setup.URL, "otpauth://totp/") || !strings.HasPrefix(setup.QR, "data:image/png;base64,") || len(setup.Secret) < 32 {
		b.t.Fatalf("%+v", setup)
	}
	var done struct{ RecoveryCodes []string }
	first := appCode(b.t, setup.Secret, 0)
	b.want(200, b.post("/api/v1/security/mfa/enable", object{"code": first})).into(b.t, &done)
	return enrolled{secret: setup.Secret, codes: done.RecoveryCodes, first: first}
}

// appCode is what an authenticator shows, steps of 30 seconds from now.
func appCode(t *testing.T, secret string, steps int) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now().Add(time.Duration(steps)*30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// later stands for time passing: codes of steps already used may be used again.
func (s site) later(t *testing.T) {
	t.Helper()
	s.exec(t, `UPDATE user_security_settings SET totp_last_step = 0`)
}

func TestTwoStepVerification(t *testing.T) {
	s := serve(t, seeded(t))
	b, other := s.signedInAs(t, "member@example.com"), s.signedInAs(t, "member@example.com")

	b.want(422, b.post("/api/v1/security/mfa/setup", object{"currentPassword": "wrong"}))
	b.want(410, b.post("/api/v1/security/mfa/enable", object{"code": "123456"}))
	b.want(200, b.post("/api/v1/security/mfa/setup", object{"currentPassword": password}))
	b.want(422, b.post("/api/v1/security/mfa/enable", object{"code": "000000x"}))
	if b.overview().TwoStep.Enabled {
		t.Fatal("on before a code proved the app")
	}
	on := b.turnOn()
	if len(on.codes) != 10 {
		t.Fatalf("codes = %v", on.codes)
	}
	if o := b.overview(); !o.TwoStep.Enabled || o.TwoStep.RecoveryCodesLeft != 10 {
		t.Errorf("%+v", o)
	}
	if !b.signedIn() || other.signedIn() {
		t.Error("the other devices should be signed out")
	}
	if m := s.only(t); !strings.Contains(m.Subject, "Two-step verification is on") {
		t.Errorf("%+v", m)
	}
	b.want(409, b.post("/api/v1/security/mfa/setup", object{"currentPassword": password}))
	if n := s.count(t, `SELECT count(*) FROM user_security_settings WHERE position(convert_to($1, 'UTF8') in totp_secret_encrypted) > 0`, on.secret); n != 0 {
		t.Error("the secret is stored readable")
	}

	// The password alone no longer signs in.
	next := s.browser(t)
	r := next.want(200, next.signIn("member@example.com", password))
	if r.body.Status != "mfa_required" || r.body.Session != nil || r.cookie("access_token") != nil || r.cookie("refresh_token") != nil || next.signedIn() {
		t.Fatalf("%s %v", r.raw, r.cookies)
	}
	next.want(200, next.get("/api/v1/auth/mfa"))
	s.browser(t).want(410, s.browser(t).get("/api/v1/auth/mfa"))
	if r := next.want(422, next.post("/api/v1/auth/mfa/verify", object{"code": "000000"})); r.body.Error.Code != "invalid_code" {
		t.Errorf("%s", r.raw)
	}
	// The code that switched it on cannot be used again.
	next.want(422, next.post("/api/v1/auth/mfa/verify", object{"code": on.first}))
	code := appCode(t, on.secret, 1)
	r = next.want(200, next.post("/api/v1/auth/mfa/verify", object{"code": code}))
	if r.body.Status != "signed_in" || !next.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	next.want(410, next.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 1)}))
	if n := s.count(t, `SELECT count(*) FROM user_sessions WHERE mfa_verified_at IS NOT NULL`); n != 1 {
		t.Errorf("sessions that passed the second step = %d", n)
	}

	// Nor can a code that has signed someone in.
	replay := s.browser(t)
	replay.want(200, replay.signIn("member@example.com", password))
	replay.want(422, replay.post("/api/v1/auth/mfa/verify", object{"code": code}))

	// A recovery code, typed carelessly, works once.
	typed := strings.ToUpper(strings.ReplaceAll(on.codes[0], "-", " "))
	replay.want(200, replay.post("/api/v1/auth/mfa/verify", object{"code": typed}))
	spent := s.browser(t)
	spent.want(200, spent.signIn("member@example.com", password))
	spent.want(422, spent.post("/api/v1/auth/mfa/verify", object{"code": on.codes[0]}))
	if o := replay.overview(); o.TwoStep.RecoveryCodesLeft != 9 {
		t.Errorf("%+v", o)
	}

	// Making new ones needs the password and a code, and ends the old ones.
	s.later(t)
	replay.want(422, replay.post("/api/v1/security/mfa/recovery-codes", object{"currentPassword": password, "code": "000000"}))
	var fresh struct{ RecoveryCodes []string }
	replay.want(200, replay.post("/api/v1/security/mfa/recovery-codes", object{"currentPassword": password, "code": on.codes[1]})).into(t, &fresh)
	spent.want(422, spent.post("/api/v1/auth/mfa/verify", object{"code": on.codes[2]}))
	spent.want(200, spent.post("/api/v1/auth/mfa/verify", object{"code": fresh.RecoveryCodes[0]}))

	// Resetting the password does not remove the second step.
	next.want(204, next.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	s.sent(t)
	replay.want(422, replay.post("/api/v1/security/mfa/disable", object{"currentPassword": "wrong", "code": appCode(t, on.secret, 0)}))
	replay.want(422, replay.post("/api/v1/security/mfa/disable", object{"currentPassword": password, "code": "000000"}))
	replay.want(204, replay.post("/api/v1/security/mfa/disable", object{"currentPassword": password, "code": appCode(t, on.secret, 0)}))
	plain := s.browser(t)
	if r := plain.want(200, plain.signIn("member@example.com", password)); r.body.Status != "signed_in" {
		t.Errorf("%s", r.raw)
	}
}

func TestSecondStepCannotBeGuessed(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	on := b.turnOn()

	guesser := s.browser(t)
	guesser.want(200, guesser.signIn("member@example.com", password))
	for range 5 {
		guesser.want(422, guesser.post("/api/v1/auth/mfa/verify", object{"code": "000000"}))
	}
	// This sign-in is spent, even for the right code.
	guesser.want(410, guesser.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 1)}))
	// Starting again does not give endless tries.
	guesser.want(200, guesser.signIn("member@example.com", password))
	for range 4 {
		guesser.want(422, guesser.post("/api/v1/auth/mfa/verify", object{"code": "000000"}))
	}
	guesser.want(429, guesser.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 1)}))
	if n := s.count(t, `SELECT count(*) FROM login_history WHERE failure_reason = 'wrong_second_step'`); n != 9 {
		t.Errorf("failed second steps recorded = %d", n)
	}
}

func TestEveryWayInAsksForTheSecondStep(t *testing.T) {
	provider := newStandIn(t)
	s := serve(t, seeded(t), provider.connect)
	b := s.signedInAs(t, "member@example.com")
	b.want(200, b.post("/api/v1/profile/phone/code", object{"phone": number, "currentPassword": password}))
	b.want(204, b.post("/api/v1/profile/phone/verify", object{"phone": number, "code": sixDigits.FindString(s.only(t).Text)}))
	on := b.turnOn()
	s.sent(t) // the notices of both changes

	byCode := s.browser(t)
	if r := byCode.want(200, byCode.post("/api/v1/auth/otp/verify", object{"phone": number, "code": byCode.code(number)})); r.body.Status != "mfa_required" || byCode.signedIn() {
		t.Errorf("by mobile: %s", r.raw)
	}

	// A provider waiting to be connected is connected only after the second step.
	provider.is(person("g-40", "member@example.com", true))
	linking := s.browser(t)
	linking.through("google", "")
	linking.want(200, linking.post("/api/v1/auth/login", object{"email": "member@example.com", "password": password, "link": true}))
	if n := s.count(t, `SELECT count(*) FROM user_identities`); n != 0 {
		t.Fatal("connected on the first step alone")
	}
	linking.want(200, linking.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 1)}))
	if n := s.count(t, `SELECT count(*) FROM user_identities`); n != 1 {
		t.Fatal("not connected after the second step")
	}

	social := s.browser(t)
	location, r := social.through("google", "?next=%2Fprofile")
	if location != "/two-factor?next=%2Fprofile" || r.cookie("access_token") != nil || r.cookie("mfa_token") == nil || social.signedIn() {
		t.Fatalf("by provider: %s %v", location, r.cookies)
	}
	s.later(t)
	social.want(200, social.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 0)}))

	// An account suspended between the steps goes no further.
	between := s.browser(t)
	between.want(200, between.signIn("member@example.com", password))
	s.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'member@example.com'`)
	s.later(t)
	between.want(403, between.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, on.secret, 0)}))
}
