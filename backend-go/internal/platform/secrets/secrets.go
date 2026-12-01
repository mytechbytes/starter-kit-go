// Package secrets makes tokens and protects what must not be stored as it is.
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// NewToken returns 256 random bits in a form safe for addresses and cookies.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is how a token from NewToken is stored. Being random and long, it needs no salt or slow hash.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Derive makes a key for one purpose from the application's secret, so that no key serves two.
func Derive(secret []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, nil, "starterkit/"+purpose, 32)
}

// MAC hashes values that are short or guessable, such as codes and email addresses: without the key the hash cannot be
// searched for.
type MAC struct{ key []byte }

// NewMAC returns a MAC using key.
func NewMAC(key []byte) MAC { return MAC{key: key} }

// Sum hashes the parts, keeping their boundaries.
func (m MAC) Sum(parts ...string) []byte {
	h := hmac.New(sha256.New, m.key)
	for _, part := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part)
	}
	return h.Sum(nil)
}

// Box encrypts with AES-256-GCM. It seals under one key and can open what others sealed, so that the key can be
// changed without losing what is stored.
type Box struct {
	// aeads holds the current key first.
	aeads []cipher.AEAD
}

// NewBox needs keys of 32 bytes: the one to seal under, and any others that may still open what was sealed before.
func NewBox(key []byte, others ...[]byte) (Box, error) {
	var box Box
	for _, key := range append([][]byte{key}, others...) {
		if len(key) != 32 {
			return Box{}, errors.New("an encryption key must be 32 bytes")
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return Box{}, err
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return Box{}, err
		}
		box.aeads = append(box.aeads, aead)
	}
	return box, nil
}

// Seal encrypts plain under the current key, bound to context: it opens only when the same context is given, so a value
// cannot be moved to another record.
func (b Box) Seal(plain, context []byte) []byte { return b.aeads[0].Seal(nil, nil, plain, context) }

// open decrypts what Seal made and says which key did.
func (b Box) open(sealed, context []byte) (plain []byte, key int, err error) {
	for i, aead := range b.aeads {
		// Only the key that sealed a value opens it: the others fail its check of authenticity.
		if plain, err = aead.Open(nil, nil, sealed, context); err == nil {
			return plain, i, nil
		}
	}
	return nil, 0, err
}

// Open decrypts what Seal made, under whichever of the keys it was sealed.
func (b Box) Open(sealed, context []byte) ([]byte, error) {
	plain, _, err := b.open(sealed, context)
	return plain, err
}

// Stored is a sealed value as it is kept: whose record it is in, what it is bound to, and the bytes.
type Stored struct {
	ID             uuid.UUID
	Context, Value []byte
}

// Resealed counts what Reseal did.
type Resealed struct {
	// Moved were sealed again under the current key; Current already were under it.
	Moved, Current int
	// Unreadable are the records none of the keys opens.
	Unreadable []uuid.UUID
}

const resealPage = 200

// Reseal puts every stored value under the current key. page lists, in the order of their ids, the values after one;
// replace stores a new value where the old one still is, and reports whether it was: one that changed or went meanwhile
// is left as it is. It may be run again.
func (b Box) Reseal(
	ctx context.Context,
	page func(ctx context.Context, after uuid.UUID, limit int) ([]Stored, error),
	replace func(ctx context.Context, old Stored, value []byte) (bool, error),
) (Resealed, error) {
	var done Resealed
	after := uuid.Nil
	for {
		values, err := page(ctx, after, resealPage)
		if err != nil {
			return done, err
		}
		for _, stored := range values {
			after = stored.ID
			plain, key, err := b.open(stored.Value, stored.Context)
			switch {
			case err != nil:
				done.Unreadable = append(done.Unreadable, stored.ID)
			case key == 0:
				done.Current++
			default:
				moved, err := replace(ctx, stored, b.Seal(plain, stored.Context))
				if err != nil {
					return done, err
				}
				if moved {
					done.Moved++
				}
			}
		}
		if len(values) < resealPage {
			return done, nil
		}
	}
}
