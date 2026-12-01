package app_test

import (
	"net/http"
	"strings"
	"testing"
)

const wordingAll = "/api/v1/admin/i18n"

type wording struct {
	Platform, Language string
	Messages           map[string]string
}

type wordingRows struct {
	Items []struct {
		Key, English, Value, Shipped, State string
	}
	Total int
}

func (b *browser) wording(platform, language string) wording {
	b.t.Helper()
	var out wording
	b.want(200, b.get("/api/v1/i18n/"+platform+"/"+language)).into(b.t, &out)
	return out
}

func (b *browser) setWording(platform, language, key, value string) reply {
	b.t.Helper()
	return b.change(http.MethodPut, wordingAll+"/translations", object{"platform": platform, "language": language, "key": key, "value": value})
}

func TestAnyoneMayReadTheWordingAndLearnWhetherItChanged(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	var offered struct {
		Languages []struct{ Code, Name, NativeName string }
		Default   string
	}
	b.want(200, b.get("/api/v1/i18n/languages")).into(t, &offered)
	if len(offered.Languages) != 2 || offered.Languages[0].Code != "en" || offered.Languages[1].NativeName != "हिन्दी" || offered.Default != "en" {
		t.Errorf("%+v", offered)
	}
	first := b.want(200, b.get("/api/v1/i18n/mobile/hi"))
	tag := first.header.Get("ETag")
	if tag == "" || first.header.Get("Cache-Control") != "no-cache" {
		t.Errorf("headers: %v", first.header)
	}
	ask := func() int {
		request, err := http.NewRequest(http.MethodGet, s.url+"/api/v1/i18n/mobile/hi", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("If-None-Match", tag)
		return b.send(request).status
	}
	if got := ask(); got != 304 {
		t.Errorf("unchanged = %d, want 304", got)
	}
	admin := s.browser(t)
	admin.want(200, admin.signIn("superadmin@example.com", password))
	admin.want(204, admin.setWording("mobile", "hi", "check.new", "नया"))
	if got := ask(); got != 200 {
		t.Errorf("after a change = %d, want 200", got)
	}
	for _, path := range []string{"/api/v1/i18n/mobile/ta", "/api/v1/i18n/server/hi", "/api/v1/i18n/desktop/en"} {
		b.want(404, b.get(path))
	}
}

func TestAdministratorsChangeTheWording(t *testing.T) {
	s := serve(t, seeded(t))
	admin := s.browser(t)
	admin.want(200, admin.signIn("admin@example.com", password))
	anyone := s.browser(t)

	// A mobile application brings keys of its own. What is filled in must be kept.
	admin.want(204, admin.setWording("mobile", "en", "check.hello", "Hello {name}"))
	if r := admin.setWording("mobile", "hi", "check.hello", "नमस्ते"); r.status != 422 || r.body.Error.Fields["value"] == "" {
		t.Errorf("a name left out: %d %s", r.status, r.raw)
	}
	if r := admin.setWording("mobile", "hi", "check.hello", "नमस्ते {other}"); r.status != 422 {
		t.Errorf("another name: %d %s", r.status, r.raw)
	}
	// Until it is worded in a language, the English shows there.
	if got := anyone.wording("mobile", "hi").Messages["check.hello"]; got != "Hello {name}" {
		t.Errorf("untranslated = %q", got)
	}
	admin.want(204, admin.setWording("mobile", "hi", "check.hello", "  नमस्ते {name}  "))
	if got := anyone.wording("mobile", "hi").Messages["check.hello"]; got != "नमस्ते {name}" {
		t.Errorf("translated = %q", got)
	}
	var rows wordingRows
	admin.want(200, admin.get(wordingAll+"/translations?platform=mobile&language=hi&q=check.hello")).into(t, &rows)
	if rows.Total != 1 || rows.Items[0].English != "Hello {name}" || rows.Items[0].State != "added" {
		t.Errorf("%+v", rows)
	}
	// The web screens ask only for their own texts.
	if r := admin.setWording("web", "hi", "Text the screens never show", "x"); r.status != 422 {
		t.Errorf("an unknown web key: %d %s", r.status, r.raw)
	}

	// Many at once: all, or none.
	import_ := func(messages object) reply {
		return admin.post(wordingAll+"/translations/import", object{"platform": "mobile", "language": "hi", "messages": messages})
	}
	if r := import_(object{"check.a": "अ", "check.hello": "wrong"}); r.status != 422 {
		t.Errorf("a wrong entry: %d %s", r.status, r.raw)
	}
	if _, there := anyone.wording("mobile", "hi").Messages["check.a"]; there {
		t.Error("part of a refused import was kept")
	}
	admin.want(200, import_(object{"check.a": "अ", "check.b": "ब"}))
	var exported wording
	admin.want(200, admin.get(wordingAll+"/translations/export?platform=mobile&language=hi")).into(t, &exported)
	if exported.Messages["check.a"] != "अ" || exported.Messages["check.hello"] != "नमस्ते {name}" {
		t.Errorf("%+v", exported)
	}

	reset := func(language, key string) reply {
		return admin.post(wordingAll+"/translations/reset", object{"platform": "mobile", "language": language, "key": key})
	}
	admin.want(204, reset("hi", "check.hello"))
	if got := anyone.wording("mobile", "hi").Messages["check.hello"]; got != "Hello {name}" {
		t.Errorf("after a reset = %q", got)
	}
	admin.want(204, reset("", "check.hello"))
	if _, there := anyone.wording("mobile", "en").Messages["check.hello"]; there {
		t.Error("a removed key is still there")
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action IN ('translation.changed', 'translation.reset')`); n != 5 {
		t.Errorf("recorded %d changes", n)
	}

	member := s.browser(t)
	member.want(200, member.signIn("member@example.com", password))
	member.want(403, member.setWording("mobile", "hi", "check.a", "x"))
}

func TestLanguagesAreOfferedAsTheAdministratorSays(t *testing.T) {
	s := serve(t, seeded(t))
	admin := s.browser(t)
	admin.want(200, admin.signIn("superadmin@example.com", password))
	member := s.browser(t)
	member.want(200, member.signIn("member@example.com", password))
	choose := func(language string) reply {
		return member.change(http.MethodPut, "/api/v1/profile/language", object{"language": language})
	}
	change := func(code string, enabled bool) reply {
		return admin.patch(wordingAll+"/languages/"+code, object{"name": "Name", "nativeName": "Own", "enabled": enabled})
	}

	if r := admin.post(wordingAll+"/languages", object{"code": "TAMIL", "name": "Tamil", "nativeName": "தமிழ்"}); r.status != 422 {
		t.Errorf("a bad code: %d %s", r.status, r.raw)
	}
	admin.want(204, admin.post(wordingAll+"/languages", object{"code": "ta", "name": "Tamil", "nativeName": "தமிழ்"}))
	if r := admin.post(wordingAll+"/languages", object{"code": "ta", "name": "Tamil", "nativeName": "தமிழ்"}); r.status != 422 {
		t.Errorf("twice: %d %s", r.status, r.raw)
	}
	// Switched off until its wording is ready.
	member.want(404, member.get("/api/v1/i18n/web/ta"))
	member.want(422, choose("ta"))
	admin.want(204, change("ta", true))
	member.want(200, member.get("/api/v1/i18n/web/ta"))
	member.want(204, choose("ta"))
	if got := member.want(200, member.get("/api/v1/auth/me")).raw; !strings.Contains(got, `"language":"ta"`) {
		t.Errorf("session: %s", got)
	}

	admin.want(409, change("en", false))
	admin.want(404, change("xx", true))
	// Someone keeps a language no longer offered, and may still save their profile.
	admin.want(204, change("ta", false))
	var profile object
	member.want(200, member.get("/api/v1/profile")).into(t, &profile)
	if profile["language"] != "ta" {
		t.Errorf("language = %v", profile["language"])
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action IN ('language.added', 'language.changed')`); n != 3 {
		t.Errorf("recorded %d changes", n)
	}
}

// in asks, as a browser does, to be answered in a language.
func (b *browser) in(language string) *browser {
	b.accepts = language
	return b
}

func TestTheServerAnswersInTheCallersLanguage(t *testing.T) {
	s := serve(t, seeded(t))
	hindi := s.browser(t).in("hi-IN,hi;q=0.9,en;q=0.5")
	r := hindi.want(401, hindi.signIn("member@example.com", "not the password"))
	if r.body.Error.Message != "ईमेल या पासवर्ड गलत है।" || r.body.Error.Code != "invalid_credentials" {
		t.Errorf("%s", r.raw)
	}
	// What is filled into a sentence is kept, and the inputs' problems are worded too.
	r = hindi.want(422, hindi.signIn("nobody", ""))
	if r.body.Error.Fields["email"] != "मान्य ईमेल पता दर्ज करें।" || r.body.Error.Fields["password"] != "अपना पासवर्ड दर्ज करें।" {
		t.Errorf("%s", r.raw)
	}
	for range 5 {
		hindi.signIn("owner@example.com", "not the password")
	}
	if r = hindi.want(429, hindi.signIn("owner@example.com", "wrong")); !strings.Contains(r.body.Error.Message, "बहुत ज़्यादा कोशिशें") || !strings.Contains(r.body.Error.Message, "मिनट") {
		t.Errorf("%s", r.raw)
	}
	// A language nobody offers is answered in English, and an administrator's wording wins.
	other := s.browser(t).in("ta, fr;q=0.8")
	other.ip = "198.51.100.77"
	if r = other.want(401, other.signIn("member@example.com", "wrong")); r.body.Error.Message != "Email or password is wrong." {
		t.Errorf("%s", r.raw)
	}
	admin := s.browser(t)
	admin.want(200, admin.signIn("superadmin@example.com", password))
	admin.want(204, admin.setWording("server", "en", "Email or password is wrong.", "Check your email and password."))
	if r = other.want(401, other.signIn("member@example.com", "wrong")); r.body.Error.Message != "Check your email and password." {
		t.Errorf("%s", r.raw)
	}
}

func TestMessagesAreWrittenInTheReadersLanguage(t *testing.T) {
	s := serve(t, seeded(t))
	// Someone joining in Hindi is written to in Hindi, and their account keeps the language.
	joining := s.browser(t).in("hi")
	joining.want(200, joining.post("/api/v1/auth/register", object{
		"firstName": "आशा", "lastName": "Rao", "email": "asha@example.com", "password": password, "acceptTerms": true,
	}))
	if m := s.only(t); !strings.Contains(m.Subject, "पुष्टि करें") || !strings.Contains(m.Text, "नमस्ते आशा Rao") {
		t.Errorf("%+v", m)
	}
	if got := s.count(t, `SELECT count(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.email = 'asha@example.com' AND p.language = 'hi'`); got != 1 {
		t.Error("the account did not keep the language")
	}

	// A person's own language decides, whatever the language of whoever caused the message.
	member := s.browser(t)
	member.want(200, member.signIn("member@example.com", password))
	s.sent(t)
	member.want(204, member.change(http.MethodPut, "/api/v1/profile/language", object{"language": "hi"}))
	member.want(204, member.post("/api/v1/profile/password", object{"currentPassword": password, "newPassword": "another long password"}))
	m := s.only(t)
	if !strings.Contains(m.Subject, "पासवर्ड बदल गया") || !strings.Contains(m.Text, "आपके दूसरे डिवाइस") {
		t.Errorf("%+v", m)
	}
	var news struct {
		Items []struct{ Title, Body string }
	}
	member.want(200, member.get("/api/v1/notifications")).into(t, &news)
	if len(news.Items) == 0 || news.Items[0].Title != "आपका पासवर्ड बदल गया" {
		t.Errorf("%+v", news)
	}

	// An administrator words each language apart.
	admin := s.browser(t)
	admin.want(200, admin.signIn("superadmin@example.com", password))
	const templates = "/api/v1/admin/notification-templates"
	body := object{"subject": "नया लिंक", "body": "{{.Link}}"}
	admin.want(200, admin.change(http.MethodPut, templates+"/auth.reset_password/email?language=hi", body))
	if r := admin.change(http.MethodPut, templates+"/auth.reset_password/email?language=zz", body); r.status != 422 {
		t.Errorf("an unknown language: %d %s", r.status, r.raw)
	}
	s.sent(t)
	for email, subject := range map[string]string{"member@example.com": "नया लिंक", "owner@example.com": "Choose a new password for"} {
		visitor := s.browser(t)
		visitor.ip = "198.51.100.88"
		visitor.want(204, visitor.post("/api/v1/auth/password/forgot", object{"email": email}))
		if m := s.only(t); !strings.HasPrefix(m.Subject, subject) {
			t.Errorf("%s: %q", email, m.Subject)
		}
	}
}
