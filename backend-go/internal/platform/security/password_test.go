package security

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, "correct") {
		t.Fatalf("hash = %q", hash)
	}
	for password, want := range map[string]bool{"correct horse battery": true, "correct horse batterY": false, "": false} {
		got, err := VerifyPassword(password, hash)
		if err != nil || got != want {
			t.Errorf("VerifyPassword(%q) = %v, %v; want %v", password, got, err, want)
		}
	}
}

func TestSamePasswordHashesDifferently(t *testing.T) {
	first, _ := HashPassword("the same password")
	second, _ := HashPassword("the same password")
	if first == second {
		t.Error("two hashes are equal: the salt is not random")
	}
}

func TestVerifyRefusesMalformedHashes(t *testing.T) {
	for _, hash := range []string{
		"", "plain", "$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$a2V5",
		"$argon2id$v=19$m=65536,t=0,p=2$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=4294967295,t=3,p=2$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdHNhbHQ$",
	} {
		if ok, err := VerifyPassword("anything", hash); ok || err == nil {
			t.Errorf("VerifyPassword accepted %q", hash)
		}
	}
}
