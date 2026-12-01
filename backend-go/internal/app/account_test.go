package app_test

import (
	"strings"
	"testing"
)

type overview struct {
	HasPassword, EmailVerified, RecentSignIn bool
	Email, PendingEmail, Phone               *string
	TwoStep                                  struct {
		Enabled           bool
		RecoveryCodesLeft int
	}
	Connections []struct{ Provider string }
}

func (b *browser) overview() overview {
	b.t.Helper()
	var o overview
	b.want(200, b.get("/api/v1/security")).into(b.t, &o)
	return o
}

// stale makes every sign-in so far old.
func (s site) stale(t *testing.T) {
	t.Helper()
	s.exec(t, `UPDATE user_sessions SET created_at = created_at - interval '11 minutes'`)
}

// byPhone is a browser signed in to a new account that has a mobile number and no password.
func (s site) byPhone(t *testing.T) *browser {
	t.Helper()
	b := s.browser(t)
	code := b.code(number)
	b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Ravi", "acceptTerms": true}))
	s.sent(t)
	return b
}

func TestChangePassword(t *testing.T) {
	s := serve(t, seeded(t))
	b, other := s.signedInAs(t, "member@example.com"), s.signedInAs(t, "member@example.com")
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	reset := tokenIn(t, s.only(t))

	b.want(422, b.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "short"}))
	if r := b.want(422, b.post("/api/v1/profile/password", object{"currentPassword": "wrong", "newPassword": "the next password"})); r.body.Error.Fields["currentPassword"] == "" {
		t.Errorf("%s", r.raw)
	}
	b.want(422, b.post("/api/v1/profile/password", object{"newPassword": "the next password"}))
	b.want(204, b.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "the next password"}))
	if !b.signedIn() || other.signedIn() {
		t.Error("this device should stay signed in, and the others not")
	}
	other.want(401, other.signIn("member@example.com", password))
	other.want(200, other.signIn("member@example.com", "the next password"))
	b.want(410, b.post("/api/v1/auth/password/check", object{"token": reset}))
	if m := s.only(t); !strings.Contains(m.Text, "your other devices were signed out") {
		t.Errorf("%+v", m)
	}

	// Guessing the current password from a session someone got hold of runs out.
	for range 9 {
		b.post("/api/v1/profile/password", object{"currentPassword": "guess", "newPassword": "mine now, thanks"})
	}
	b.want(422, b.post("/api/v1/profile/password", object{"currentPassword": "guess", "newPassword": "mine now, thanks"}))
	b.want(429, b.post("/api/v1/profile/password", object{"currentPassword": "the next password", "newPassword": "mine now, thanks"}))
}

