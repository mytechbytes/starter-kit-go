package app_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"starterkit/internal/app"
	"starterkit/internal/modules/admin"
	"starterkit/internal/platform/database"
	"starterkit/internal/testsupport"
)

// The addresses modules open to anyone.
func init() {
	if has("maintenance") {
		open = append(open, "GET /api/v1/maintenance")
	}
}

// Every address anyone may call without having signed in. Adding to it is a decision, made here.
var open = withModules([]string{
	"GET /healthz", "GET /readyz", "GET /api/v1/openapi.yaml",
	"GET /api/v1/i18n/languages", "GET /api/v1/i18n/{platform}/{language}", "GET /api/v1/features", "POST /api/v1/errors",
	"POST /api/v1/support/end",
	"GET /api/v1/auth/config", "POST /api/v1/auth/register", "POST /api/v1/auth/login",
	"POST /api/v1/auth/email/check", "POST /api/v1/auth/email/verify", "POST /api/v1/auth/verification/resend",
	"POST /api/v1/auth/invitations/check", "POST /api/v1/auth/invitations/accept",
	"POST /api/v1/auth/password/forgot", "POST /api/v1/auth/password/check", "POST /api/v1/auth/password/reset",
	"POST /api/v1/auth/otp/request", "POST /api/v1/auth/otp/verify",
	"GET /api/v1/auth/registration", "POST /api/v1/auth/registration", "GET /api/v1/auth/link",
	"GET /api/v1/auth/mfa", "POST /api/v1/auth/mfa/verify",
	"POST /api/v1/auth/passkey/options", "POST /api/v1/auth/passkey",
	"POST /api/v1/auth/mfa/passkey/options", "POST /api/v1/auth/mfa/passkey",
	"GET /api/v1/auth/oauth/{provider}/start", "GET /api/v1/auth/oauth/{provider}/callback",
	"POST /api/v1/auth/oauth/{provider}/callback",
	"POST /api/v1/auth/refresh", "POST /api/v1/auth/logout",
	"POST /api/v1/team-invitations/register", "POST /api/v1/team-invitations/check", "POST /api/v1/team-invitations/reject",
})

// withModules adds the open addresses of the modules the program is built with.
func withModules(addresses []string) []string {
	if has("billing") {
		// A payment provider's news of money, which proves itself by its signature.
		addresses = append(addresses, "POST /api/v1/billing/{provider}/callback")
	}
	return addresses
}

func everyRoute(t *testing.T, s site) [][2]string {
	t.Helper()
	var found [][2]string
	err := chi.Walk(routerFor(t, s.infra.Config, s.modules).(chi.Router), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		found = append(found, [2]string{method, route})
		return nil
	})
	if err != nil || len(found) < 140 {
		t.Fatalf("%v: only %d routes", err, len(found))
	}
	return found
}

var placeholder = regexp.MustCompile(`\{[^}]+\}`)

func filled(route string) string {
	return placeholder.ReplaceAllStringFunc(route, func(name string) string {
		switch name {
		case "{platform}":
			return "web"
		case "{language}":
			return "hi"
		case "{provider}":
			return "google"
		case "{event}":
			return "account.welcome"
		case "{channel}":
			return "in_app"
		}
		return uuid.NewString()
	})
}

func TestEveryAddressNeedsASignInUnlessListed(t *testing.T) {
	s := serve(t, seeded(t))
	anonymous := s.browser(t)
	routes := everyRoute(t, s)
	listed := 0
	for i, route := range routes {
		name := route[0] + " " + route[1]
		if slices.Contains(open, name) {
			listed++
			continue
		}
		// A different caller each time, so that no limit answers in its place.
		anonymous.ip = fmt.Sprintf("203.0.113.%d", i%250+1)
		if r := anonymous.change(route[0], filled(route[1]), object{}); r.status != 401 || r.body.Error.Code != "unauthorized" {
			t.Errorf("%s signed out: %d %s", name, r.status, r.raw)
		}
	}
	if listed != len(open) {
		t.Errorf("%d of the %d open addresses exist: remove those that are gone", listed, len(open))
	}
}

