package app_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func registration(email, pass string) object {
	return object{"firstName": "Nia", "lastName": "Park", "email": email, "password": pass, "acceptTerms": true}
}

func TestRegisterConfirmAndSignIn(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)

	if r := b.want(200, b.post("/api/v1/auth/register", registration("nia@example.com", "a good password"))); r.body.Status != "verification_required" || r.cookie("access_token") != nil {
		t.Fatalf("%s", r.raw)
	}
	var stored []byte
	if err := s.db.Pool.QueryRow(context.Background(), `SELECT content_encrypted FROM notification_deliveries`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	message := s.only(t)
	token := tokenIn(t, message)
	if message.To != "nia@example.com" || !strings.Contains(message.Text, s.url+"/verify-email#token=") {
		t.Fatalf("message %+v", message)
	}
	if strings.Contains(string(stored), token) {
		t.Error("the link was stored readable")
	}
	if n := s.count(t, `SELECT count(*) FROM notification_deliveries WHERE status = 'sent' AND content_encrypted IS NULL`); n != 1 {
		t.Error("the content of a sent message was kept")
	}
	if n := s.count(t, `SELECT count(*) FROM email_verifications WHERE token_hash = convert_to($1, 'UTF8')`, token); n != 0 {
		t.Error("the token was stored as it is")
	}

	// Not yet usable. Only someone who knows the password learns why.
	if r := b.signIn("nia@example.com", "a good password"); r.status != 403 || r.body.Error.Code != "email_unverified" {
		t.Errorf("%d %s", r.status, r.raw)
	}
	if r := b.signIn("nia@example.com", "wrong password"); r.status != 401 || r.body.Error.Code != "invalid_credentials" {
		t.Errorf("%d %s", r.status, r.raw)
	}

	if r := b.want(200, b.post("/api/v1/auth/email/check", object{"token": token})); r.body.Email != "nia@example.com" || r.body.Purpose != "register" {
		t.Errorf("%s", r.raw)
	}
	// The link alone is not enough.
	if r := b.want(422, b.post("/api/v1/auth/email/verify", object{"token": token, "password": "someone else's"})); r.body.Error.Fields["password"] == "" {
		t.Errorf("%s", r.raw)
	}
	r := b.want(200, b.post("/api/v1/auth/email/verify", object{"token": token, "password": "a good password"}))
	if r.body.Status != "signed_in" || r.body.Session == nil || r.body.Session.User.Name != "Nia Park" || r.body.Session.User.Status != "active" {
		t.Fatalf("%s", r.raw)
	}
	for _, name := range []string{"access_token", "refresh_token"} {
		c := r.cookie(name)
		if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 0 {
			t.Errorf("%s = %+v, want an HttpOnly, SameSite=Lax cookie for this browser session", name, c)
		}
	}
	if r.cookie("refresh_token").Path != "/api/v1/auth" || strings.Contains(r.raw, r.cookie("access_token").Value) {
		t.Error("tokens reach further than their cookies")
	}
	if !b.signedIn() {
		t.Fatal("not signed in")
	}
	if teams := r.body.Session.Teams; len(teams) != 1 || !teams[0].IsPersonal || teams[0].RoleName != "Team Owner" {
		t.Errorf("teams = %+v", teams)
	}
	id := s.user(t, "nia@example.com")
	if n := s.count(t, `SELECT count(*) FROM consents WHERE user_id = $1`, id); n != 2 {
		t.Errorf("consents = %d", n)
	}
	if n := s.count(t, `SELECT count(*) FROM users WHERE id = $1 AND email_verified_at IS NOT NULL`, id); n != 1 {
		t.Error("the address is not marked confirmed")
	}
	b.want(410, b.post("/api/v1/auth/email/verify", object{"token": token, "password": "a good password"}))

	profile := b.want(200, b.get("/api/v1/profile"))
	activity := b.want(200, b.get("/api/v1/profile/activity"))
	if !strings.Contains(profile.raw, `"name":"Nia Park"`) || !strings.Contains(activity.raw, `"action":"signed in"`) {
		t.Errorf("%s\n%s", profile.raw, activity.raw)
	}
}

