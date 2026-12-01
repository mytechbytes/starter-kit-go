package app_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"starterkit/internal/modules/auth/providers"
	"starterkit/internal/platform/config"
)

const (
	clientID     = "app-client"
	clientSecret = "app-secret"
	tenantA      = "11111111-1111-1111-1111-111111111111"
)

// standIn plays Google, Microsoft and Apple: it describes itself, sends the browser back with a code, and exchanges
// the code for a signed identity token, checking what a real provider checks.
type standIn struct {
	t        *testing.T
	url      string
	key      *rsa.PrivateKey
	appleKey *ecdsa.PrivateKey

	mu     sync.Mutex
	visits map[string]url.Values // by code: what the browser was sent with
	// person is who signs in next: claims to put in the token. Set "sub".
	person jwt.MapClaims
	// spoil changes the token after it is made as it should be.
	spoil func(jwt.MapClaims)
	// signWith, if set, signs the token with a key the provider does not publish.
	signWith *rsa.PrivateKey
}

func newStandIn(t *testing.T) *standIn {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	appleKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &standIn{t: t, key: key, appleKey: appleKey, visits: map[string]url.Values{}}
	server := httptest.NewServer(p)
	p.url = server.URL
	t.Cleanup(server.Close)
	return p
}

// connect has the application use the stand-in for all three providers.
func (p *standIn) connect(w *world, _ string) {
	w.infra.Providers = providers.Configured(config.Providers{
		Google:    &config.OAuthClient{ClientID: clientID, ClientSecret: clientSecret},
		Microsoft: &config.MicrosoftClient{OAuthClient: config.OAuthClient{ClientID: clientID, ClientSecret: clientSecret}, Tenant: "common"},
		Apple:     &config.AppleClient{ClientID: clientID, TeamID: "TEAM", KeyID: "KEY", PrivateKey: p.appleKey},
	}, providers.Addresses{Google: p.url + "/google", Microsoft: p.url + "/microsoft", Apple: p.url + "/apple"})
}

func (p *standIn) is(claims jwt.MapClaims) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.person = claims
}

func (p *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	base := p.url + "/" + name
	issuer := base
	if name == "microsoft" {
		// The address names a group of tenants; the description names the pattern their issuers follow.
		rest = strings.TrimPrefix(rest, "common/v2.0/")
		issuer = base + "/{tenantid}/v2.0"
		base = base + "/common/v2.0"
	}
	switch rest {
	case ".well-known/openid-configuration":
		writeJSON(w, map[string]any{
			"issuer": issuer, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token",
			"jwks_uri": base + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
		})
	case "keys":
		b64 := base64.RawURLEncoding.EncodeToString
		writeJSON(w, map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "k1",
			"n": b64(p.key.N.Bytes()), "e": b64(big.NewInt(int64(p.key.E)).Bytes()),
		}}})
	case "authorize":
		code := base64.RawURLEncoding.EncodeToString([]byte(time.Now().String() + r.URL.Query().Get("state")))
		p.visits[code] = r.URL.Query()
		w.Header().Set("X-Code", code)
		w.WriteHeader(http.StatusOK)
	case "token":
		p.token(w, r, name)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (p *standIn) token(w http.ResponseWriter, r *http.Request, name string) {
	refuse := func(why string) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": why})
	}
	if err := r.ParseForm(); err != nil {
		refuse("invalid_request")
		return
	}
	visit, known := p.visits[r.PostForm.Get("code")]
	delete(p.visits, r.PostForm.Get("code"))
	challenge := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !known || visit.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) ||
		visit.Get("redirect_uri") != r.PostForm.Get("redirect_uri") {
		refuse("invalid_grant")
		return
	}
	id, secret, basic := r.BasicAuth()
	if basic {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if name == "apple" {
		claims := jwt.RegisteredClaims{}
		token, err := jwt.ParseWithClaims(secret, &claims, func(*jwt.Token) (any, error) { return &p.appleKey.PublicKey, nil },
			jwt.WithValidMethods([]string{"ES256"}), jwt.WithAudience(p.url+"/apple"), jwt.WithIssuer("TEAM"), jwt.WithSubject(clientID), jwt.WithExpirationRequired())
		if err != nil || token.Header["kid"] != "KEY" || id != clientID {
			refuse("invalid_client")
			return
		}
	} else if id != clientID || secret != clientSecret {
		refuse("invalid_client")
		return
	}
	claims := jwt.MapClaims{
		"iss": p.url + "/" + name, "aud": clientID, "nonce": visit.Get("nonce"),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}
	if name == "microsoft" {
		claims["tid"] = tenantA
		claims["iss"] = p.url + "/microsoft/" + tenantA + "/v2.0"
	}
	for k, v := range p.person {
		claims[k] = v
	}
	if p.spoil != nil {
		p.spoil(claims)
	}
	key := p.key
	if p.signWith != nil {
		key = p.signWith
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "k1"
	signed, err := token.SignedString(crypto.Signer(key))
	if err != nil {
		refuse("server_error")
		return
	}
	writeJSON(w, map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": signed})
}

// visit goes to the provider as a browser would, and returns what the provider would send back.
func (b *browser) visit(path string) (state, code string, departure reply) {
	b.t.Helper()
	departure = b.get(path)
	if departure.status != http.StatusSeeOther {
		b.t.Fatalf("%s: %d %s", path, departure.status, departure.raw)
	}
	state, code = b.atProvider(departure.header.Get("Location"))
	return state, code, departure
}

func (b *browser) atProvider(address string) (state, code string) {
	b.t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		b.t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("response_type") != "code" || !strings.Contains(q.Get("scope"), "openid") {
		b.t.Fatalf("the request to the provider is incomplete: %s", address)
	}
	response, err := http.Get(address)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = response.Body.Close()
	return q.Get("state"), response.Header.Get("X-Code")
}

// through goes to a provider and back, and returns where the application then sends the browser.
func (b *browser) through(provider, query string) (location string, r reply) {
	b.t.Helper()
	state, code, _ := b.visit("/api/v1/auth/oauth/" + provider + "/start" + query)
	return b.arrive(provider, state, code)
}

func (b *browser) arrive(provider, state, code string) (string, reply) {
	b.t.Helper()
	r := b.get("/api/v1/auth/oauth/" + provider + "/callback?" + url.Values{"state": {state}, "code": {code}}.Encode())
	if r.status != http.StatusSeeOther {
		b.t.Fatalf("%d %s", r.status, r.raw)
	}
	return strings.TrimPrefix(r.header.Get("Location"), b.site.url), r
}
