//go:build !fasthash

package security

import (
	"strings"
	"testing"
)

// The cost of a new hash, as built for people to use.
func TestPasswordsAreHashedAtFullCost(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("hash = %q", hash)
	}
}