func TestRegistrationDoesNotTellWhoHasAnAccount(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	fresh := b.want(200, b.post("/api/v1/auth/register", registration("fresh@example.com", "a good password")))
	s.sent(t)
	taken := b.want(200, b.post("/api/v1/auth/register", registration("OWNER@example.com", "a good password")))
	if fresh.raw != taken.raw {
		t.Errorf("answers differ:\n%s%s", fresh.raw, taken.raw)
	}
	message := s.only(t)
	if message.To != "owner@example.com" || !strings.Contains(message.Subject, "already have an account") || tokenInLink.MatchString(message.Text) {
		t.Errorf("the owner is told, without a link that does anything: %+v", message)
	}
	// Nothing of the existing account changed.
	b.want(200, b.signIn("owner@example.com", password))
}

// Someone registers another person's address, hoping that person confirms an account whose password they know.
func TestAccountCannotBePreparedForSomeoneElse(t *testing.T) {
	t.Run("the owner registers afterwards", func(t *testing.T) {
		s := serve(t, seeded(t))
		attacker, owner := s.browser(t), s.browser(t)
		attacker.want(200, attacker.post("/api/v1/auth/register", registration("v@example.com", "attacker password")))
		old := tokenIn(t, s.only(t))
		owner.want(200, owner.post("/api/v1/auth/register", registration("v@example.com", "owner password")))
		newest := tokenIn(t, s.only(t))
		owner.want(410, owner.post("/api/v1/auth/email/verify", object{"token": old, "password": "attacker password"}))
		owner.want(200, owner.post("/api/v1/auth/email/verify", object{"token": newest, "password": "owner password"}))
		attacker.want(401, attacker.signIn("v@example.com", "attacker password"))
	})
	t.Run("the attacker registers last", func(t *testing.T) {
		s := serve(t, seeded(t))
		attacker, owner := s.browser(t), s.browser(t)
		owner.want(200, owner.post("/api/v1/auth/register", registration("v@example.com", "owner password")))
		s.sent(t)
		attacker.want(200, attacker.post("/api/v1/auth/register", registration("v@example.com", "attacker password")))
		link := tokenIn(t, s.only(t))
		// The owner does not know the attacker's password, so cannot be led into confirming it...
		owner.want(422, owner.post("/api/v1/auth/email/verify", object{"token": link, "password": "owner password"}))
		// ...and takes the account by showing the address is theirs.
		owner.want(204, owner.post("/api/v1/auth/password/forgot", object{"email": "v@example.com"}))
		reset := tokenIn(t, s.only(t))
		owner.want(204, owner.post("/api/v1/auth/password/reset", object{"token": reset, "password": "a new owner password"}))
		attacker.want(401, attacker.signIn("v@example.com", "attacker password"))
		owner.want(200, owner.signIn("v@example.com", "a new owner password"))
		attacker.want(410, attacker.post("/api/v1/auth/email/verify", object{"token": link, "password": "attacker password"}))
	})
	t.Run("a flood of registrations leaves the newest link working", func(t *testing.T) {
		s := serve(t, seeded(t))
		b := s.browser(t)
		var last string
		for i, pass := range []string{"first password", "second password", "third password", "fourth password", "fifth password"} {
			b.want(200, b.post("/api/v1/auth/register", registration("v@example.com", pass)))
			sent := s.sent(t)
			if (i < 3) != (len(sent) == 1) {
				t.Fatalf("registration %d sent %d messages", i+1, len(sent))
			}
			if len(sent) == 1 {
				last = tokenIn(t, sent[0])
			}
		}
		b.want(200, b.post("/api/v1/auth/email/verify", object{"token": last, "password": "third password"}))
		// The password link has its own allowance.
		b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "v@example.com"}))
		s.only(t)
	})
}

func TestRegistrationRules(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	r := b.want(422, b.post("/api/v1/auth/register", object{"firstName": " ", "email": "no", "password": "short"}))
	for _, field := range []string{"firstName", "email", "password", "acceptTerms"} {
		if r.body.Error.Fields[field] == "" {
			t.Errorf("nothing said about %s: %s", field, r.raw)
		}
	}
	b.want(400, b.post("/api/v1/auth/register", object{"firstName": "A", "email": "a@example.com", "password": "a good password", "acceptTerms": true, "roleId": "x"}))

	s.exec(t, `UPDATE system_settings SET value = '["lastName","company","country"]' WHERE key = 'registration_required_fields'`)
	r = b.want(422, b.post("/api/v1/auth/register", object{"firstName": "A", "email": "a@example.com", "password": "a good password", "acceptTerms": true}))
	if len(r.body.Error.Fields) != 3 {
		t.Errorf("fields = %v", r.body.Error.Fields)
	}
	b.want(200, b.post("/api/v1/auth/register", object{"firstName": "A", "lastName": "B", "company": "C", "country": "in",
		"email": "a@example.com", "password": "a good password", "acceptTerms": true}))
	if n := s.count(t, `SELECT count(*) FROM user_profiles WHERE company = 'C' AND country = 'IN'`); n != 1 {
		t.Error("the profile was not saved")
	}

	s.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	if r := b.want(403, b.post("/api/v1/auth/register", registration("b@example.com", "a good password"))); r.body.Error.Code != "registration_closed" {
		t.Errorf("%s", r.raw)
	}
}