func TestAccountsWithoutAPassword(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.byPhone(t)
	if o := b.overview(); o.HasPassword || !o.RecentSignIn || o.Email != nil {
		t.Fatalf("%+v", o)
	}
	// A password signs in with an address, so one comes first.
	b.want(409, b.post("/api/v1/profile/password", object{"newPassword": "a first password"}))

	s.stale(t)
	for path, body := range map[string]object{
		"/api/v1/profile/email": {"email": "ravi@example.com"}, "/api/v1/security/mfa/setup": {}, "/api/v1/profile/delete": {}, "/api/v1/profile/deactivate": {},
	} {
		if r := b.post(path, body); r.status != 403 || r.body.Error.Code != "reauthentication_required" {
			t.Errorf("%s long after signing in: %d %s", path, r.status, r.raw)
		}
	}
	// Signing in again allows it.
	code := b.code(number)
	b.want(200, b.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	b.want(204, b.post("/api/v1/profile/email", object{"email": "ravi@example.com"}))
	link := tokenIn(t, s.only(t))
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": link}))
	s.sent(t)
	b.want(204, b.post("/api/v1/profile/password", object{"newPassword": "a first password"}))
	if o := b.overview(); !o.HasPassword || *o.Email != "ravi@example.com" || !o.EmailVerified {
		t.Errorf("%+v", o)
	}
	// Now the password is what is asked for.
	b.want(422, b.post("/api/v1/profile/deactivate", object{}))
	other := s.browser(t)
	other.want(200, other.signIn("ravi@example.com", "a first password"))
}

func TestChangeEmail(t *testing.T) {
	s := serve(t, seeded(t))
	b, other := s.signedInAs(t, "member@example.com"), s.signedInAs(t, "member@example.com")
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "member@example.com"}))
	reset := tokenIn(t, s.only(t))

	b.want(422, b.post("/api/v1/profile/email", object{"email": "nonsense", "currentPassword": password}))
	b.want(422, b.post("/api/v1/profile/email", object{"email": "MEMBER@example.com", "currentPassword": password}))
	b.want(422, b.post("/api/v1/profile/email", object{"email": "new@example.com", "currentPassword": "wrong"}))
	if len(s.sent(t)) != 0 {
		t.Fatal("something was sent without the password")
	}
	b.want(204, b.post("/api/v1/profile/email", object{"email": "new@example.com", "currentPassword": password}))
	m := s.only(t)
	link := tokenIn(t, m)
	if m.To != "new@example.com" {
		t.Fatalf("%+v", m)
	}
	// Nothing changes until the link is followed, by the person signed in.
	if o := b.overview(); *o.Email != "member@example.com" || *o.PendingEmail != "new@example.com" {
		t.Errorf("%+v", o)
	}
	s.browser(t).want(401, s.browser(t).post("/api/v1/auth/email/verify", object{"token": link}))
	stranger := s.signedInAs(t, "owner@example.com")
	stranger.want(403, stranger.post("/api/v1/auth/email/verify", object{"token": link}))
	if r := b.want(200, b.post("/api/v1/auth/email/check", object{"token": link})); r.body.Purpose != "change" {
		t.Errorf("%s", r.raw)
	}

	// Sending it again replaces it.
	b.want(204, b.post("/api/v1/profile/email/resend", nil))
	again := tokenIn(t, s.only(t))
	b.want(410, b.post("/api/v1/auth/email/verify", object{"token": link}))
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": again}))
	if o := b.overview(); *o.Email != "new@example.com" || o.PendingEmail != nil || !o.EmailVerified {
		t.Errorf("%+v", o)
	}
	if m := s.only(t); m.To != "member@example.com" || !strings.Contains(m.Text, "new@example.com") {
		t.Errorf("the old address is told: %+v", m)
	}
	if !b.signedIn() || other.signedIn() {
		t.Error("this device should stay signed in, and the others not")
	}
	b.want(410, b.post("/api/v1/auth/password/check", object{"token": reset}))
	other.want(401, other.signIn("member@example.com", password))
	other.want(200, other.signIn("new@example.com", password))
}

func TestChangingToAnAddressInUse(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	free := b.want(204, b.post("/api/v1/profile/email", object{"email": "free@example.com", "currentPassword": password}))
	s.sent(t)
	taken := b.want(204, b.post("/api/v1/profile/email", object{"email": "owner@example.com", "currentPassword": password}))
	if free.raw != taken.raw {
		t.Error("the answers differ")
	}
	if m := s.only(t); m.To != "owner@example.com" || tokenInLink.MatchString(m.Text) {
		t.Errorf("the owner is told, with nothing that changes anything: %+v", m)
	}
	if o := b.overview(); *o.Email != "member@example.com" || *o.PendingEmail != "owner@example.com" {
		t.Errorf("looks the same as a free address: %+v", o)
	}
	b.want(204, b.remove("/api/v1/profile/email/pending", nil))
	if o := b.overview(); o.PendingEmail != nil {
		t.Errorf("%+v", o)
	}
	b.want(409, b.post("/api/v1/profile/email/resend", nil))

	// An address held only by a registration never confirmed passes to whoever shows it is theirs.
	squatter := s.browser(t)
	squatter.want(200, squatter.post("/api/v1/auth/register", registration("held@example.com", "squatter password")))
	s.sent(t)
	b.want(204, b.post("/api/v1/profile/email", object{"email": "held@example.com", "currentPassword": password}))
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": tokenIn(t, s.only(t))}))
	squatter.want(401, squatter.signIn("held@example.com", "squatter password"))
	// Five changes an hour, no more.
	for range 2 {
		b.post("/api/v1/profile/email", object{"email": "x@example.com", "currentPassword": password})
	}
	b.want(429, b.post("/api/v1/profile/email", object{"email": "y@example.com", "currentPassword": password}))
}

