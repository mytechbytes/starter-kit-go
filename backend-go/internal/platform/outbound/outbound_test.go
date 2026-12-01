package outbound

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRefusesWhatShouldNotBeCalled(t *testing.T) {
	for _, address := range []string{
		"", " https://example.com", "http://example.com/x", "ftp://example.com/x", "https://", "https://user:pass@example.com/x",
		"https://example.com/x#part", "https://localhost/x", "https://LOCALHOST./x", "https://api.localhost/x", "https://127.0.0.1/x",
		"https://10.1.2.3/x", "https://169.254.169.254/x", "https://[::1]/x", "https://100.64.0.1/x", "https://[::ffff:192.168.0.1]/x",
		"https://[fd00::1]/x", "https://0.0.0.0/x", "https://example.com/" + strings.Repeat("x", 1000),
	} {
		if _, err := Check(address, false); !errors.Is(err, ErrRefused) {
			t.Errorf("%q was accepted", address)
		}
	}
	for _, address := range []string{"https://example.com/x?y=1", "https://example.com:8443/", "https://93.184.215.14/"} {
		if _, err := Check(address, false); err != nil {
			t.Errorf("%q: %v", address, err)
		}
	}
	if _, err := Check("http://localhost:9/x", true); err != nil {
		t.Error(err)
	}
	if _, err := Check("file:///etc/passwd", true); err == nil {
		t.Error("not even a developer's machine is read this way")
	}
	// A name that looks public but leads to this machine is refused on connecting.
	for _, address := range []string{"127.0.0.1:443", "192.168.1.1:443", "[fd00::1]:443", "0.0.0.0:443", "nonsense"} {
		if err := refusePrivate("tcp", address, nil); !errors.Is(err, ErrRefused) {
			t.Errorf("%s was connected to", address)
		}
	}
	if err := refusePrivate("tcp", "93.184.215.14:443", nil); err != nil {
		t.Error(err)
	}
}

func TestTheClientStaysOutAndFollowsNothing(t *testing.T) {
	var asked int
	here := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer here.Close()
	if _, err := Client(time.Second, false).Get(here.URL); !errors.Is(err, ErrRefused) || asked != 0 {
		t.Errorf("this machine was called: %v", err)
	}
	response, err := Client(time.Second, true).Get(here.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusFound || asked != 1 {
		t.Errorf("%d after %d requests", response.StatusCode, asked)
	}
}