func TestWithoutConfirmationRegistrationSignsIn(t *testing.T) {
	s := serve(t, seeded(t))
	s.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'require_email_verification'`)
	b := s.browser(t)
	r := b.want(200, b.post("/api/v1/auth/register", registration("nia@example.com", "a good password")))
	if r.body.Status != "signed_in" || !b.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	// The address is confirmed later, by someone signed in to the account.
	token := tokenIn(t, s.only(t))
	stranger := s.browser(t)
	stranger.want(401, stranger.post("/api/v1/auth/email/verify", object{"token": token}))
	other := s.browser(t)
	other.want(200, other.signIn("owner@example.com", password))
	other.want(403, other.post("/api/v1/auth/email/verify", object{"token": token}))
	if r := b.want(200, b.post("/api/v1/auth/email/verify", object{"token": token})); r.body.Status != "verified" {
		t.Errorf("%s", r.raw)
	}
	if r := b.want(409, s.browser(t).post("/api/v1/auth/register", registration("nia@example.com", "another password"))); r.body.Error.Fields["email"] == "" {
		t.Errorf("%s", r.raw)
	}
}

func TestSignInAndLocking(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)

	unknown := b.want(401, b.signIn("nobody@example.com", "wrong"))
	known := b.want(401, b.signIn("member@example.com", "wrong"))
	if unknown.raw != known.raw {
		t.Errorf("answers differ: %s %s", unknown.raw, known.raw)
	}
	r := b.want(200, b.post("/api/v1/auth/login", object{"email": "  Member@Example.com ", "password": password, "remember": true}))
	if c := r.cookie("refresh_token"); c.MaxAge < 29*24*3600 {
		t.Errorf("a remembered sign-in lasts %d seconds", c.MaxAge)
	}

	// Five wrong guesses from one place lock it, for an address with an account and without.
	for _, email := range []string{"owner@example.com", "ghost@example.com"} {
		guesser := s.browser(t)
		guesser.ip = "203.0.113.5"
		for range 5 {
			guesser.want(401, guesser.signIn(email, "wrong"))
		}
		locked := guesser.want(429, guesser.signIn(email, password))
		if locked.body.Error.Code != "rate_limited" || locked.header.Get("Retry-After") == "" {
			t.Errorf("%s: %s", email, locked.raw)
		}
	}
	// The owner, elsewhere, is not locked out by that.
	b.want(200, b.signIn("owner@example.com", password))

	// Guessing from many places stops too.
	for i := range 30 {
		g := s.browser(t)
		g.ip = "203.0.113." + string(rune('1'+i%9)) + string(rune('0'+i/9))
		g.want(401, g.signIn("teamadmin@example.com", "wrong"))
	}
	b.want(429, b.signIn("teamadmin@example.com", password))

	s.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'outsider@example.com'`)
	b.want(401, b.signIn("outsider@example.com", "wrong"))
	if r := b.want(403, b.signIn("outsider@example.com", password)); r.body.Error.Code != "account_disabled" || r.cookie("access_token") != nil {
		t.Errorf("%s", r.raw)
	}

	if n := s.count(t, `SELECT count(*) FROM login_history WHERE success AND method = 'password'`); n != 2 {
		t.Errorf("successful sign-ins recorded = %d", n)
	}
	if n := s.count(t, `SELECT count(*) FROM login_history WHERE failure_reason = 'wrong_credentials' AND user_id IS NULL`); n == 0 {
		t.Error("attempts on unknown addresses are not recorded")
	}
	if n := s.count(t, `SELECT count(*) FROM login_history WHERE convert_from(identifier_hash, 'LATIN1') LIKE '%example%'`); n != 0 {
		t.Error("typed addresses are kept readable")
	}
}

