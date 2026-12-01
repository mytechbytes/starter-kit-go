package security

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestSigner(t *testing.T) {
	signer := Signer{Key: []byte("0123456789abcdef0123456789abcdef")}
	user, session := uuid.New(), uuid.New()
	token, err := signer.Sign(user, session, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	gotUser, gotSession, err := signer.Verify(token)
	if err != nil || gotUser != user || gotSession != session {
		t.Fatalf("%v %v %v", gotUser, gotSession, err)
	}

	expired, _ := signer.Sign(user, session, time.Now().Add(-time.Second))
	other, _ := Signer{Key: []byte("another key another key another!")}.Sign(user, session, time.Now().Add(time.Minute))
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": user, "sid": session, "iss": issuer, "aud": issuer, "exp": time.Now().Add(time.Minute).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	endless, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": user, "sid": session, "iss": issuer, "aud": issuer}).SignedString(signer.Key)
	for name, bad := range map[string]string{"expired": expired, "another key": other, "unsigned": unsigned, "without an end": endless, "empty": "", "changed": token + "x"} {
		if _, _, err := signer.Verify(bad); err == nil {
			t.Errorf("a token %s was accepted", name)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string][3]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36":                       {"Chrome", "macOS", "Desktop"},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36 Edg/141.0":                   {"Edge", "Windows", "Desktop"},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1": {"Safari", "iOS", "Mobile"},
		"Mozilla/5.0 (Android 16; Mobile; rv:140.0) Gecko/140.0 Firefox/140.0":                                                                    {"Firefox", "Android", "Mobile"},
		"curl/8.7.1": {"", "", ""},
	}
	for agent, want := range cases {
		d := Describe(agent)
		if got := [3]string{d.Browser, d.OS, d.Kind}; got != want {
			t.Errorf("Describe(%q) = %v, want %v", agent, got, want)
		}
	}
}

func TestMatchingCodes(t *testing.T) {
	// RFC 6238's SHA-1 test key, "12345678901234567890", whose code at 59 seconds ends 287082.
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	at := time.Unix(59, 0)
	if step, ok := matching(secret, "287082", at); !ok || step != 1 {
		t.Errorf("step %d, %v", step, ok)
	}
	for _, offset := range []time.Duration{-30 * time.Second, 30 * time.Second} {
		if step, ok := matching(secret, "287082", at.Add(offset)); !ok || step != 1 {
			t.Errorf("a clock %s out: step %d, %v", offset, step, ok)
		}
	}
	for _, c := range []struct {
		code string
		at   time.Time
	}{{"287082", at.Add(61 * time.Second)}, {"000000", at}, {"", at}, {"28708", at}} {
		if _, ok := matching(secret, c.code, c.at); ok {
			t.Errorf("%q at %v was accepted", c.code, c.at.Unix())
		}
	}
}

func TestRecoveryCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		code, err := newRecoveryCode()
		if err != nil || len(code) != 11 || code[5] != '-' || strings.ContainsAny(code, "0o1li") {
			t.Fatalf("%q %v", code, err)
		}
		seen[code] = true
	}
	if len(seen) != 100 {
		t.Error("codes repeat")
	}
	if tidy("  ABCDE-fghjk ") != "abcdefghjk" || tidy("123 456") != "123456" {
		t.Error("typing is not forgiven")
	}
}