func TestChangePhone(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	b.want(422, b.post("/api/v1/profile/phone/code", object{"phone": number, "currentPassword": "wrong"}))
	b.want(422, b.post("/api/v1/profile/phone/code", object{"phone": "123", "currentPassword": password}))

	// A code for signing in is no use for changing, and the other way round.
	visitor := s.browser(t)
	signInCode := visitor.code(number)
	b.want(422, b.post("/api/v1/profile/phone/verify", object{"phone": number, "code": signInCode}))
	s.again(t)
	b.want(200, b.post("/api/v1/profile/phone/code", object{"phone": "98765 43210", "country": "IN", "currentPassword": password}))
	code := sixDigits.FindString(s.only(t).Text)
	if code != signInCode {
		visitor.want(422, visitor.post("/api/v1/auth/otp/verify", object{"phone": number, "code": code}))
	}
	// Nor can another account use it.
	owner := s.signedInAs(t, "owner@example.com")
	owner.want(422, owner.post("/api/v1/profile/phone/verify", object{"phone": number, "code": code}))
	b.want(422, b.post("/api/v1/profile/phone/verify", object{"phone": number, "code": not(code)}))
	b.want(204, b.post("/api/v1/profile/phone/verify", object{"phone": number, "code": code}))
	if o := b.overview(); *o.Phone != number {
		t.Errorf("%+v", o)
	}
	if m := s.only(t); m.To != "member@example.com" || !strings.Contains(m.Text, number) {
		t.Errorf("%+v", m)
	}
	b.want(422, b.post("/api/v1/profile/phone/code", object{"phone": number, "currentPassword": password}))

	// The number signs in to this account now.
	later := s.browser(t)
	if r := later.want(200, later.post("/api/v1/auth/otp/verify", object{"phone": number, "code": later.code(number)})); r.body.Session.User.Name != "Jordan Lee" {
		t.Errorf("%s", r.raw)
	}
	// Someone else who receives its codes is told it is taken.
	s.again(t)
	owner.want(200, owner.post("/api/v1/profile/phone/code", object{"phone": number, "currentPassword": password}))
	owner.want(409, owner.post("/api/v1/profile/phone/verify", object{"phone": number, "code": sixDigits.FindString(s.only(t).Text)}))

	b.want(422, b.remove("/api/v1/profile/phone", object{"currentPassword": "wrong"}))
	b.want(204, b.remove("/api/v1/profile/phone", object{"currentPassword": password}))
	if o := b.overview(); o.Phone != nil {
		t.Errorf("%+v", o)
	}
}

func TestTheOnlyWayInStays(t *testing.T) {
	provider := newStandIn(t)
	s := serve(t, seeded(t), provider.connect)

	phoneOnly := s.byPhone(t)
	phoneOnly.want(409, phoneOnly.remove("/api/v1/profile/phone", object{}))

	provider.is(person("g-20", "nia@example.com", true))
	social := s.browser(t)
	social.through("google", "")
	social.want(200, social.post("/api/v1/auth/registration", object{"firstName": "Nia", "acceptTerms": true}))
	social.want(409, social.remove("/api/v1/security/identities/google", object{}))
	social.want(404, social.remove("/api/v1/security/identities/apple", object{}))
	// With a password as well, the provider can go.
	social.want(204, social.post("/api/v1/profile/password", object{"newPassword": "now with a password"}))
	s.sent(t)
	social.want(422, social.remove("/api/v1/security/identities/google", object{}))
	social.want(204, social.remove("/api/v1/security/identities/google", object{"currentPassword": "now with a password"}))
	if o := social.overview(); len(o.Connections) != 0 {
		t.Errorf("%+v", o)
	}
	if m := s.only(t); !strings.Contains(m.Subject, "Google was disconnected") {
		t.Errorf("%+v", m)
	}
}

