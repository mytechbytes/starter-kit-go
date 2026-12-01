package app_test

import (
	"context"
	"strings"
	"testing"

	"starterkit/internal/platform/config"
)

const number = "+919876543210"

// again forgets that a code was just sent, standing for the wait.
func (s site) again(t *testing.T) {
	t.Helper()
	keys, err := s.infra.Redis.Keys(context.Background(), "limit:otp_cooldown:*").Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) > 0 {
		if err := s.infra.Redis.Del(context.Background(), keys...).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

// code asks for a code and reads it from the text message.
func (b *browser) code(phone string) string {
	b.t.Helper()
	b.site.again(b.t)
	b.want(200, b.post("/api/v1/auth/otp/request", object{"phone": phone}))
	m := b.site.only(b.t)
	found := sixDigits.FindString(m.Text)
	if m.To != number || found == "" {
		b.t.Fatalf("message %+v", m)
	}
	return found
}

func not(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestJoinAndSignInByMobileNumber(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	r := b.want(200, b.post("/api/v1/auth/otp/request", object{"phone": "98765 43210", "country": "IN"}))
	if r.body.Phone != number || strings.Contains(r.raw, sixDigits.FindString(s.only(t).Text)) {
		t.Fatalf("%s", r.raw)
	}
	wait := b.want(429, b.post("/api/v1/auth/otp/request", object{"phone": number}))
	if wait.header.Get("Retry-After") == "" {
		t.Error("no word of how long to wait")
	}

	code := b.code(number)
	if r := b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": not(code)})); r.body.Error.Code != "invalid_code" || !strings.Contains(r.body.Error.Message, "4 tries left") {
		t.Errorf("%s", r.raw)
	}
	r = b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	if r.body.Status != "registration_required" || r.body.Session != nil || b.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code})) // used

	pending := b.want(200, b.get("/api/v1/auth/registration"))
	if pending.body.Method != "otp" || pending.body.Phone != number {
		t.Errorf("%s", pending.raw)
	}
	s.browser(t).want(410, s.browser(t).get("/api/v1/auth/registration")) // another browser has nothing waiting
	if r := b.want(422, b.post("/api/v1/auth/registration", object{"firstName": "Ravi"})); r.body.Error.Fields["acceptTerms"] == "" {
		t.Errorf("%s", r.raw)
	}
	r = b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Ravi", "email": "ravi@example.com", "acceptTerms": true}))
	if r.body.Status != "signed_in" || r.body.Session.User.Email != nil || !b.signedIn() {
		t.Fatalf("an address nobody has proved must not be on the account: %s", r.raw)
	}
	b.want(410, b.post("/api/v1/auth/registration", object{"firstName": "Ravi", "acceptTerms": true}))

	link := tokenIn(t, s.only(t))
	s.browser(t).want(401, s.browser(t).post("/api/v1/auth/email/verify", object{"token": link}))
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": link}))
	if n := s.count(t, `SELECT count(*) FROM users WHERE phone = $1 AND email = 'ravi@example.com' AND email_verified_at IS NOT NULL AND phone_verified_at IS NOT NULL`, number); n != 1 {
		t.Error("the address was not attached")
	}

	// The next time, the number signs in.
	later := s.browser(t)
	code = later.code(number)
	r = later.want(200, later.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code, "remember": true}))
	if r.body.Status != "signed_in" || r.body.Session.User.Name != "Ravi" || r.cookie("refresh_token").MaxAge == 0 {
		t.Fatalf("%s", r.raw)
	}

	s.exec(t, `UPDATE users SET status = 'deactivated' WHERE phone = $1`, number)
	code = later.code(number)
	if r := later.want(403, later.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code})); r.body.Error.Code != "account_disabled" {
		t.Errorf("%s", r.raw)
	}
	if n := s.count(t, `SELECT count(*) FROM otp_verifications WHERE status = 'verified'`); n != 3 {
		t.Errorf("verified codes recorded = %d", n)
	}
}

func TestCodesRunOut(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	code := b.code(number)
	for range 4 {
		b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": not(code)}))
	}
	if r := b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": not(code)})); !strings.Contains(r.body.Error.Message, "Too many") {
		t.Errorf("%s", r.raw)
	}
	b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code})) // even the right one now
	if n := s.count(t, `SELECT count(*) FROM otp_verifications WHERE status = 'locked' AND attempts = 5`); n != 1 {
		t.Error("the record does not show the code was spent")
	}

	// A newer code replaces the older.
	older := b.code(number)
	newer := b.code(number)
	if older != newer {
		b.want(422, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": older}))
	}
	b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": newer}))

	// It expires.
	code = b.code(number)
	keys, err := s.infra.Redis.Keys(context.Background(), "otp:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("keys %v %v", keys, err)
	}
	ttl := s.infra.Redis.TTL(context.Background(), keys[0]).Val()
	if ttl <= 4*60*1e9 || ttl > 5*60*1e9 || strings.Contains(keys[0], "9876543210") {
		t.Errorf("key %s lasts %s", keys[0], ttl)
	}
	if stored := s.infra.Redis.HGet(context.Background(), keys[0], "hash").Val(); stored == "" || strings.Contains(stored, code) {
		t.Errorf("stored %q", stored)
	}

	// Five an hour for one number, however patient.
	b.want(200, func() reply {
		s.again(t)
		return b.post("/api/v1/auth/otp/request", object{"phone": number})
	}())
	s.again(t)
	b.want(429, b.post("/api/v1/auth/otp/request", object{"phone": number}))
}

func TestAnotherPersonsAddressIsNotTaken(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	code := b.code(number)
	b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Ravi", "email": "owner@example.com", "acceptTerms": true}))
	m := s.only(t)
	if m.To != "owner@example.com" || tokenInLink.MatchString(m.Text) {
		t.Errorf("the owner is told, and given nothing that attaches: %+v", m)
	}
	owner := s.browser(t)
	owner.want(200, owner.signIn("owner@example.com", password))
}

func TestMobileSignInCanBeOffOrLimited(t *testing.T) {
	off := serve(t, seeded(t), func(w *world, _ string) { w.infra.Config.SMS = config.SMS{} })
	b := off.browser(t)
	if r := b.want(200, b.get("/api/v1/auth/config")); !strings.Contains(r.raw, `"mobile":null`) {
		t.Errorf("%s", r.raw)
	}
	b.want(404, b.post("/api/v1/auth/otp/request", object{"phone": number}))
	b.want(404, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": "123456"}))

	limited := serve(t, seeded(t), func(w *world, _ string) {
		w.infra.Config.SMS = config.SMS{Provider: "mailpit", DefaultCountry: "IN", AllowedCountries: []string{"IN"}}
	})
	b = limited.browser(t)
	if r := b.want(422, b.post("/api/v1/auth/otp/request", object{"phone": "+447400123456"})); r.body.Error.Fields["phone"] == "" {
		t.Errorf("%s", r.raw)
	}
	limited.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	code := b.code(number)
	if r := b.want(403, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code})); r.body.Error.Code != "registration_closed" {
		t.Errorf("%s", r.raw)
	}
}
