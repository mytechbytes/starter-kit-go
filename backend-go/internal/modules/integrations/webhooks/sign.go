package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// SignatureHeader carries the time a delivery was signed and its signature: "t=<seconds>,v1=<hex>".
const SignatureHeader = "Webhook-Signature"

// Sign signs a body as sent at a moment: HMAC-SHA256, keyed with the whole secret as it is written, of the time in
// seconds, a full stop and the body.
func Sign(secret string, at time.Time, body []byte) string {
	seconds := strconv.FormatInt(at.Unix(), 10)
	return "t=" + seconds + ",v1=" + hex.EncodeToString(mac(secret, seconds, body))
}

func mac(secret, seconds string, body []byte) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(seconds + "."))
	h.Write(body)
	return h.Sum(nil)
}

// ErrSignature means a delivery was not signed with the secret, or too long ago.
var ErrSignature = errors.New("the delivery's signature does not hold")

// Verify is what a receiver does: the header must name a time within tolerance of now, and a signature of that time and
// the body made with the secret.
func Verify(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	var seconds string
	var signatures [][]byte
	for _, part := range strings.Split(header, ",") {
		name, value, _ := strings.Cut(part, "=")
		switch name {
		case "t":
			seconds = value
		case "v1":
			if signature, err := hex.DecodeString(value); err == nil {
				signatures = append(signatures, signature)
			}
		}
	}
	sent, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || now.Sub(time.Unix(sent, 0)).Abs() > tolerance {
		return ErrSignature
	}
	want := mac(secret, seconds, body)
	for _, signature := range signatures {
		if hmac.Equal(signature, want) {
			return nil
		}
	}
	return ErrSignature
}
