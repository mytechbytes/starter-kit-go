package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"starterkit/internal/platform/mail"
)

// site is the application served over HTTP.
type site struct {
	world
	url string
}

// serve starts the server. change may alter what it stands on before the services are made.
func serve(t *testing.T, w world, change ...func(*world, string)) site {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	address := "http://" + server.Listener.Addr().String()
	w.infra.Config.AppOrigin = address
	for _, c := range change {
		c(&w, address)
	}
	w.build(t)
	server.Config.Handler = routerFor(t, w.infra.Config, w.modules, w.infra.Logger)
	server.Start()
	t.Cleanup(server.Close)
	// Stopped before the server, whose closing waits for open streams.
	ctx, stop := context.WithCancel(context.Background())
	var stopped sync.WaitGroup
	stopped.Add(2)
	go func() {
		defer stopped.Done()
		_ = w.modules.Hub.Run(ctx)
	}()
	go func() {
		defer stopped.Done()
		_ = w.modules.Changes.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		stopped.Wait()
	})
	for name, ready := range map[string]<-chan struct{}{"live notifications": w.modules.Hub.Ready(), "news of changes": w.modules.Changes.Ready()} {
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s did not start", name)
		}
	}
	return site{world: w, url: address}
}

// browser keeps cookies as a browser does, and sends what the application's scripts send.
type browser struct {
	t      *testing.T
	site   site
	client *http.Client
	// ip is the address it calls from.
	ip string
	// agent is what it says it is; empty for the client's own word.
	agent string
	// accepts is the language it asks to be answered in.
	accepts string
}

func (s site) browser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, site: s, ip: "198.51.100.10", client: &http.Client{
		Jar: jar,
		// Redirects are looked at, not followed blindly.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type reply struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
	raw     string
	body    struct {
		Status  string
		Session *session
		Error   struct {
			Code, Message string
			Fields        map[string]string
		}
		Email, Purpose, Phone, Method, Provider, FirstName, LastName, URL string
		EmailLocked                                                       bool
	}
}

func (r reply) cookie(name string) *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (b *browser) send(request *http.Request) reply {
	b.t.Helper()
	request.Header.Set("X-Forwarded-For", b.ip)
	if b.agent != "" {
		request.Header.Set("User-Agent", b.agent)
	}
	if b.accepts != "" {
		request.Header.Set("Accept-Language", b.accepts)
	}
	response, err := b.client.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	r := reply{status: response.StatusCode, header: response.Header, cookies: response.Cookies(), raw: string(raw)}
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &r.body); err != nil {
			b.t.Fatalf("%s: %v", raw, err)
		}
	}
	return r
}

func (b *browser) get(path string) reply {
	b.t.Helper()
	request, err := http.NewRequest(http.MethodGet, b.site.url+path, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	return b.send(request)
}

func (b *browser) post(path string, body any) reply {
	b.t.Helper()
	return b.change(http.MethodPost, path, body)
}

func (b *browser) patch(path string, body any) reply {
	b.t.Helper()
	return b.change(http.MethodPatch, path, body)
}

func (b *browser) remove(path string, body any) reply {
	b.t.Helper()
	return b.change(http.MethodDelete, path, body)
}

// upload sends a file as the application's form does.
func (b *browser) upload(path, field string, data []byte) reply {
	b.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(field, "picture.png")
	if err != nil {
		b.t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		b.t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		b.t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, b.site.url+path, &body)
	if err != nil {
		b.t.Fatal(err)
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	request.Header.Set("Origin", b.site.url)
	return b.send(request)
}

// into reads an answer's body.
func (r reply) into(t *testing.T, value any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.raw), value); err != nil {
		t.Fatalf("%s: %v", r.raw, err)
	}
}

func (b *browser) change(method, path string, body any) reply {
	b.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			b.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, b.site.url+path, reader)
	if err != nil {
		b.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	request.Header.Set("Origin", b.site.url)
	return b.send(request)
}

// want fails the test unless the answer has this status, and returns it.
func (b *browser) want(status int, r reply) reply {
	b.t.Helper()
	if r.status != status {
		b.t.Fatalf("status = %d, want %d: %s", r.status, status, r.raw)
	}
	return r
}

func (b *browser) signIn(email, pass string) reply {
	b.t.Helper()
	return b.post("/api/v1/auth/login", map[string]any{"email": email, "password": pass})
}

func (b *browser) signedIn() bool {
	b.t.Helper()
	return b.get("/api/v1/auth/me").status == 200
}

// held returns the value of a cookie the browser keeps, as it would send it to path.
func (b *browser) held(path, name string) string {
	u, err := url.Parse(b.site.url + path)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func (b *browser) put(path, name, value string) {
	u, err := url.Parse(b.site.url + path)
	if err != nil {
		b.t.Fatal(err)
	}
	b.client.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: value, Path: path}})
}

// only returns the one message sent.
func (s site) only(t *testing.T) mail.Message {
	t.Helper()
	messages := s.sent(t)
	if len(messages) != 1 {
		t.Fatalf("%d messages sent, want 1: %+v", len(messages), messages)
	}
	return messages[0]
}

var tokenInLink = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

func tokenIn(t *testing.T, m mail.Message) string {
	t.Helper()
	found := tokenInLink.FindStringSubmatch(m.Text)
	if found == nil {
		t.Fatalf("no link in %q", m.Text)
	}
	return found[1]
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

type object = map[string]any
