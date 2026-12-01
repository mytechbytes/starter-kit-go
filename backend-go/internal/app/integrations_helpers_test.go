// What tests ask of API keys and webhooks, in their own tests and in those of other parts. Nothing here names the
// module's code, so that those tests build where it is taken out; they ask only where `has("integrations")`.
package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// program is something that calls the API with a key: no cookies, and none of what a browser adds.
type program struct {
	t    *testing.T
	site site
	key  string
	// ip is the address it calls from.
	ip string
}

func (s site) program(t *testing.T, key string) program {
	return program{t: t, site: s, key: key, ip: "203.0.113.50"}
}

func (p program) call(method, path string, body any) reply {
	p.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			p.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, p.site.url+path, reader)
	if err != nil {
		p.t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Authorization", "Bearer "+p.key)
	bare := p.site.browser(p.t)
	bare.ip = p.ip
	return bare.send(request)
}

func (p program) get(path string) reply { p.t.Helper(); return p.call(http.MethodGet, path, nil) }

type keyView struct {
	Items []struct {
		ID            uuid.UUID
		Name, Prefix  string
		Permissions   []string
		RatePerMinute int
		Status        string
		CreatedBy     string
		LastUsedAt    *string
	}
	Permissions []struct {
		Permission, Label string
		Grantable         bool
	}
}

func (v keyView) grantable() []string {
	out := []string{}
	for _, p := range v.Permissions {
		if p.Grantable {
			out = append(out, p.Permission)
		}
	}
	return out
}

func keysOf(team uuid.UUID, rest ...string) string {
	return at(team, "/api-keys"+strings.Join(rest, ""))
}

func (b *browser) keys(team uuid.UUID) keyView {
	b.t.Helper()
	var v keyView
	b.want(200, b.get(keysOf(team))).into(b.t, &v)
	return v
}

func newKey(name string, permissions []string, extra ...object) object {
	body := object{"name": name, "permissions": permissions, "expiresInDays": 30, "currentPassword": password}
	for _, e := range extra {
		for k, v := range e {
			body[k] = v
		}
	}
	return body
}

// makeKey makes a key and returns it.
func (b *browser) makeKey(team uuid.UUID, name string, permissions []string, extra ...object) string {
	b.t.Helper()
	var made struct{ Secret string }
	b.want(201, b.post(keysOf(team), newKey(name, permissions, extra...))).into(b.t, &made)
	return made.Secret
}

func refusedKey(t *testing.T, r reply, status int, words string) {
	t.Helper()
	if r.status != status || !strings.Contains(r.body.Error.Message, words) {
		t.Errorf("%d %s, want %d %q", r.status, r.raw, status, words)
	}
}

type delivered struct {
	header http.Header
	body   []byte
}

// receiver stands in for the system a team sends its events to.
type receiver struct {
	*httptest.Server
	mu     sync.Mutex
	got    []delivered
	answer int
}

func (r *receiver) took() []delivered {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.got
	r.got = nil
	return got
}

func (r *receiver) respond(status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answer = status
}

// hooked is an installation that may send to this machine, and something here to receive.
func hooked(t *testing.T) (acme, *receiver) {
	t.Helper()
	to := &receiver{answer: http.StatusOK}
	to.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		to.mu.Lock()
		defer to.mu.Unlock()
		to.got = append(to.got, delivered{r.Header.Clone(), body})
		if to.answer == http.StatusFound {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(to.answer)
		_, _ = w.Write([]byte("a secret the receiver holds"))
	}))
	t.Cleanup(to.Close)
	a := withAcmeOn(t, func(w *world, _ string) { w.infra.Config.WebhooksAllowPrivate = true })
	return a, to
}

// send has the worker send what is due to webhooks.
func (a acme) send(t *testing.T) {
	t.Helper()
	a.runJob(t, "webhooks")
}

func hooksOf(team uuid.UUID, rest ...string) string {
	return at(team, "/webhooks"+strings.Join(rest, ""))
}

type hookView struct {
	Items []struct {
		ID      uuid.UUID
		URL     string
		Events  []string
		Enabled bool
		Stopped bool
		KeptBy  string
	}
	Events []string
}

func (b *browser) hooks(team uuid.UUID) hookView {
	b.t.Helper()
	var v hookView
	b.want(200, b.get(hooksOf(team))).into(b.t, &v)
	return v
}

func newHook(url string, events []string) object {
	return object{"url": url, "events": events, "currentPassword": password}
}

func (b *browser) addHook(team uuid.UUID, url string, events ...string) (uuid.UUID, string) {
	b.t.Helper()
	var made struct{ Secret string }
	b.want(201, b.post(hooksOf(team), newHook(url, events))).into(b.t, &made)
	for _, hook := range b.hooks(team).Items {
		if hook.URL == url {
			return hook.ID, made.Secret
		}
	}
	b.t.Fatal("not listed")
	return uuid.Nil, ""
}

type deliveriesView struct {
	Total int
	Items []struct {
		ID             uuid.UUID
		Event, Status  string
		Attempts       int
		ResponseStatus *int
		LastError      string
		Payload        json.RawMessage
		NextAttemptAt  *time.Time
	}
}

func (b *browser) deliveries(team, hook uuid.UUID) deliveriesView {
	b.t.Helper()
	var v deliveriesView
	b.want(200, b.get(hooksOf(team, "/", hook.String(), "/deliveries"))).into(b.t, &v)
	return v
}

// runJob does one of the jobs a module gives the worker.
func (w world) runJob(t *testing.T, name string) {
	t.Helper()
	for _, part := range w.modules.Added {
		for _, job := range part.Jobs {
			if job.Name == name {
				if err := job.Run(context.Background()); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
	}
	t.Fatalf("no module gives the worker a job called %q", name)
}
