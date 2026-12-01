package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func bytesOf(t *testing.T, text string) []byte {
	t.Helper()
	out, err := decode(text)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The worked example of RFC 8291, appendix A: the same keys and salt must give the same bytes.
func TestEncryptsAsTheStandardShows(t *testing.T) {
	from, err := ecdh.P256().NewPrivateKey(bytesOf(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	to := Subscription{
		P256DH: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:   "BTBZMqHH6r4Tts7J_aSIgg",
	}
	key, secret, err := to.keys()
	if err != nil {
		t.Fatal(err)
	}
	got, err := seal([]byte("When I grow up, I want to be a watermelon"), key, secret, from, bytesOf(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_" +
		"yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if encoding.EncodeToString(got) != want {
		t.Errorf("got  %s\nwant %s", encoding.EncodeToString(got), want)
	}
}

// browser is a stand-in for the receiving end.
type browser struct {
	private *ecdh.PrivateKey
	secret  []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	return browser{private, secret}
}

func (b browser) subscription(endpoint string) Subscription {
	return Subscription{Endpoint: endpoint, P256DH: encoding.EncodeToString(b.private.PublicKey().Bytes()), Auth: encoding.EncodeToString(b.secret)}
}

func (b browser) open(t *testing.T, body []byte) string {
	t.Helper()
	salt, length := body[:16], int(body[20])
	sender, err := ecdh.P256().NewPublicKey(body[21 : 21+length])
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.private.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	derive := func(secret, salt []byte, info string, size int) []byte {
		out, err := hkdf.Key(sha256.New, secret, salt, info, size)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	material := derive(shared, b.secret, "WebPush: info\x00"+string(b.private.PublicKey().Bytes())+string(sender.Bytes()), 32)
	block, err := aes.NewCipher(derive(material, salt, "Content-Encoding: aes128gcm\x00", 16))
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gcm.Open(nil, derive(material, salt, "Content-Encoding: nonce\x00", 12), body[21+length:], nil)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(plain), "\x02")
}

func keys(t *testing.T) Keys {
	t.Helper()
	private, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseKeys(private)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSends(t *testing.T) {
	phone, mine := newBrowser(t), keys(t)
	status := http.StatusCreated
	var received []byte
	var headers http.Header
	var host string
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		headers, host = r.Header, r.Host
		w.WriteHeader(status)
	}))
	defer service.Close()
	sender := New(Options{Keys: mine, Subject: "mailto:ops@example.com", Insecure: true})
	to := phone.subscription(service.URL + "/send/secret-token")

	if err := sender.Send(context.Background(), to, []byte(`{"title":"Hello"}`), time.Hour); err != nil {
		t.Fatal(err)
	}
	if got := phone.open(t, received); got != `{"title":"Hello"}` {
		t.Errorf("the browser read %q", got)
	}
	if headers.Get("TTL") != "3600" || headers.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("headers %v", headers)
	}
	// The token is signed by the key the browser was given, and names this service.
	token, key, ok := strings.Cut(strings.TrimPrefix(headers.Get("Authorization"), "vapid t="), ", k=")
	if !ok || key != mine.Public {
		t.Fatalf("authorization %q", headers.Get("Authorization"))
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), bytesOf(t, key))
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return public, nil },
		jwt.WithAudience("http://"+host), jwt.WithSubject("mailto:ops@example.com"), jwt.WithExpirationRequired()); err != nil {
		t.Error(err)
	}

	for answered, want := range map[int]error{http.StatusGone: ErrGone, http.StatusNotFound: ErrGone} {
		status = answered
		if err := sender.Send(context.Background(), to, []byte("x"), time.Hour); !errors.Is(err, want) {
			t.Errorf("%d: %v", answered, err)
		}
	}
	for _, answered := range []int{http.StatusFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
		status = answered
		err := sender.Send(context.Background(), to, []byte("x"), time.Hour)
		if err == nil || errors.Is(err, ErrGone) || strings.Contains(err.Error(), "secret-token") {
			t.Errorf("%d: %v", answered, err)
		}
	}
	service.Close()
	if err := sender.Send(context.Background(), to, []byte("x"), time.Hour); err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("a service that is down: %v", err)
	}
}

func TestRefusesWhatItShouldNotPostTo(t *testing.T) {
	phone := newBrowser(t)
	for _, endpoint := range []string{
		"", "http://push.example.com/x", "ftp://push.example.com/x", "https://", "https://user:pass@push.example.com/x",
		"https://localhost/x", "https://127.0.0.1/x", "https://10.1.2.3/x", "https://169.254.169.254/x", "https://[::1]/x",
		"https://100.64.0.1/x", "https://[::ffff:192.168.0.1]/x", "https://push.example.com/" + strings.Repeat("x", 1000),
	} {
		if err := phone.subscription(endpoint).Check(false); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q was accepted", endpoint)
		}
	}
	good := phone.subscription("https://push.example.com/x")
	if err := good.Check(false); err != nil {
		t.Error(err)
	}
	bad := good
	bad.Auth = "c2hvcnQ"
	if err := bad.Check(false); !errors.Is(err, ErrInvalid) {
		t.Error("a short secret was accepted")
	}
	bad = good
	bad.P256DH = "not a key"
	if err := bad.Check(false); !errors.Is(err, ErrInvalid) {
		t.Error("a bad key was accepted")
	}
}

func TestKeys(t *testing.T) {
	for _, bad := range []string{"", "abc", strings.Repeat("A", 43)} {
		if _, err := ParseKeys(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