func TestChangesStartedByAnotherSiteAreRefused(t *testing.T) {
	s := serve(t, seeded(t))
	root := s.browser(t)
	root.want(200, root.signIn("superadmin@example.com", password))
	s.sent(t)
	before := s.count(t, `SELECT count(*) FROM audit_logs`)
	forged := []struct {
		why     string
		headers map[string]string
	}{
		{"a form on another site", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}},
		{"another site that adds the header", map[string]string{"Origin": "https://evil.example", "X-Requested-With": "XMLHttpRequest"}},
		{"the header left out", map[string]string{"Origin": s.url}},
	}
	checked := 0
	for _, route := range everyRoute(t, s) {
		// The two addresses others post to from their own sites: an identity provider's, guarded by state and cookie, and
		// a payment provider's, guarded by its signature.
		if route[0] == http.MethodGet || route[1] == "/api/v1/auth/oauth/{provider}/callback" ||
			route[1] == "/api/v1/billing/{provider}/callback" || !strings.HasPrefix(route[1], "/api/") {
			continue
		}
		for _, f := range forged {
			request, err := http.NewRequest(route[0], s.url+filled(route[1]), strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			for name, value := range f.headers {
				request.Header.Set(name, value)
			}
			if r := root.send(request); r.status != 403 || r.body.Error.Code != "cross_origin_refused" {
				t.Errorf("%s %s, %s: %d %s", route[0], route[1], f.why, r.status, r.raw)
			}
		}
		checked++
	}
	if checked < 80 || s.count(t, `SELECT count(*) FROM audit_logs`) != before || !root.signedIn() {
		t.Errorf("checked %d addresses; something may have changed", checked)
	}
}

func TestChangingAddressesWithinOneNetworkBuysNoTries(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	for i := range 5 {
		b.ip = fmt.Sprintf("2001:db8:1:2::%x", i+1)
		b.want(401, b.signIn("member@example.com", "not the password"))
	}
	b.ip = "2001:db8:1:2:ffff:ffff:ffff:ffff"
	b.want(429, b.signIn("member@example.com", password))
	// The next network is another caller.
	b.ip = "2001:db8:1:3::1"
	b.want(200, b.signIn("member@example.com", password))
}

func TestOneAccountCannotHaveEndlessCodesSent(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.browser(t)
	b.want(200, b.signIn("member@example.com", password))
	for i := range 11 {
		b.ip = fmt.Sprintf("203.0.113.%d", i+1)
		r := b.post("/api/v1/profile/phone/code", object{"phone": fmt.Sprintf("+9198765432%02d", i), "currentPassword": password})
		if want := 200; i < 10 {
			b.want(want, r)
		} else {
			b.want(429, r)
		}
	}
}