func TestDeactivate(t *testing.T) {
	s := serve(t, seeded(t))
	for email, why := range map[string]string{"superadmin@example.com": "only administrator", "owner@example.com": "Acme"} {
		b := s.signedInAs(t, email)
		if r := b.want(409, b.post("/api/v1/profile/deactivate", object{"currentPassword": password})); !strings.Contains(r.body.Error.Message, why) {
			t.Errorf("%s: %s", email, r.raw)
		}
		b.want(409, b.post("/api/v1/profile/delete", object{"currentPassword": password}))
		if !b.signedIn() {
			t.Errorf("%s was signed out by a refusal", email)
		}
	}
	if n := s.count(t, `SELECT count(*) FROM teams WHERE deleted_at IS NOT NULL`) + s.count(t, `SELECT count(*) FROM users WHERE status <> 'active'`); n != 0 {
		t.Errorf("a refusal changed %d rows", n)
	}

	b, other := s.signedInAs(t, "member@example.com"), s.signedInAs(t, "member@example.com")
	b.want(422, b.post("/api/v1/profile/deactivate", object{"currentPassword": "wrong"}))
	r := b.want(204, b.post("/api/v1/profile/deactivate", object{"currentPassword": password}))
	if c := r.cookie("access_token"); c == nil || c.MaxAge >= 0 {
		t.Error("the cookies were left")
	}
	if b.signedIn() || other.signedIn() {
		t.Error("still signed in")
	}
	other.want(401, other.post("/api/v1/auth/refresh", nil))
	if r := b.want(403, b.signIn("member@example.com", password)); r.body.Error.Code != "account_disabled" {
		t.Errorf("%s", r.raw)
	}
	if n := s.count(t, `SELECT count(*) FROM team_members m JOIN users u ON u.id = m.user_id WHERE u.email = 'member@example.com' AND m.status = 'active'`); n != 2 {
		t.Errorf("memberships kept = %d", n)
	}

	// With a second administrator, the first may leave.
	s.exec(t, `UPDATE user_roles SET role_id = $1 WHERE user_id = $2`, s.role(t, "super_admin"), s.user(t, "admin@example.com"))
	first := s.signedInAs(t, "superadmin@example.com")
	first.want(204, first.post("/api/v1/profile/deactivate", object{"currentPassword": password}))
	second := s.signedInAs(t, "admin@example.com")
	second.want(409, second.post("/api/v1/profile/deactivate", object{"currentPassword": password}))
}

