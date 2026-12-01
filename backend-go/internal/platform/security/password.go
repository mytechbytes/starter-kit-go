// Package security hashes passwords.
package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters, with the cost in cost.go. Each hash records its own, so they can be raised without invalidating
// stored passwords.
const (
	threads   = 2
	saltBytes = 16
	keyBytes  = 32
)

// Password length bounds, the same as the screens ask for.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

var errMalformed = errors.New("stored password hash is malformed")

// Hashing takes 64 MiB each, so only a few run at once; a burst of sign-ins must not exhaust memory.
var slots = make(chan struct{}, max(2, runtime.NumCPU()/threads))

func derive(password string, salt []byte, time, memory uint32, parallel uint8, length uint32) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(password), salt, time, memory, parallel, length)
}

// HashPassword returns a hash in the standard $argon2id$ form, with a new random salt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("make salt: %w", err)
	}
	key := derive(password, salt, iterations, memoryKiB, threads, keyBytes)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, iterations, threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password produced encoded.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformed
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformed
	}
	var memory, time uint32
	var parallel uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &parallel); err != nil || time == 0 || parallel == 0 || memory > 1<<20 {
		return false, errMalformed
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errMalformed
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false, errMalformed
	}
	got := derive(password, salt, time, memory, parallel, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