func TestOldRecordsGoAndNothingElse(t *testing.T) {
	w := seeded(t)
	user, team, role := w.user(t, "member@example.com"), w.team(t, "Acme"), w.role(t, "member")
	now := time.Now()
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	hash := func() []byte { id := uuid.New(); return id[:] }

	// For each kind, one record past its time and one not yet.
	for _, days := range []int{31, 29} {
		w.exec(t, `INSERT INTO otp_verifications (id, purpose, phone, status, created_at, expires_at)
			VALUES ($1, 'sign_in', '+919000000001', 'sent', $2, $2)`, uuid.New(), ago(days))
		w.exec(t, `INSERT INTO email_verifications (id, user_id, email, purpose, token_hash, expires_at, used_at)
			VALUES ($1, $2, 'a@example.com', 'add', $3, $4, $4)`, uuid.New(), user, hash(), ago(days))
		w.exec(t, `INSERT INTO password_resets (id, user_id, token_hash, expires_at, used_at) VALUES ($1, $2, $3, $4, $4)`,
			uuid.New(), user, hash(), ago(days))
		w.exec(t, `INSERT INTO user_invitations (id, user_id, token_hash, expires_at, revoked_at) VALUES ($1, $2, $3, $4, $4)`,
			uuid.New(), user, hash(), ago(days))
	}
	for _, days := range []int{91, 89} {
		session := uuid.New()
		w.exec(t, `INSERT INTO user_sessions (id, user_id, auth_method, remember, expires_at) VALUES ($1, $2, 'password', false, $3)`,
			session, user, ago(days))
		w.exec(t, `INSERT INTO refresh_tokens (id, session_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
			uuid.New(), session, hash(), ago(days))
		for _, status := range []string{"sent", "failed", "pending"} {
			w.exec(t, `INSERT INTO notification_deliveries (id, channel, destination, event_type, status, created_at)
				VALUES ($1, 'email', 'a@example.com', 'test', $2, $3)`, uuid.New(), status, ago(days))
		}
	}
	for _, days := range []int{366, 364} {
		w.exec(t, `INSERT INTO login_history (id, user_id, method, success, created_at) VALUES ($1, $2, 'password', true, $3)`,
			uuid.New(), user, ago(days))
		w.exec(t, `INSERT INTO notifications (id, user_id, category, event_type, title, body, created_at)
			VALUES ($1, $2, 'account', 'test', 't', 'b', $3)`, uuid.New(), user, ago(days))
	}
	for _, days := range []int{31, 29} {
		w.exec(t, `INSERT INTO notifications (id, user_id, category, event_type, title, body, created_at, deleted_at)
			VALUES ($1, $2, 'account', 'test', 't', 'b', $3, $3)`, uuid.New(), user, ago(days))
	}
	for _, days := range []int{181, 179} {
		for i, status := range []string{"cancelled", "pending"} {
			w.exec(t, `INSERT INTO team_invitations (id, team_id, email, role_id, token_hash, status, expires_at, responded_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, CASE WHEN $6 = 'pending' THEN NULL ELSE $7::timestamptz END)`,
				uuid.New(), team, fmt.Sprintf("old%d-%d@example.com", days, i), role, hash(), status, ago(days))
		}
	}

	tables := []string{"otp_verifications", "email_verifications", "password_resets", "user_invitations", "user_sessions",
		"refresh_tokens", "login_history", "notification_deliveries", "team_invitations", "notifications", "audit_logs",
		"consents", "users"}
	if has("billing") {
		tables = append(tables, "invoices", "payments")
	}
	counts := func() map[string]int {
		out := map[string]int{}
		for _, table := range tables {
			out[table] = w.count(t, `SELECT count(*) FROM `+table)
		}
		return out
	}
	before := counts()
	removed, err := app.Prune(context.Background(), w.modules, now)
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]int64{
		"codes": 1, "links": 3, "sessions": 1, "sign-ins": 1, "deliveries": 2, "team invitations": 2, "notifications": 2,
	} {
		if removed[kind] != want {
			t.Errorf("%s: removed %d, want %d", kind, removed[kind], want)
		}
	}
	gone := map[string]int{
		"otp_verifications": 1, "email_verifications": 1, "password_resets": 1, "user_invitations": 1, "user_sessions": 1,
		"refresh_tokens": 1, "login_history": 1, "notification_deliveries": 2, "team_invitations": 2, "notifications": 2,
	}
	after := counts()
	for _, table := range tables {
		if before[table]-after[table] != gone[table] {
			t.Errorf("%s: %d went, want %d", table, before[table]-after[table], gone[table])
		}
	}
	// A message still waiting stays, however old.
	if n := w.count(t, `SELECT count(*) FROM notification_deliveries WHERE status = 'pending' AND created_at < $1`, ago(90)); n != 1 {
		t.Errorf("waiting messages left = %d, want 1", n)
	}
}

func TestTheFirstAdministrator(t *testing.T) {
	s := serve(t, unseeded(t))
	ctx := context.Background()
	appoint := func(email, name string) (admin.Appointment, error) { return s.modules.People.Appoint(ctx, email, name) }

	for why, c := range map[string][2]string{"not an address": {"nobody", "A"}, "no name for a new account": {"new@example.com", " "}} {
		if _, err := appoint(c[0], c[1]); err == nil {
			t.Errorf("%s was accepted", why)
		}
	}
	done, err := appoint("First@Example.com", "First Person")
	if err != nil || done != admin.AppointedByInvitation {
		t.Fatalf("%v %v", done, err)
	}
	token := tokenIn(t, s.only(t))
	b := s.browser(t)
	answer := b.want(200, b.post("/api/v1/auth/invitations/accept", object{
		"token": token, "name": "First Person", "password": password, "acceptTerms": true,
	}))
	if !slices.Contains(answer.body.Session.Permissions, "platform:settings.settings.update") {
		t.Errorf("permissions = %v", answer.body.Session.Permissions)
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'user.made_administrator' AND actor_user_id IS NULL`); n != 1 {
		t.Errorf("recorded %d times", n)
	}
	if done, err = appoint("first@example.com", ""); err != nil || done != admin.AppointedNow {
		t.Errorf("again: %v %v", done, err)
	}
}

func TestOnlyAProvedAccountIsMadeAdministrator(t *testing.T) {
	s := serve(t, seeded(t))
	ctx := context.Background()
	full := s.role(t, "super_admin")
	isFull := func(email string) bool {
		return s.count(t, `SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id
			WHERE u.email = $1 AND u.deleted_at IS NULL AND r.role_id = $2`, email, full) == 1
	}

	if done, err := s.modules.People.Appoint(ctx, "member@example.com", ""); err != nil || done != admin.AppointedNow || !isFull("member@example.com") {
		t.Errorf("an account in use: %v %v", done, err)
	}
	// Someone else may have registered the address while confirming was switched off.
	s.exec(t, `UPDATE users SET email_verified_at = NULL WHERE email = 'outsider@example.com'`)
	s.exec(t, `UPDATE users SET status = 'suspended' WHERE email = 'owner@example.com'`)
	for _, email := range []string{"outsider@example.com", "owner@example.com"} {
		if _, err := s.modules.People.Appoint(ctx, email, ""); err == nil || isFull(email) {
			t.Errorf("%s was made an administrator: %v", email, err)
		}
	}

	// A registration nobody confirmed gives way, and what its maker chose is gone.
	b := s.browser(t)
	b.want(200, b.post("/api/v1/auth/register", object{
		"firstName": "Someone", "lastName": "Else", "email": "boss@example.com", "password": password, "acceptTerms": true,
	}))
	was := s.user(t, "boss@example.com")
	s.sent(t)
	if done, err := s.modules.People.Appoint(ctx, "boss@example.com", "The Boss"); err != nil || done != admin.AppointedByInvitation {
		t.Fatalf("%v %v", done, err)
	}
	if now := s.id(t, `SELECT id FROM users WHERE email = 'boss@example.com' AND deleted_at IS NULL`); now == was || !isFull("boss@example.com") {
		t.Error("the unconfirmed registration was kept")
	}
	b.want(401, b.signIn("boss@example.com", password))
}

// The tests run the application as the account it runs as in production. Here, what that account is refused.
func TestTheApplicationCannotUndoItsSafeguards(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	statements := map[string]string{
		"change the audit log":         `UPDATE audit_logs SET action = 'other'`,
		"delete from the audit log":    `DELETE FROM audit_logs`,
		"empty the audit log":          `TRUNCATE audit_logs`,
		"switch its safeguard off":     `ALTER TABLE audit_logs DISABLE TRIGGER ALL`,
		"remove its safeguard":         `DROP TRIGGER audit_logs_no_change ON audit_logs`,
		"replace the safeguard's code": `CREATE OR REPLACE FUNCTION refuse_audit_change() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NEW; END'`,
		"skip every safeguard":         `SET session_replication_role = replica`,
		"drop a table":                 `DROP TABLE users CASCADE`,
		"make a table":                 `CREATE TABLE mine (id int)`,
		"say a migration has run":      `UPDATE schema_migrations SET version = 999`,
		"make itself more powerful":    `ALTER ROLE CURRENT_USER SUPERUSER`,
	}
	if has("billing") {
		maps.Copy(statements, map[string]string{
			"delete invoices":              `DELETE FROM invoices`,
			"delete payments":              `DELETE FROM payments`,
			"or that a module's has":       `UPDATE schema_migrations_billing SET version = 999`,
			"forget a module's migrations": `DELETE FROM schema_migrations_billing`,
		})
	}
	for what, statement := range statements {
		_, err := w.app.Pool.Exec(ctx, statement)
		var refusal *pgconn.PgError
		if !errors.As(err, &refusal) || refusal.Code != "42501" {
			t.Errorf("the application could %s: %v", what, err)
		}
	}
	// Granting again, as every start does, changes nothing; the owner and a role that is not there are refused.
	if err := database.GrantRuntime(ctx, w.address, testsupport.AppRole); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"app", "nobody_at_all"} {
		if err := database.GrantRuntime(ctx, w.address, role); err == nil {
			t.Errorf("rights were granted to %q", role)
		}
	}
}