func TestDeleteAccount(t *testing.T) {
	provider := newStandIn(t)
	s := serve(t, seeded(t), provider.connect)
	b := s.signedInAs(t, "outsider@example.com") // owns Globex and a personal team, both alone
	id := s.user(t, "outsider@example.com")
	b.want(200, b.upload("/api/v1/profile/avatar", "picture", picture(t, 20, 20)))
	b.want(200, b.patch("/api/v1/profile", object{"name": "Chris Okafor", "timezone": "UTC", "language": "en", "city": "Lagos"}))
	b.want(200, b.post("/api/v1/profile/phone/code", object{"phone": number, "currentPassword": password}))
	b.want(204, b.post("/api/v1/profile/phone/verify", object{"phone": number, "code": sixDigits.FindString(s.only(t).Text)}))
	provider.is(person("g-30", "other@example.com", true))
	r := b.want(200, b.post("/api/v1/auth/oauth/google/link", object{"currentPassword": password}))
	state, code := b.atProvider(r.body.URL)
	b.arrive("google", state, code)
	b.want(204, b.post("/api/v1/auth/password/forgot", object{"email": "outsider@example.com"}))
	b.signIn("outsider@example.com", "wrong")

	b.want(204, b.post("/api/v1/profile/delete", object{"currentPassword": password}))
	if b.signedIn() {
		t.Error("still signed in")
	}
	b.want(401, b.signIn("outsider@example.com", password))

	// Nothing that says who this was remains.
	if n := s.count(t, `SELECT count(*) FROM users u JOIN user_profiles p ON p.user_id = u.id WHERE u.id = $1
		AND u.deleted_at IS NOT NULL AND u.email IS NULL AND u.phone IS NULL AND p.display_name = 'Deleted user' AND p.city IS NULL AND p.avatar_file_id IS NULL`, id); n != 1 {
		t.Error("the account was not erased")
	}
	for _, table := range []string{"user_identities", "user_credentials", "user_sessions", "login_history", "email_verifications", "password_resets", "otp_verifications", "notification_deliveries", "user_security_settings"} {
		if n := s.count(t, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, id); n != 0 {
			t.Errorf("%s keeps %d rows", table, n)
		}
	}
	if s.stored(t) != 0 || s.count(t, `SELECT count(*) FROM files`) != 0 {
		t.Error("the picture remains")
	}
	if n := s.count(t, `SELECT count(*) FROM teams WHERE owner_user_id = $1 AND deleted_at IS NULL`, id); n != 0 {
		t.Errorf("teams left behind = %d", n)
	}
	if n := s.count(t, `SELECT count(*) FROM team_members WHERE user_id = $1 AND status <> 'removed'`, id); n != 0 {
		t.Errorf("memberships left = %d", n)
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'user.deleted' AND target_id = $1`, id); n != 1 {
		t.Error("the deletion was not recorded")
	}

	// The address and number are free for someone new, who inherits nothing.
	fresh := s.browser(t)
	fresh.want(200, fresh.post("/api/v1/auth/register", registration("outsider@example.com", "a different person")))
	if n := s.count(t, `SELECT count(*) FROM users WHERE email = 'outsider@example.com' AND id <> $1`, id); n != 1 {
		t.Error("the address was not freed")
	}
	if location, _ := s.browser(t).through("google", ""); location != "/complete-profile" {
		t.Errorf("the provider sign-in still leads to the old account: %s", location)
	}
}

func TestSessionsAndHistory(t *testing.T) {
	s := serve(t, seeded(t))
	laptop, phone := s.signedInAs(t, "member@example.com"), s.signedInAs(t, "member@example.com")
	owner := s.signedInAs(t, "owner@example.com")
	laptop.want(401, laptop.signIn("member@example.com", "wrong"))

	type listed struct {
		Items []struct {
			ID      string
			Current bool
			Method  string
			Success bool
			Reason  string
			Action  string
			IP      string
		}
		Total int
	}
	var sessions listed
	laptop.want(200, laptop.get("/api/v1/security/sessions")).into(t, &sessions)
	if len(sessions.Items) != 2 || sessions.Items[0].IP != "198.51.100.10" {
		t.Fatalf("%+v", sessions)
	}
	var theirs listed
	owner.want(200, owner.get("/api/v1/security/sessions")).into(t, &theirs)

	var elsewhere string
	for _, one := range sessions.Items {
		if !one.Current {
			elsewhere = one.ID
		}
	}
	// Another person's session is not there to be ended.
	laptop.want(404, laptop.remove("/api/v1/security/sessions/"+theirs.Items[0].ID, nil))
	laptop.want(404, laptop.remove("/api/v1/security/sessions/nonsense", nil))
	laptop.want(204, laptop.remove("/api/v1/security/sessions/"+elsewhere, nil))
	laptop.want(404, laptop.remove("/api/v1/security/sessions/"+elsewhere, nil))
	if phone.signedIn() || !laptop.signedIn() || !owner.signedIn() {
		t.Error("the wrong session ended")
	}

	// A session left idle cannot be used again, and is not shown.
	again := s.signedInAs(t, "member@example.com")
	s.exec(t, `UPDATE user_sessions SET last_active_at = now() - interval '2 hours' WHERE revoked_at IS NULL AND user_id = $1`, s.user(t, "member@example.com"))
	again.want(200, again.get("/api/v1/security/sessions")).into(t, &sessions)
	if len(sessions.Items) > 1 {
		t.Errorf("idle sessions listed: %+v", sessions)
	}

	var logins listed
	again.want(200, again.get("/api/v1/security/logins?pageSize=2")).into(t, &logins)
	if logins.Total != 4 || len(logins.Items) != 2 || !logins.Items[0].Success {
		t.Errorf("%+v", logins)
	}
	again.want(200, again.get("/api/v1/security/logins?status=failed")).into(t, &logins)
	if logins.Total != 1 || logins.Items[0].Reason != "wrong_credentials" {
		t.Errorf("%+v", logins)
	}
	again.want(200, again.get("/api/v1/security/logins?sort=at&pageSize=1")).into(t, &logins)
	if !logins.Items[0].Success {
		t.Errorf("oldest first: %+v", logins)
	}
	again.want(422, again.get("/api/v1/security/logins?pageSize=1000"))
	again.want(422, again.get("/api/v1/security/logins?sort=ip"))
	again.want(422, again.get("/api/v1/security/logins?status=maybe"))

	var events listed
	again.want(200, again.get("/api/v1/security/activity")).into(t, &events)
	words := []string{}
	for _, e := range events.Items {
		words = append(words, e.Action)
	}
	if got := strings.Join(words, "; "); !strings.Contains(got, "signed a device out") && !strings.Contains(got, "set a password") {
		t.Errorf("activity: %s", got)
	}
	if strings.Contains(strings.Join(words, ";"), "signed in") {
		t.Error("sign-ins have a history of their own")
	}
}
