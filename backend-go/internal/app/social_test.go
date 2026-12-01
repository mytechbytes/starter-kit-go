package app_test

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func person(sub, email string, verified bool) jwt.MapClaims {
	return jwt.MapClaims{"sub": sub, "email": email, "email_verified": verified, "given_name": "Nia", "family_name": "Park"}
}

func social(t *testing.T) (site, *standIn) {
	provider := newStandIn(t)
	return serve(t, seeded(t), provider.connect), provider
}

func TestJoinAndSignInWithGoogle(t *testing.T) {
	s, google := social(t)
	b := s.browser(t)
	if r := b.want(200, b.get("/api/v1/auth/config")); !strings.Contains(r.raw, `"providers":["google","microsoft","apple"]`) {
		t.Errorf("%s", r.raw)
	}
	google.is(person("g-1", "nia@example.com", true))
	location, r := b.through("google", "?next=%2Fprofile")
	if location != "/complete-profile?next=%2Fprofile" || r.cookie("access_token") != nil || r.cookie("registration_token") == nil {
		t.Fatalf("%s %v", location, r.cookies)
	}
	pending := b.want(200, b.get("/api/v1/auth/registration"))
	if pending.body.Email != "nia@example.com" || !pending.body.EmailLocked || pending.body.FirstName != "Nia" || pending.body.Method != "google" {
		t.Fatalf("%s", pending.raw)
	}
	// The proved address cannot be swapped for another.
	done := b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Nia", "email": "other@example.com", "acceptTerms": true}))
	if done.body.Status != "signed_in" || *done.body.Session.User.Email != "nia@example.com" || !b.signedIn() {
		t.Fatalf("%s", done.raw)
	}
	if sent := s.sent(t); len(sent) != 0 {
		t.Errorf("a proved address needs no message: %+v", sent)
	}

	again := s.browser(t)
	location, r = again.through("google", "?next=%2Fprofile&remember=1")
	if location != "/profile" || r.cookie("refresh_token").MaxAge == 0 || !again.signedIn() {
		t.Fatalf("%s %v", location, r.cookies)
	}
	if n := s.count(t, `SELECT count(*) FROM users WHERE lower(email) = 'nia@example.com'`); n != 1 {
		t.Errorf("accounts = %d", n)
	}
	// The address the provider reports may change; the person is still the same.
	google.is(person("g-1", "renamed@example.com", true))
	if location, _ := s.browser(t).through("google", ""); location != "/" {
		t.Errorf("%s", location)
	}
	if n := s.count(t, `SELECT count(*) FROM login_history WHERE method = 'google' AND success`); n != 3 {
		t.Errorf("sign-ins = %d", n)
	}

	s.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'nia@example.com'`)
	if location, r := s.browser(t).through("google", ""); location != "/auth/callback?error=disabled" || r.cookie("access_token") != nil {
		t.Errorf("%s", location)
	}
}

func TestAnExistingAccountIsLinkedOnlyByProvingIt(t *testing.T) {
	for _, verified := range []bool{true, false} {
		s, google := social(t)
		google.is(person("g-2", "Owner@example.com", verified))
		b := s.browser(t)
		location, r := b.through("google", "?next=%2Fprofile")
		if location != "/link-account?next=%2Fprofile" || r.cookie("access_token") != nil || b.signedIn() {
			t.Fatalf("verified=%t: %s", verified, location)
		}
		if n := s.count(t, `SELECT count(*) FROM user_identities`); n != 0 {
			t.Fatal("linked without proof")
		}
		if w := b.want(200, b.get("/api/v1/auth/link")); w.body.Provider != "google" || w.body.Email != "Owner@example.com" {
			t.Errorf("%s", w.raw)
		}

		// Signing in to a different account connects nothing.
		b.want(200, b.post("/api/v1/auth/login", object{"email": "member@example.com", "password": password, "link": true}))
		if n := s.count(t, `SELECT count(*) FROM user_identities`); n != 0 {
			t.Fatal("linked to the wrong account")
		}

		b = s.browser(t)
		b.through("google", "")
		// Nor does signing in without asking to connect.
		b.want(200, b.signIn("owner@example.com", password))
		if n := s.count(t, `SELECT count(*) FROM user_identities`); n != 0 {
			t.Fatal("linked without being asked")
		}

		b = s.browser(t)
		b.through("google", "")
		b.want(200, b.post("/api/v1/auth/login", object{"email": "owner@example.com", "password": password, "link": true}))
		if n := s.count(t, `SELECT count(*) FROM user_identities WHERE user_id = $1 AND subject = 'g-2'`, s.user(t, "owner@example.com")); n != 1 {
			t.Fatal("not linked")
		}
		if m := s.only(t); m.To != "owner@example.com" || !strings.Contains(m.Subject, "Google was connected") {
			t.Errorf("%+v", m)
		}
		if location, _ := s.browser(t).through("google", ""); location != "/" {
			t.Errorf("after linking: %s", location)
		}
	}
}

func TestAnotherSignInCanProveTheAccount(t *testing.T) {
	s, provider := social(t)
	b := s.browser(t)
	// An account that signs in with Google only...
	provider.is(person("g-3", "nia@example.com", true))
	b.through("google", "")
	b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Nia", "acceptTerms": true}))
	// ...meets the same address at Microsoft, and proves itself with Google.
	b = s.browser(t)
	provider.is(person("m-3", "nia@example.com", false))
	if location, _ := b.through("microsoft", ""); location != "/link-account" {
		t.Fatalf("%s", location)
	}
	provider.is(person("g-3", "nia@example.com", true))
	if location, _ := b.through("google", "?link=1"); location != "/" {
		t.Fatalf("%s", location)
	}
	if n := s.count(t, `SELECT count(*) FROM user_identities WHERE user_id = $1`, s.user(t, "nia@example.com")); n != 2 {
		t.Errorf("identities = %d", n)
	}
}

func TestProviderAnswersAreChecked(t *testing.T) {
	s, provider := social(t)
	provider.is(person("g-4", "nia@example.com", true))
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	failed := "/auth/callback?error=failed"
	expired := "/auth/callback?error=expired"
	for name, c := range map[string]struct {
		spoil    func(jwt.MapClaims)
		signWith *rsa.PrivateKey
	}{
		"another request's answer": {spoil: func(m jwt.MapClaims) { m["nonce"] = "other" }},
		"meant for another app":    {spoil: func(m jwt.MapClaims) { m["aud"] = "someone-else" }},
		"another issuer":           {spoil: func(m jwt.MapClaims) { m["iss"] = "https://evil.example" }},
		"out of date":              {spoil: func(m jwt.MapClaims) { m["exp"] = time.Now().Add(-time.Hour).Unix() }},
		"naming nobody":            {spoil: func(m jwt.MapClaims) { m["sub"] = "" }},
		"signed by someone else":   {signWith: other},
	} {
		provider.spoil, provider.signWith = c.spoil, c.signWith
		if location, r := s.browser(t).through("google", ""); location != failed || r.cookie("registration_token") != nil {
			t.Errorf("%s: %s", name, location)
		}
	}
	provider.spoil, provider.signWith = nil, nil

	// An answer works once, only in the browser that asked, and only for the provider asked.
	b, thief := s.browser(t), s.browser(t)
	state, code, _ := b.visit("/api/v1/auth/oauth/google/start")
	if location, _ := thief.arrive("google", state, code); location != expired {
		t.Errorf("another browser: %s", location)
	}
	state, code, _ = b.visit("/api/v1/auth/oauth/google/start")
	if location, _ := b.arrive("microsoft", state, code); location != expired {
		t.Errorf("another provider: %s", location)
	}
	state, code, departure := b.visit("/api/v1/auth/oauth/google/start")
	binding := departure.cookie("oauth_binding")
	if binding == nil || !binding.HttpOnly || binding.SameSite != http.SameSiteLaxMode {
		t.Fatalf("binding cookie %+v", binding)
	}
	if location, _ := b.arrive("google", state, code); location != "/complete-profile" {
		t.Fatalf("%s", location)
	}
	b.put("/api/v1/auth", "oauth_binding", binding.Value)
	if location, _ := b.arrive("google", state, code); location != expired {
		t.Errorf("used twice: %s", location)
	}
	if location, _ := b.arrive("google", "made-up", code); location != expired {
		t.Errorf("made-up state: %s", location)
	}

	b = s.browser(t) // without the cookie put back above
	state, _, _ = b.visit("/api/v1/auth/oauth/google/start?next=%2Fprofile")
	r := b.get("/api/v1/auth/oauth/google/callback?error=access_denied&state=" + state)
	if got := strings.TrimPrefix(r.header.Get("Location"), s.url); got != "/auth/callback?error=cancelled&next=%2Fprofile" {
		t.Errorf("cancelled: %s", got)
	}

	// Where to go afterwards never leaves the application.
	provider.is(person("g-5", "owner@example.com", true))
	for _, next := range []string{"//evil.example", "https://evil.example", "/\\evil.example"} {
		location, r := s.browser(t).through("google", "?next="+url.QueryEscape(next))
		if location != "/link-account" || !strings.HasPrefix(r.header.Get("Location"), s.url+"/") {
			t.Errorf("%q led to %s", next, r.header.Get("Location"))
		}
	}
	busy := s.browser(t)
	busy.ip = "203.0.113.77"
	for range 60 {
		busy.want(303, busy.get("/api/v1/auth/oauth/google/start"))
	}
	if r := busy.get("/api/v1/auth/oauth/google/start"); r.header.Get("Location") != s.url+"/auth/callback?error=failed" {
		t.Errorf("no limit on visits: %s", r.header.Get("Location"))
	}

	unknown := s.browser(t).get("/api/v1/auth/oauth/github/start")
	if got := strings.TrimPrefix(unknown.header.Get("Location"), s.url); got != failed {
		t.Errorf("unknown provider: %d %s", unknown.status, got)
	}
	s.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	provider.is(person("g-6", "stranger@example.com", true))
	if location, _ := s.browser(t).through("google", ""); location != "/auth/callback?error=registration_closed" {
		t.Errorf("closed: %s", location)
	}
}

func TestConnectingAProvider(t *testing.T) {
	s, provider := social(t)
	owner, member := s.browser(t), s.browser(t)
	owner.want(200, owner.signIn("owner@example.com", password))
	member.want(200, member.signIn("member@example.com", password))
	s.browser(t).want(401, s.browser(t).post("/api/v1/auth/oauth/google/link", object{}))

	// Adding a way to sign in asks for the password, as removing one would.
	owner.want(422, owner.post("/api/v1/auth/oauth/google/link", object{"next": "/x"}))
	owner.want(422, owner.post("/api/v1/auth/oauth/google/link", object{"currentPassword": "wrong"}))
	connect := func(b *browser) string {
		r := b.want(200, b.post("/api/v1/auth/oauth/google/link", object{"next": "/settings/security", "currentPassword": password}))
		state, code := b.atProvider(r.body.URL)
		location, _ := b.arrive("google", state, code)
		return location
	}
	provider.is(person("g-7", "something-else@example.com", true))
	if location := connect(owner); location != "/settings/security?linked=google" {
		t.Fatalf("%s", location)
	}
	if location := connect(member); location != "/auth/callback?error=identity_in_use&next=%2Fsettings%2Fsecurity" {
		t.Errorf("%s", location)
	}
	provider.is(person("g-8", "second@example.com", true))
	if location := connect(owner); !strings.Contains(location, "provider_already_linked") {
		t.Errorf("%s", location)
	}
	// The sign-in that began it must still hold when it ends.
	r := member.want(200, member.post("/api/v1/auth/oauth/google/link", object{"currentPassword": password}))
	state, code := member.atProvider(r.body.URL)
	member.want(204, member.post("/api/v1/auth/logout", nil))
	if location, _ := member.arrive("google", state, code); location != "/auth/callback?error=expired" {
		t.Errorf("%s", location)
	}
}

func TestMicrosoft(t *testing.T) {
	s, provider := social(t)
	failed := "/auth/callback?error=failed"
	provider.is(person("m-1", "nia@example.com", true)) // Microsoft's email_verified is not relied on
	for name, spoil := range map[string]func(jwt.MapClaims){
		"an issuer of another tenant": func(m jwt.MapClaims) { m["tid"] = "22222222-2222-2222-2222-222222222222" },
		"no tenant":                   func(m jwt.MapClaims) { delete(m, "tid") },
		"the pattern itself":          func(m jwt.MapClaims) { m["tid"] = "{tenantid}/x" },
	} {
		provider.spoil = spoil
		if location, _ := s.browser(t).through("microsoft", ""); location != failed {
			t.Errorf("%s: %s", name, location)
		}
	}
	provider.spoil = nil
	b := s.browser(t)
	if location, _ := b.through("microsoft", ""); location != "/complete-profile" {
		t.Fatalf("%s", location)
	}
	if p := b.want(200, b.get("/api/v1/auth/registration")); p.body.EmailLocked {
		t.Errorf("an address a tenant merely states was trusted: %s", p.raw)
	}
	r := b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Nia", "email": "nia@example.com", "acceptTerms": true}))
	if r.body.Session.User.Email != nil {
		t.Errorf("attached unproved: %s", r.raw)
	}
	link := tokenIn(t, s.only(t))
	b.want(200, b.post("/api/v1/auth/email/verify", object{"token": link}))

	proved := person("m-2", "proved@example.com", false)
	proved["xms_edov"] = true
	provider.is(proved)
	b = s.browser(t)
	b.through("microsoft", "")
	if p := b.want(200, b.get("/api/v1/auth/registration")); !p.body.EmailLocked {
		t.Errorf("%s", p.raw)
	}
}

func TestAProvedAddressReplacesAnUnconfirmedRegistration(t *testing.T) {
	s, provider := social(t)
	squatter := s.browser(t)
	squatter.want(200, squatter.post("/api/v1/auth/register", registration("nia@example.com", "squatter password")))
	link := tokenIn(t, s.only(t))
	provider.is(person("g-9", "nia@example.com", true))
	b := s.browser(t)
	if location, _ := b.through("google", ""); location != "/complete-profile" {
		t.Fatalf("%s", location)
	}
	b.want(200, b.post("/api/v1/auth/registration", object{"firstName": "Nia", "acceptTerms": true}))
	squatter.want(410, squatter.post("/api/v1/auth/email/verify", object{"token": link, "password": "squatter password"}))
	squatter.want(401, squatter.signIn("nia@example.com", "squatter password"))
}

func TestApple(t *testing.T) {
	s, provider := social(t)
	// Apple writes booleans as words, and sends the name beside the token.
	provider.is(jwt.MapClaims{"sub": "a-1", "email": "relay@privaterelay.appleid.com", "email_verified": "true"})
	b := s.browser(t)
	state, code, departure := b.visit("/api/v1/auth/oauth/apple/start")
	if !strings.Contains(departure.header.Get("Location"), "response_mode=form_post") {
		t.Errorf("%s", departure.header.Get("Location"))
	}
	binding := departure.cookie("oauth_binding")
	if binding.SameSite != http.SameSiteNoneMode {
		t.Errorf("a cookie Apple's form submission would not bring: %+v", binding)
	}
	form := url.Values{"state": {state}, "code": {code}, "user": {`{"name":{"firstName":"Ada","lastName":"Byron"},"email":"other@example.com"}`}}
	request, err := http.NewRequest("POST", s.url+"/api/v1/auth/oauth/apple/callback", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	// From Apple's site, without the application's header.
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", "https://appleid.apple.com")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	r := b.send(request)
	if location := strings.TrimPrefix(r.header.Get("Location"), s.url); r.status != 303 || location != "/complete-profile" {
		t.Fatalf("%d %s %s", r.status, location, r.raw)
	}
	p := b.want(200, b.get("/api/v1/auth/registration"))
	if p.body.FirstName != "Ada" || p.body.LastName != "Byron" || p.body.Email != "relay@privaterelay.appleid.com" || !p.body.EmailLocked {
		t.Errorf("%s", p.raw)
	}
}
