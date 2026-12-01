package app_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"starterkit/internal/platform/config"
)

// turnstile stands in for Cloudflare: an answer "person:<action>" passes for that action.
type turnstile struct {
	*httptest.Server
	mu    sync.Mutex
	asked []map[string]string
}

func (c *turnstile) times() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.asked)
}

func guarded(t *testing.T) (site, *turnstile) {
	t.Helper()
	c := &turnstile{}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		c.mu.Lock()
		c.asked = append(c.asked, map[string]string{
			"secret": r.PostForm.Get("secret"), "response": r.PostForm.Get("response"), "remoteip": r.PostForm.Get("remoteip"),
		})
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		token := r.PostForm.Get("response")
		switch action, person := strings.CutPrefix(token, "person:"); {
		case r.PostForm.Get("secret") != "the-secret":
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-secret"]}`))
		case person:
			_, _ = w.Write([]byte(`{"success":true,"error-codes":[],"action":"` + action + `","hostname":"example.com"}`))
		case token == "down":
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["internal-error"]}`))
		default:
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		}
	}))
	t.Cleanup(c.Close)
	s := serve(t, seeded(t), func(w *world, _ string) {
		w.infra.Config.Turnstile = &config.Turnstile{SiteKey: "the-site-key", Secret: "the-secret", VerifyURL: c.URL}
	})
	return s, c
}

func askedToConfirm(t *testing.T, r reply) {
	t.Helper()
	if r.status != 403 || r.body.Error.Code != "captcha_required" {
		t.Errorf("%d %s, want to be asked to confirm", r.status, r.raw)
	}
}

func TestJoiningAsksForAPerson(t *testing.T) {
	s, check := guarded(t)
	b := s.browser(t)
	if r := b.get("/api/v1/auth/config"); !strings.Contains(r.raw, `"captcha":{"siteKey":"the-site-key"}`) || strings.Contains(r.raw, "the-secret") {
		t.Errorf("%s", r.raw)
	}
	join := func(token string, change ...object) reply {
		body := object{"firstName": "Nia", "email": "nia@example.com", "password": password, "acceptTerms": true, "captchaToken": token}
		for _, c := range change {
			for k, v := range c {
				body[k] = v
			}
		}
		return b.post("/api/v1/auth/register", body)
	}
	askedToConfirm(t, join(""))
	askedToConfirm(t, join("a program"))
	// An answer given for another form does not pass this one.
	askedToConfirm(t, join("person:sign_in"))
	before := check.times()
	// What the person can put right is said first, and spends no check.
	b.want(422, join("person:register", object{"password": "short"}))
	if check.times() != before {
		t.Error("the check was spent on a mistake")
	}
	r := join("down")
	if r.status != 502 || r.body.Error.Code != "provider_unavailable" {
		t.Errorf("%d %s", r.status, r.raw)
	}
	if n := s.count(t, `SELECT count(*) FROM users WHERE email = 'nia@example.com'`); n != 0 {
		t.Fatal("someone joined without passing")
	}
	b.want(200, join("person:register"))
	if got := check.asked[len(check.asked)-1]; got["secret"] != "the-secret" || got["remoteip"] != b.ip {
		t.Errorf("%v", got)
	}
}

func TestRepeatedTriesAskForAPerson(t *testing.T) {
	s, check := guarded(t)
	login := func(b *browser, email, pass, token string) reply {
		return b.post("/api/v1/auth/login", object{"email": email, "password": pass, "captchaToken": token})
	}
	b := s.browser(t)
	b.want(200, login(b, "owner@example.com", password, ""))
	if check.times() != 0 {
		t.Error("asked at once")
	}
	for range 3 {
		b.want(401, login(b, "member@example.com", "wrong password", ""))
	}
	// From here on the network is asked, whatever the account, right password or not, known or not.
	for _, email := range []string{"member@example.com", "owner@example.com", "nobody@example.com"} {
		askedToConfirm(t, login(b, email, password, ""))
	}
	b.want(401, login(b, "member@example.com", "wrong password", "person:sign_in"))
	b.want(200, login(b, "member@example.com", password, "person:sign_in"))
	// Signing in to one account does not excuse guesses at others.
	askedToConfirm(t, login(b, "owner@example.com", "wrong password", ""))

	// Guesses from many places are asked about for the account they aim at.
	from := func(ip string) *browser {
		other := s.browser(t)
		other.ip = ip
		return other
	}
	for _, ip := range []string{"203.0.113.1", "203.0.113.2", "203.0.113.3"} {
		other := from(ip)
		for range 2 {
			other.want(401, login(other, "teamadmin@example.com", "wrong password", ""))
		}
	}
	fresh := from("203.0.113.9")
	askedToConfirm(t, login(fresh, "teamadmin@example.com", password, ""))
	fresh.want(200, login(fresh, "owner@example.com", password, ""))

	// Messages: links and codes.
	asking := from("203.0.113.20")
	forgot := func(token string) reply {
		return asking.post("/api/v1/auth/password/forgot", object{"email": "nobody@example.com", "captchaToken": token})
	}
	for range 3 {
		asking.want(204, forgot(""))
	}
	askedToConfirm(t, forgot(""))
	askedToConfirm(t, asking.post("/api/v1/auth/verification/resend", object{"email": "nobody@example.com"}))
	askedToConfirm(t, asking.post("/api/v1/auth/otp/request", object{"phone": "+919876543210"}))
	asking.want(204, forgot("person:email"))
	asking.want(200, asking.post("/api/v1/auth/otp/request", object{"phone": "+919876543210", "captchaToken": "person:phone_code"}))
}

// Nothing is asked where no check is set up.
func TestWithoutACaptchaNobodyIsAsked(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	if r := b.get("/api/v1/auth/config"); !strings.Contains(r.raw, `"captcha":null`) {
		t.Errorf("%s", r.raw)
	}
	for range 4 {
		b.want(401, b.signIn("member@example.com", "wrong password"))
	}
	b.want(200, b.signIn("member@example.com", password))
}
