package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"starterkit/internal/app"
	"starterkit/internal/installed"
	"starterkit/internal/modules/auth"
	"starterkit/internal/platform/cache"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/health"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
	"starterkit/internal/testsupport"
)

// signedInAs takes the place of the session cookies, where who is calling is all that matters.
type signedInAs struct{ caller principal.Principal }

func (s signedInAs) Authenticate(*http.Request) (principal.Principal, error) { return s.caller, nil }

func router(t *testing.T, modules app.Modules, authenticator auth.Authenticator, checks ...health.Check) chi.Router {
	t.Helper()
	r, err := app.NewRouter(app.RouterOptions{
		Config:        config.Config{Env: config.Production, AppOrigin: "https://app.example.com"},
		Logger:        quiet,
		Modules:       modules,
		Authenticator: authenticator,
		Checks:        checks,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func call(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	if body != nil {
		if err := json.Unmarshal(w.Body.Bytes(), body); err != nil {
			t.Fatalf("%s %s: %v in %q", method, path, err, w.Body)
		}
	}
	return w
}

type refusal struct {
	Error struct{ Code, Message string }
}

func TestPublicAddresses(t *testing.T) {
	w := seeded(t)
	h := router(t, w.modules, nil)

	var config struct{ AllowRegistration *bool }
	if got := call(t, h, "GET", "/api/v1/auth/config", &config); got.Code != 200 || config.AllowRegistration == nil || !*config.AllowRegistration {
		t.Errorf("config: %d %s", got.Code, got.Body)
	}
	w.exec(t, `UPDATE system_settings SET value = 'false' WHERE key = 'allow_registration'`)
	if got := call(t, h, "GET", "/api/v1/auth/config", &config); *config.AllowRegistration {
		t.Errorf("a changed setting is not seen: %s", got.Body)
	}

	for _, c := range []struct {
		method, path string
		status       int
		code         string
	}{
		{"GET", "/api/v1/auth/me", 401, "unauthorized"},
		{"GET", "/api/v1/nothing", 404, "not_found"},
		{"GET", "/nothing", 404, "not_found"},
		{"DELETE", "/healthz", 405, "method_not_allowed"},
		{"POST", "/api/v1/auth/login", 403, "cross_origin_refused"}, // refused before anything else: no header
	} {
		var body refusal
		got := call(t, h, c.method, c.path, &body)
		if got.Code != c.status || body.Error.Code != c.code || body.Error.Message == "" {
			t.Errorf("%s %s = %d %s, want %d %s", c.method, c.path, got.Code, got.Body, c.status, c.code)
		}
	}

	got := call(t, h, "GET", "/api/v1/auth/config", nil)
	for name, want := range map[string]string{
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	} {
		if got.Header().Get(name) != want {
			t.Errorf("%s = %q, want %q", name, got.Header().Get(name), want)
		}
	}
	if got.Header().Get("Strict-Transport-Security") == "" || got.Header().Get("X-Request-ID") == "" {
		t.Errorf("headers = %v", got.Header())
	}
}

type session struct {
	User struct {
		Name, RoleName, Status string
		Email                  *string
	}
	Permissions []string
	Teams       []struct {
		ID             uuid.UUID
		Name, RoleName string
		IsPersonal     bool
	}
	ActiveTeamID    *uuid.UUID
	TeamPermissions []string
	Timezone        string
}

func TestSession(t *testing.T) {
	w := seeded(t)
	acme, globex := w.team(t, "Acme"), w.team(t, "Globex")
	member := w.user(t, "member@example.com")
	as := func(p principal.Principal) (session, int) {
		var s session
		got := call(t, router(t, w.modules, signedInAs{p}), "GET", "/api/v1/auth/me", &s)
		return s, got.Code
	}

	s, status := as(principal.Principal{UserID: member})
	if status != 200 || s.User.Name != "Jordan Lee" || s.User.RoleName != "User" || *s.User.Email != "member@example.com" {
		t.Fatalf("%d %+v", status, s)
	}
	if !slices.Contains(s.Permissions, "own:profile.profile.read") || slices.ContainsFunc(s.Permissions, func(p string) bool { return strings.HasPrefix(p, "platform:") }) {
		t.Errorf("permissions = %v", s.Permissions)
	}
	if s.Timezone == "" {
		t.Errorf("no time zone: %+v", s)
	}
	if len(s.Teams) != 2 || !s.Teams[0].IsPersonal || s.Teams[1].Name != "Acme" || s.Teams[1].RoleName != "Member" {
		t.Fatalf("teams = %+v", s.Teams)
	}
	if *s.ActiveTeamID != s.Teams[0].ID || !slices.Contains(s.TeamPermissions, "team:teams.team.delete") {
		t.Errorf("the personal team is active first and owned: %v %v", s.ActiveTeamID, s.TeamPermissions)
	}

	s, _ = as(principal.Principal{UserID: member, ActiveTeamID: &acme})
	if *s.ActiveTeamID != acme || slices.Contains(s.TeamPermissions, "team:teams.team.delete") {
		t.Errorf("in Acme: %v %v", s.ActiveTeamID, s.TeamPermissions)
	}

	// Naming a team one does not belong to gets nothing of it.
	s, _ = as(principal.Principal{UserID: member, ActiveTeamID: &globex})
	if *s.ActiveTeamID == globex {
		t.Error("a team the person does not belong to became active")
	}

	// Someone with no team at all gets empty lists, not nulls.
	w.exec(t, `UPDATE team_members SET status = 'removed' WHERE user_id = $1`, member)
	raw := call(t, router(t, w.modules, signedInAs{principal.Principal{UserID: member}}), "GET", "/api/v1/auth/me", nil).Body.String()
	for _, want := range []string{`"teams":[]`, `"teamPermissions":[]`, `"activeTeamId":null`} {
		if !strings.Contains(raw, want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}

	w.exec(t, `UPDATE users SET status = 'suspended' WHERE id = $1`, member)
	if _, status := as(principal.Principal{UserID: member}); status != 401 {
		t.Errorf("a suspended account = %d, want 401", status)
	}
	if _, status := as(principal.Principal{UserID: uuid.New()}); status != 401 {
		t.Errorf("an unknown account = %d, want 401", status)
	}
}

func TestHealth(t *testing.T) {
	w := unseeded(t)
	db := w.db
	schema, err := db.SchemaCheck(installed.Migrations()...)
	if err != nil {
		t.Fatal(err)
	}
	working, err := cache.Open(testsupport.RedisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = working.Close() }()
	broken, err := cache.Open("redis://127.0.0.1:1/0?max_retries=-1&dial_timeout=200ms")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = broken.Close() }()

	checks := func(redis func(context.Context) error) []health.Check {
		return []health.Check{
			{Name: "database", Run: db.Ping},
			{Name: "schema", Run: schema},
			{Name: "cache", Run: redis},
		}
	}
	var report health.Report
	h := router(t, w.modules, nil, checks(cache.Ping(working))...)
	if got := call(t, h, "GET", "/readyz", &report); got.Code != 200 || report.Status != "ok" || len(report.Checks) != 3 {
		t.Errorf("ready: %d %s", got.Code, got.Body)
	}

	h = router(t, w.modules, nil, checks(cache.Ping(broken))...)
	start := time.Now()
	got := call(t, h, "GET", "/readyz", &report)
	if got.Code != 503 || report.Checks["cache"] != "unavailable" || report.Checks["database"] != "ok" {
		t.Errorf("not ready: %d %s", got.Code, got.Body)
	}
	if strings.Contains(got.Body.String(), "127.0.0.1") || time.Since(start) > 5*time.Second {
		t.Errorf("the answer is slow or tells too much: %s", got.Body)
	}
	if got := call(t, h, "GET", "/healthz", nil); got.Code != 200 {
		t.Errorf("a broken dependency must not make the process look dead: %d", got.Code)
	}
}

// The document and the routes name the same addresses, and every reference in the document leads somewhere.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	var document map[string]any
	if err := yaml.Unmarshal(wholeDocument(t), &document); err != nil {
		t.Fatal(err)
	}
	var described []string
	for path, item := range document["paths"].(map[string]any) {
		for method := range item.(map[string]any) {
			described = append(described, strings.ToUpper(method)+" "+path)
		}
	}
	var served []string
	// A whole application, as what the modules add is there only when they have been made.
	err := chi.Walk(router(t, unseeded(t).modules, signedInAs{}), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		served = append(served, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(described)
	sort.Strings(served)
	if !slices.Equal(described, served) {
		t.Errorf("described:\n  %s\nserved:\n  %s", strings.Join(described, "\n  "), strings.Join(served, "\n  "))
	}

	var walk func(any)
	walk = func(node any) {
		switch n := node.(type) {
		case map[string]any:
			if ref, ok := n["$ref"].(string); ok {
				var target any = document
				for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
					m, _ := target.(map[string]any)
					target = m[part]
				}
				if target == nil {
					t.Errorf("%s leads nowhere", ref)
				}
			}
			for _, child := range n {
				walk(child)
			}
		case []any:
			for _, child := range n {
				walk(child)
			}
		}
	}
	walk(document)

	// Every code a refusal can carry is listed, and no other.
	var listed []string
	schema := document["components"].(map[string]any)["schemas"].(map[string]any)["Error"].(map[string]any)
	code := schema["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)
	for _, c := range code["enum"].([]any) {
		listed = append(listed, c.(string))
	}
	if !slices.Equal(listed, httpx.Codes) {
		t.Errorf("described codes %v\nserver codes    %v", listed, httpx.Codes)
	}
}
