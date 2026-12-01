// Package push sends notifications to browsers by the Web Push protocol: the message is encrypted for the one browser
// (RFC 8291), and the push service is shown who is sending (VAPID, RFC 8292).
//
// A subscription's address is chosen by whoever registers it, and this server posts to it, so it is called as package
// outbound allows.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"starterkit/internal/platform/outbound"
)

// Subscription is where one browser is reached, as the browser gave it.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	// P256DH is the browser's public key and Auth a secret it made, both in unpadded base64url.
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

var (
	// ErrGone means the push service no longer knows the subscription: it should be forgotten.
	ErrGone = errors.New("the browser's subscription no longer exists")
	// ErrInvalid means a subscription cannot be used.
	ErrInvalid = errors.New("not a usable push subscription")
)

const (
	recordSize = 4096
	// MaxPayload is what fits in one record with its header, padding mark and tag.
	MaxPayload = 3000
	tokenLife  = 12 * time.Hour
)

var encoding = base64.RawURLEncoding

// decode reads base64url with or without padding: browsers differ.
func decode(text string) ([]byte, error) { return encoding.DecodeString(strings.TrimRight(text, "=")) }

// keys returns the subscription's key and secret.
func (s Subscription) keys() (*ecdh.PublicKey, []byte, error) {
	point, err := decode(s.P256DH)
	if err != nil {
		return nil, nil, ErrInvalid
	}
	public, err := ecdh.P256().NewPublicKey(point)
	if err != nil {
		return nil, nil, ErrInvalid
	}
	secret, err := decode(s.Auth)
	if err != nil || len(secret) != 16 {
		return nil, nil, ErrInvalid
	}
	return public, secret, nil
}

// Check reports ErrInvalid for a subscription that could not be sent to. Insecure allows plain http, for a stand-in
// on a developer's machine.
func (s Subscription) Check(insecure bool) error {
	if _, err := outbound.Check(s.Endpoint, insecure); err != nil {
		return ErrInvalid
	}
	_, _, err := s.keys()
	return err
}

// Keys identify this application to push services. The public one is given to browsers when they subscribe.
type Keys struct {
	private *ecdsa.PrivateKey
	// Public is the uncompressed point in unpadded base64url.
	Public string
}

// ParseKeys reads a private key: 32 bytes in unpadded base64url, as NewKey makes.
func ParseKeys(private string) (Keys, error) {
	raw, err := decode(private)
	if err != nil || len(raw) != 32 {
		return Keys{}, errors.New("a push key is 32 bytes in base64url")
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return Keys{}, fmt.Errorf("push key: %w", err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		return Keys{}, fmt.Errorf("push key: %w", err)
	}
	return Keys{private: key, Public: encoding.EncodeToString(point)}, nil
}

// NewKey makes a private key.
func NewKey() (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	raw, err := key.Bytes()
	if err != nil {
		return "", err
	}
	return encoding.EncodeToString(raw), nil
}

// authorization is the header that shows who sends to the service behind an address.
func (k Keys) authorization(endpoint *url.URL, subject string, now time.Time) (string, error) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"aud": endpoint.Scheme + "://" + endpoint.Host, "exp": now.Add(tokenLife).Unix(), "sub": subject,
	}).SignedString(k.private)
	if err != nil {
		return "", fmt.Errorf("sign push token: %w", err)
	}
	return "vapid t=" + token + ", k=" + k.Public, nil
}

// seal encrypts a message for a browser, with a key pair and salt used once.
func seal(plain []byte, to *ecdh.PublicKey, secret []byte, from *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	shared, err := from.ECDH(to)
	if err != nil {
		return nil, err
	}
	sender := from.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(to.Bytes()) + string(sender)
	material, err := hkdf.Key(sha256.New, shared, secret, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// salt, record size, length of the sender's key, the key, then the one record; 2 marks it as the last.
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(sender)))
	out = append(out, sender...)
	return gcm.Seal(out, nonce, append(append([]byte{}, plain...), 2), nil), nil
}

// Sender sends a message to a browser.
type Sender interface {
	// Send keeps the message at the push service for at most keep. ErrGone and ErrInvalid are final.
	Send(ctx context.Context, to Subscription, payload []byte, keep time.Duration) error
	// PublicKey is what a browser subscribes with.
	PublicKey() string
}

// Service sends through the push services browsers name.
type Service struct {
	keys     Keys
	subject  string
	insecure bool
	client   *http.Client
}

// Options say how to send.
type Options struct {
	Keys Keys
	// Subject is how a push service reaches whoever runs this: "mailto:…" or an https address.
	Subject string
	// Insecure allows plain http and private addresses: for a stand-in while developing, never in production.
	Insecure bool
}

// New returns a Service.
func New(o Options) *Service {
	return &Service{keys: o.Keys, subject: o.Subject, insecure: o.Insecure, client: outbound.Client(10*time.Second, o.Insecure)}
}

// PublicKey implements Sender.
func (s *Service) PublicKey() string { return s.keys.Public }

// Send implements Sender. No error it returns holds the subscription's address, which works like a password.
func (s *Service) Send(ctx context.Context, to Subscription, payload []byte, keep time.Duration) error {
	if err := to.Check(s.insecure); err != nil {
		return err
	}
	if len(payload) > MaxPayload {
		return fmt.Errorf("%w: the message is too long", ErrInvalid)
	}
	key, secret, err := to.keys()
	if err != nil {
		return err
	}
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	body, err := seal(payload, key, secret, once, salt)
	if err != nil {
		return fmt.Errorf("encrypt push message: %w", err)
	}
	address, err := url.Parse(to.Endpoint)
	if err != nil {
		return ErrInvalid
	}
	authorization, err := s.keys.authorization(address, s.subject, time.Now())
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, to.Endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrInvalid
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Content-Encoding", "aes128gcm")
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("TTL", strconv.Itoa(int(keep.Seconds())))
	response, err := s.client.Do(request)
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		if errors.Is(err, outbound.ErrRefused) {
			return fmt.Errorf("%w: its address leads into a private network", ErrInvalid)
		}
		return fmt.Errorf("reach the push service %s: %w", address.Host, err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return ErrGone
	case response.StatusCode < 200 || response.StatusCode > 299:
		return fmt.Errorf("the push service %s answered %d", address.Host, response.StatusCode)
	}
	return nil
}
