package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/requestmeta"
)

var (
	quiet     = slog.New(slog.NewTextHandler(io.Discard, nil))
	responder = httpx.Responder{Logger: quiet}
	ok        = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
)

const origin = "https://app.example.com"

func TestCrossOrigin(t *testing.T) {
	protect, err := CrossOrigin(responder, origin)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"reading needs nothing", "GET", nil, 204},
		{"change from the app", "POST", map[string]string{"Origin": origin, CSRFHeader: "XMLHttpRequest", "Sec-Fetch-Site": "same-origin"}, 204},
		{"change through a proxy that renames the host", "PATCH", map[string]string{"Origin": origin, CSRFHeader: "XMLHttpRequest"}, 204},
		{"change without the header", "POST", map[string]string{"Origin": origin}, 403},
		{"change from another site", "POST", map[string]string{"Origin": "https://evil.example", CSRFHeader: "XMLHttpRequest"}, 403},
		{"change the browser calls cross-site", "DELETE", map[string]string{"Sec-Fetch-Site": "cross-site", CSRFHeader: "XMLHttpRequest"}, 403},
		{"a program, not a browser", "PUT", map[string]string{CSRFHeader: "script"}, 204},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://api.internal/api/v1/x", nil)
			for name, value := range c.headers {
				r.Header.Set(name, value)
			}
			w := httptest.NewRecorder()
			protect(ok).ServeHTTP(w, r)
			if w.Code != c.want {
				t.Errorf("status = %d, want %d: %s", w.Code, c.want, w.Body)
			}
		})
	}
}

func TestRecoverHidesDetail(t *testing.T) {
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("secret detail") })
	w := httptest.NewRecorder()
	Recover(responder)(boom).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, "secret") || !strings.Contains(body, `"code":"internal_error"`) {
		t.Errorf("body = %s", body)
	}
}

func TestClientIP(t *testing.T) {
	seen := func(trusted []string, remote, forwarded string) string {
		var got string
		h := ClientIP(trusted)(RequestMeta(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = requestmeta.From(r.Context()).IP.String()
		})))
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", forwarded)
		h.ServeHTTP(httptest.NewRecorder(), r)
		return got
	}
	if got := seen(nil, "203.0.113.9:4000", "1.2.3.4"); got != "203.0.113.9" {
		t.Errorf("without a trusted proxy the header is ignored; got %s", got)
	}
	if got := seen([]string{"10.0.0.0/8"}, "203.0.113.9:4000", "1.2.3.4"); got != "203.0.113.9" {
		t.Errorf("a stranger's header is ignored; got %s", got)
	}
	if got := seen([]string{"10.0.0.0/8"}, "10.0.0.2:4000", "6.6.6.6, 198.51.100.7"); got != "198.51.100.7" {
		t.Errorf("the address the proxy saw is used; got %s", got)
	}
}
