package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"starterkit/internal/app"
	"starterkit/internal/platform/metrics"
	"starterkit/internal/platform/report"
)

// reports keeps what would be sent to the error service.
type reports struct {
	mu     sync.Mutex
	events []report.Event
}

func (r *reports) Report(_ context.Context, e report.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *reports) all() []report.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]report.Event(nil), r.events...)
}

type watched struct {
	site
	reports *reports
	log     *safeLog
}

type safeLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *safeLog) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeLog) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// observedSite is the application as the server runs it when watched: counted, with faults logged and reported.
func observedSite(t *testing.T) watched {
	t.Helper()
	w := watched{reports: &reports{}, log: &safeLog{}}
	world := seeded(t)
	m := metrics.New("test")
	logger := slog.New(report.NewHandler(slog.NewJSONHandler(w.log, nil), w.reports, report.Server,
		func(s report.Source) { m.Fault(string(s)) }))
	world.infra.Logger, world.infra.Metrics, world.infra.Reporter = logger, m, w.reports
	w.site = serve(t, world)
	app.WatchDatabase(m, w.infra)
	app.WatchApplication(m, w.infra, w.modules)
	return w
}

func (w watched) metrics(t *testing.T) string {
	t.Helper()
	answer := httptest.NewRecorder()
	w.modules.Metrics.Handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestABrowserReportsAFault(t *testing.T) {
	w := observedSite(t)
	visitor := w.browser(t) // not signed in
	fault := object{
		"kind": "TypeError", "message": "cannot read name of undefined for sam@example.com",
		"stack": "at Page (https://app.test/assets/page.js?token=abc123def:1:2)", "page": "/reset-password?token=abc123def#more",
	}
	visitor.want(204, visitor.post("/api/v1/errors", fault))
	got := w.reports.all()
	if len(got) != 1 {
		t.Fatalf("%d reports: %+v", len(got), got)
	}
	e := got[0]
	if e.Source != report.Browser || e.Kind != "TypeError" || e.Route != "/reset-password" || e.RequestID == "" || !strings.Contains(e.Message, "cannot read name") {
		t.Errorf("%+v", e)
	}
	for _, leaked := range []string{"sam@example.com", "abc123def"} {
		if strings.Contains(e.Message+e.Stack+e.Route, leaked) || strings.Contains(w.log.String(), leaked) {
			t.Errorf("%q was kept", leaked)
		}
	}
	m := w.metrics(t)
	if !strings.Contains(m, `starterkit_faults_total{source="browser"} 1`) || !strings.Contains(m, `starterkit_faults_total{source="server"} 0`) {
		t.Error("counted wrongly")
	}

	for field, change := range map[string]object{
		"message": {"message": " "}, "kind": {"kind": strings.Repeat("k", 101)}, "page": {"page": "https://elsewhere.test/"},
		"stack": {"stack": strings.Repeat("s", 8001)},
	} {
		bad := object{"message": "x"}
		for k, v := range change {
			bad[k] = v
		}
		refusedWith(t, visitor.post("/api/v1/errors", bad), 422, field, "")
	}
	if r := visitor.post("/api/v1/errors", object{"message": strings.Repeat("x", 20_000)}); r.status != 400 && r.status != 413 {
		t.Errorf("a huge report: %d", r.status)
	}
	// One caller cannot report without end.
	refused := 0
	for range 30 {
		if visitor.post("/api/v1/errors", object{"message": "again"}).status == 429 {
			refused++
		}
	}
	if refused == 0 || len(w.reports.all()) > 20 {
		t.Errorf("%d refused, %d reported", refused, len(w.reports.all()))
	}
}

// A page of another site cannot make a visitor's browser report.
func TestReportsFromElsewhereAreRefused(t *testing.T) {
	w := observedSite(t)
	request, err := http.NewRequest(http.MethodPost, w.url+"/api/v1/errors", strings.NewReader(`{"message":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "https://elsewhere.test")
	if r := w.browser(t).send(request); r.status != 403 {
		t.Errorf("%d %s", r.status, r.raw)
	}
	if len(w.reports.all()) != 0 {
		t.Error("reported")
	}
}

func TestAServerFaultIsLoggedCountedAndReportedOnce(t *testing.T) {
	w := observedSite(t)
	admin := w.signedInAs(t, "admin@example.com")
	// The database refuses what the page asks for.
	w.exec(t, `ALTER TABLE roles RENAME TO roles_away`)
	r := admin.get(adminRoles)
	w.exec(t, `ALTER TABLE roles_away RENAME TO roles`)
	if r.status != 500 || strings.Contains(r.raw, "roles") {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	var got []report.Event
	for _, e := range w.reports.all() {
		if e.Source == report.Server {
			got = append(got, e)
		}
	}
	if len(got) != 1 || got[0].Kind != "request failed" || got[0].RequestID != r.header.Get("X-Request-ID") || !strings.Contains(got[0].Route, "/admin/roles") {
		t.Fatalf("%+v", got)
	}
	m := w.metrics(t)
	for _, want := range []string{
		`starterkit_faults_total{source="server"} 1`, `route="/api/v1/admin/roles",status="500"} 1`,
		`starterkit_database_connections{state="limit"}`, "starterkit_messages_waiting 0", "starterkit_worker_alive 0",
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestTheWorkerAndSendingAreSeen(t *testing.T) {
	w := observedSite(t)
	admin := w.signedInAs(t, "admin@example.com")
	admin.want(204, admin.post(userAt(w.user(t, "member@example.com"), "/password-reset"), nil))
	w.exec(t, `UPDATE notification_deliveries SET next_attempt_at = now() - interval '1 hour' WHERE status = 'pending'`)
	if err := app.Beat(context.Background(), w.infra.Redis); err != nil {
		t.Fatal(err)
	}
	if m := w.metrics(t); !strings.Contains(m, "starterkit_worker_alive 1") || strings.Contains(m, "starterkit_messages_waiting 0") {
		t.Error("the worker or what waits is not seen")
	}
	w.sent(t)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(w.metrics(t), `starterkit_messages_total{channel="email",result="sent"}`) {
		if time.Now().After(deadline) {
			t.Fatal("what was sent is not counted")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// An alert that names a figure nobody counts would never fire, and nobody would know. Every figure and label the
// example rules use is counted, and every alert says what to do.
func TestTheAlertRulesNameWhatIsCounted(t *testing.T) {
	rules, err := os.ReadFile("../../deploy/prometheus/alerts.yml")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Groups []struct {
			Rules []struct {
				Alert, Expr string
				Annotations map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(rules, &file); err != nil {
		t.Fatal(err)
	}
	guide, err := os.ReadFile("../../../docs/MONITORING.md")
	if err != nil {
		t.Fatal(err)
	}
	w := observedSite(t)
	admin := w.signedInAs(t, "admin@example.com")
	admin.want(200, admin.get(adminRoles))
	m := w.modules.Metrics
	m.Report("failed")
	_ = m.Job(context.Background(), "billing", func(context.Context) error { return nil })
	_ = m.Job(context.Background(), "billing", func(context.Context) error { return errors.New("no") })
	counted := w.metrics(t)

	series := regexp.MustCompile(`(starterkit_[a-z0-9_]+)(\{[^}]*\})?`)
	label := regexp.MustCompile(`([a-z_]+)(=~|!=|!~|=)"`)
	checked := 0
	for _, group := range file.Groups {
		for _, rule := range group.Rules {
			if rule.Annotations["summary"] == "" || !strings.Contains(string(guide), "| "+rule.Alert+" |") {
				t.Errorf("%s needs a summary, and a line in docs/MONITORING.md", rule.Alert)
			}
			for _, found := range series.FindAllStringSubmatch(rule.Expr, -1) {
				checked++
				var labels []string
				for _, l := range label.FindAllStringSubmatch(found[2], -1) {
					labels = append(labels, l[1])
				}
				matching := slices.ContainsFunc(strings.Split(counted, "\n"), func(line string) bool {
					rest, ok := strings.CutPrefix(line, found[1])
					return ok && (strings.HasPrefix(rest, "{") || strings.HasPrefix(rest, " ")) &&
						!slices.ContainsFunc(labels, func(l string) bool { return !strings.Contains(rest, l+`="`) })
				})
				if !matching {
					t.Errorf("%s asks about %s%s, which is not counted", rule.Alert, found[1], found[2])
				}
			}
		}
	}
	if checked < 12 {
		t.Errorf("only %d figures found in the rules", checked)
	}
}