// refreshWith uses one particular refresh token, as another tab, or a thief, would.
func refreshWith(s site, t *testing.T, token string) reply {
	other := s.browser(t)
	other.put("/api/v1/auth", "refresh_token", token)
	return other.post("/api/v1/auth/refresh", nil)
}

func TestRefreshRotation(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	b.want(200, b.signIn("member@example.com", password))
	first := b.held("/api/v1/auth", "refresh_token")
	b.want(204, b.post("/api/v1/auth/refresh", nil))
	second := b.held("/api/v1/auth", "refresh_token")
	if first == second || second == "" {
		t.Fatal("the token was not replaced")
	}

	// Another tab, a moment later, with the old one: it gets access but no third token.
	late := refreshWith(s, t, first)
	if late.status != 204 || late.cookie("access_token") == nil || late.cookie("refresh_token") != nil {
		t.Fatalf("%d %v", late.status, late.cookies)
	}

	// The old one used well afterwards means somebody has a copy.
	s.exec(t, `UPDATE refresh_tokens SET used_at = now() - interval '1 minute' WHERE used_at IS NOT NULL`)
	stolen := refreshWith(s, t, first)
	if stolen.status != 401 {
		t.Fatalf("status = %d", stolen.status)
	}
	if b.signedIn() {
		t.Error("the session's access token still works")
	}
	b.want(401, b.post("/api/v1/auth/refresh", nil))
	if n := s.count(t, `SELECT count(*) FROM user_sessions WHERE revoke_reason = 'token_reuse'`); n != 1 {
		t.Error("the session was not ended")
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'session.reuse_detected'`); n != 1 {
		t.Error("nothing was recorded")
	}
	b.want(401, refreshWith(s, t, "made-up"))
}

func TestRefreshesAtOnce(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	b.want(200, b.signIn("member@example.com", password))
	token := b.held("/api/v1/auth", "refresh_token")
	statuses := make([]int, 8)
	var wait sync.WaitGroup
	for i := range statuses {
		wait.Go(func() { statuses[i] = refreshWith(s, t, token).status })
	}
	wait.Wait()
	for _, status := range statuses {
		if status != 204 {
			t.Fatalf("statuses = %v", statuses)
		}
	}
	if n := s.count(t, `SELECT count(*) FROM refresh_tokens`); n != 2 {
		t.Errorf("tokens = %d, want the first and one replacement", n)
	}
}

func TestSessionsEnd(t *testing.T) {
	cases := []struct {
		name, change string
		remember     bool
		ends         bool
	}{
		{"left idle", `UPDATE user_sessions SET last_active_at = now() - interval '2 hours'`, false, true},
		{"left idle but remembered", `UPDATE user_sessions SET last_active_at = now() - interval '2 hours'`, true, false},
		{"idle within the time allowed", `UPDATE user_sessions SET last_active_at = now() - interval '59 minutes'`, false, false},
		{"past its end", `UPDATE user_sessions SET expires_at = now() - interval '1 second'`, true, true},
		{"account suspended", `UPDATE users SET status = 'suspended' WHERE email = 'member@example.com'`, true, true},
		{"account deleted", `UPDATE users SET deleted_at = now() WHERE email = 'member@example.com'`, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := serve(t, seeded(t))
			b := s.browser(t)
			b.want(200, b.post("/api/v1/auth/login", object{"email": "member@example.com", "password": password, "remember": c.remember}))
			s.exec(t, c.change)
			want := 204
			if c.ends {
				want = 401
			}
			b.want(want, b.post("/api/v1/auth/refresh", nil))
		})
	}
}

func TestSignOut(t *testing.T) {
	s := serve(t, seeded(t))
	laptop, phone, other := s.browser(t), s.browser(t), s.browser(t)
	for _, b := range []*browser{laptop, phone} {
		b.want(200, b.signIn("member@example.com", password))
	}
	other.want(200, other.signIn("owner@example.com", password))

	access := laptop.held("/api/v1/auth", "access_token")
	laptop.want(204, laptop.post("/api/v1/auth/logout", nil))
	if laptop.held("/api/v1/auth", "access_token") != "" || laptop.signedIn() {
		t.Error("still signed in")
	}
	// A copy of the token taken before is worthless at once.
	copy := s.browser(t)
	copy.put("/api", "access_token", access)
	copy.want(401, copy.get("/api/v1/auth/me"))
	if !phone.signedIn() {
		t.Error("signing out of one device ended another")
	}
	laptop.want(204, laptop.post("/api/v1/auth/logout", nil)) // again, with nothing

	// Signing out once the access token has gone still ends the session.
	third := s.browser(t)
	third.want(200, third.signIn("member@example.com", password))
	refresh := third.held("/api/v1/auth", "refresh_token")
	third.put("/api", "access_token", "expired")
	third.want(204, third.post("/api/v1/auth/logout", nil))
	third.want(401, refreshWith(s, t, refresh))

	s.browser(t).want(401, s.browser(t).post("/api/v1/auth/logout-all", nil))
	laptop.want(200, laptop.signIn("member@example.com", password))
	laptop.want(204, laptop.post("/api/v1/auth/logout-all", nil))
	if phone.signedIn() || laptop.signedIn() {
		t.Error("a device is still signed in")
	}
	if !other.signedIn() {
		t.Error("someone else was signed out")
	}
}

func TestForgottenPassword(t *testing.T) {
	s := serve(t, seeded(t))
	b, device := s.browser(t), s.browser(t)
	device.want(200, device.signIn("member@example.com", password))

	nobody := b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "nobody@example.com"}))
	if sent := s.sent(t); len(sent) != 0 {
		t.Errorf("sent to a stranger: %+v", sent)
	}
	somebody := b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "MEMBER@example.com"}))
	if nobody.raw != somebody.raw {
		t.Error("answers differ")
	}
	first := tokenIn(t, s.only(t))
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	second := tokenIn(t, s.only(t))
	b.want(410, b.post("/api/v1/auth/password/check", object{"token": first}))
	if r := b.want(200, b.post("/api/v1/auth/password/check", object{"token": second})); r.body.Email != "member@example.com" {
		t.Errorf("%s", r.raw)
	}
	b.want(422, b.post("/api/v1/auth/password/reset", object{"token": second, "password": "short"}))

	// Locked by guessing, the owner can still get back in this way.
	for range 5 {
		b.signIn("member@example.com", "wrong")
	}
	b.want(429, b.signIn("member@example.com", password))
	b.want(204, b.post("/api/v1/auth/password/reset", object{"token": second, "password": "the new password"}))
	if device.signedIn() {
		t.Error("a device signed in with the old password still is")
	}
	device.want(401, device.post("/api/v1/auth/refresh", nil))
	b.want(401, b.signIn("member@example.com", password))
	b.want(200, b.signIn("member@example.com", "the new password"))
	if m := s.only(t); !strings.Contains(m.Subject, "password was changed") {
		t.Errorf("%+v", m)
	}
	b.want(410, b.post("/api/v1/auth/password/reset", object{"token": second, "password": "yet another one"}))

	// A fourth request within the hour sends nothing, and says the same.
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	if sent := s.sent(t); len(sent) != 1 {
		t.Errorf("%d messages, want only the third", len(sent))
	}

	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "owner@example.com"}))
	expired := tokenIn(t, s.only(t))
	s.exec(t, `UPDATE password_resets SET expires_at = now() - interval '1 second'`)
	b.want(410, b.post("/api/v1/auth/password/check", object{"token": expired}))

	s.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'outsider@example.com'`)
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "outsider@example.com"}))
	if sent := s.sent(t); len(sent) != 0 {
		t.Errorf("sent to a suspended account: %+v", sent)
	}
}

func TestResetOfAnUnprovedAddressRemovesOtherWaysIn(t *testing.T) {
	s := serve(t, seeded(t))
	id := s.user(t, "member@example.com")
	s.exec(t, `UPDATE users SET email_verified_at = NULL, phone = '+919876543210' WHERE id = $1`, id)
	s.exec(t, `INSERT INTO user_identities (id, user_id, provider, issuer, subject) VALUES (gen_random_uuid(), $1, 'google', 'x', 'y')`, id)
	b := s.browser(t)
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	b.want(204, b.post("/api/v1/auth/password/reset", object{"token": tokenIn(t, s.only(t)), "password": "the new password"}))
	if n := s.count(t, `SELECT (SELECT count(*) FROM user_identities WHERE user_id = $1) + (SELECT count(*) FROM users WHERE id = $1 AND phone IS NOT NULL)`, id); n != 0 {
		t.Errorf("%d other ways in remain", n)
	}
}
