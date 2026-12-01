package auth

import (
	"errors"
	"regexp"
	"testing"

	"starterkit/internal/platform/config"
)

func TestParsePhone(t *testing.T) {
	anywhere := config.SMS{DefaultCountry: "IN"}
	for _, c := range []struct{ number, country, want string }{
		{"98765 43210", "", "+919876543210"},
		{"+91 98765-43210", "US", "+919876543210"},
		{"(201) 555-0123", "US", "+12015550123"},
		{"07400 123456", "gb", "+447400123456"},
	} {
		got, err := parsePhone(c.number, c.country, anywhere)
		if err != nil || got != c.want {
			t.Errorf("parsePhone(%q, %q) = %q, %v; want %q", c.number, c.country, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "12345", "phone", "+99 999", "020 7946 0000"} {
		if got, err := parsePhone(bad, "GB", anywhere); err == nil {
			t.Errorf("parsePhone(%q) = %q, want an error", bad, got)
		}
	}
	onlyIndia := config.SMS{DefaultCountry: "IN", AllowedCountries: []string{"IN"}}
	if _, err := parsePhone("+447400123456", "", onlyIndia); !errors.Is(err, errPhoneCountry) {
		t.Errorf("a number elsewhere: %v", err)
	}
	if got := Countries(onlyIndia); len(got) != 1 || got[0] != (Country{Code: "IN", DialCode: "+91"}) {
		t.Errorf("countries = %v", got)
	}
	if got := Countries(anywhere); len(got) < 200 {
		t.Errorf("only %d countries", len(got))
	}
}

func TestNewCode(t *testing.T) {
	six := regexp.MustCompile(`^\d{6}$`)
	seen := map[string]bool{}
	for range 50 {
		code, err := newCode()
		if err != nil || !six.MatchString(code) {
			t.Fatalf("code %q, %v", code, err)
		}
		seen[code] = true
	}
	if len(seen) < 45 {
		t.Errorf("codes repeat: %d different of 50", len(seen))
	}
}

func TestSafeNext(t *testing.T) {
	for _, bad := range []string{"", "https://evil.example", "//evil.example", "/\\evil.example", "users", "/a\r\nSet-Cookie: x", "/" + string(make([]byte, 600))} {
		if got := SafeNext(bad); got != "/" {
			t.Errorf("SafeNext(%q) = %q", bad, got)
		}
	}
	if got := SafeNext("/users?status=invited"); got != "/users?status=invited" {
		t.Errorf("got %q", got)
	}
}
