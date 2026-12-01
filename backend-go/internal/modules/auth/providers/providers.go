// Package providers connects to Google, Microsoft and Apple over OpenID Connect (authorization code with PKCE and a
// nonce). Another provider is one more constructor.
package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"

	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/security"
	"starterkit/internal/platform/config"
)

// Addresses are where the providers are. Tests point them at a stand-in.
type Addresses struct {
	Google    string
	Microsoft string // without the tenant
	Apple     string
}

// Real are the providers' own addresses.
var Real = Addresses{
	Google:    "https://accounts.google.com",
	Microsoft: "https://login.microsoftonline.com",
	Apple:     "https://appleid.apple.com",
}

// Configured returns the providers that have credentials.
func Configured(c config.Providers, at Addresses) []auth.Provider {
	var out []auth.Provider
	if c.Google != nil {
		out = append(out, google(*c.Google, at.Google))
	}
	if c.Microsoft != nil {
		out = append(out, microsoft(*c.Microsoft, at.Microsoft))
	}
	if c.Apple != nil {
		out = append(out, apple(*c.Apple, at.Apple))
	}
	return out
}

// claims are what is read from an identity token. Providers write booleans as booleans or as words.
type claims struct {
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"`
	// DomainVerified is Microsoft's optional claim that the tenant owns the address's domain.
	DomainVerified any    `json:"xms_edov"`
	TenantID       string `json:"tid"`
	GivenName      string `json:"given_name"`
	FamilyName     string `json:"family_name"`
	Name           string `json:"name"`
}

func isTrue(value any) bool { return value == true || value == "true" || value == "1" }

type provider struct {
	method   security.Method
	clientID string
	secret   func() (string, error)
	scopes   []string
	extra    []oauth2.AuthCodeOption
	formPost bool
	style    oauth2.AuthStyle
	// discovery is where the provider describes itself; expected is the issuer that description names.
	discovery, expected string
	// issuer checks a token's issuer where it is not one fixed address.
	issuer   func(tokenIssuer string, c claims) error
	verified func(claims) bool
	client   *http.Client

	mu    sync.Mutex
	found *oidc.Provider
}

func newProvider(p *provider) *provider {
	p.client = &http.Client{Timeout: 15 * time.Second}
	return p
}

func google(c config.OAuthClient, address string) *provider {
	return newProvider(&provider{
		method: security.Google, clientID: c.ClientID, secret: func() (string, error) { return c.ClientSecret, nil },
		scopes: []string{oidc.ScopeOpenID, "email", "profile"}, discovery: address, expected: address,
		extra:    []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("prompt", "select_account")},
		verified: func(c claims) bool { return isTrue(c.EmailVerified) },
	})
}

// consumerTenant is the tenant every personal Microsoft account belongs to.
const consumerTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"

func microsoft(c config.MicrosoftClient, address string) *provider {
	issuerOf := func(tenant string) string { return address + "/" + tenant + "/v2.0" }
	p := &provider{
		method: security.Microsoft, clientID: c.ClientID, secret: func() (string, error) { return c.ClientSecret, nil },
		scopes: []string{oidc.ScopeOpenID, "email", "profile"}, discovery: issuerOf(c.Tenant), expected: issuerOf(c.Tenant),
		extra: []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("prompt", "select_account")},
		// A tenant's administrator can put any address in the email claim. It counts only with the domain's proof.
		verified: func(c claims) bool { return isTrue(c.DomainVerified) },
	}
	switch c.Tenant {
	case "common", "organizations":
		p.expected = issuerOf("{tenantid}")
	case "consumers":
		p.expected = issuerOf(consumerTenant)
	default:
		return newProvider(p) // one tenant: its issuer is fixed
	}
	// With many tenants, each token names its own, and the issuer must be that tenant's.
	tenant := c.Tenant
	p.issuer = func(tokenIssuer string, c claims) error {
		if c.TenantID == "" || strings.ContainsAny(c.TenantID, "/?#") || tokenIssuer != issuerOf(c.TenantID) {
			return errors.New("the token's issuer is not its tenant's")
		}
		if (tenant == "organizations" && c.TenantID == consumerTenant) || (tenant == "consumers" && c.TenantID != consumerTenant) {
			return errors.New("this kind of Microsoft account may not sign in here")
		}
		return nil
	}
	return newProvider(p)
}

func apple(c config.AppleClient, address string) *provider {
	return newProvider(&provider{
		method: security.Apple, clientID: c.ClientID, discovery: address, expected: address,
		scopes: []string{oidc.ScopeOpenID, "email", "name"},
		// Asking for the name or address requires the answer to be posted.
		extra: []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("response_mode", "form_post")}, formPost: true,
		style: oauth2.AuthStyleInParams,
		// Apple's client secret is a short-lived token signed with the application's key.
		secret: func() (string, error) {
			now := time.Now()
			token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
				Issuer: c.TeamID, Subject: c.ClientID, Audience: jwt.ClaimStrings{address},
				IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(5 * time.Minute)),
			})
			token.Header["kid"] = c.KeyID
			return token.SignedString(c.PrivateKey)
		},
		verified: func(c claims) bool { return isTrue(c.EmailVerified) },
	})
}

// Method implements auth.Provider.
func (p *provider) Method() security.Method { return p.method }

// FormPost implements auth.Provider.
func (p *provider) FormPost() bool { return p.formPost }

// discover reads the provider's description the first time it is needed, so that the server starts without reaching
// anyone, and keeps it. A failure is tried again next time.
func (p *provider) discover() (*oidc.Provider, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.found != nil {
		return p.found, nil
	}
	// The keys are fetched later with this context, so it must outlive the request that is waiting now.
	ctx := oidc.ClientContext(context.Background(), p.client)
	if p.expected != p.discovery {
		ctx = oidc.InsecureIssuerURLContext(ctx, p.expected)
	}
	found, err := oidc.NewProvider(ctx, p.discovery)
	if err != nil {
		return nil, fmt.Errorf("reach %s: %w", p.method, err)
	}
	p.found = found
	return found, nil
}

func (p *provider) config(found *oidc.Provider, secret, redirect string) *oauth2.Config {
	endpoint := found.Endpoint()
	if p.style != oauth2.AuthStyleAutoDetect {
		endpoint.AuthStyle = p.style
	}
	return &oauth2.Config{
		ClientID: p.clientID, ClientSecret: secret, Endpoint: endpoint, RedirectURL: redirect, Scopes: slices.Clone(p.scopes),
	}
}

// AuthURL implements auth.Provider.
func (p *provider) AuthURL(_ context.Context, state, nonce, verifier, redirect string) (string, error) {
	found, err := p.discover()
	if err != nil {
		return "", err
	}
	options := append([]oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}, p.extra...)
	return p.config(found, "", redirect).AuthCodeURL(state, options...), nil
}

// Exchange implements auth.Provider.
func (p *provider) Exchange(ctx context.Context, code, nonce, verifier, redirect string) (auth.ExternalIdentity, error) {
	none := auth.ExternalIdentity{}
	found, err := p.discover()
	if err != nil {
		return none, err
	}
	secret, err := p.secret()
	if err != nil {
		return none, fmt.Errorf("client secret: %w", err)
	}
	ctx = oidc.ClientContext(ctx, p.client)
	token, err := p.config(found, secret, redirect).Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return none, fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return none, errors.New("the answer holds no identity token")
	}
	// Signature, audience and dates are always checked; the issuer by the library or by p.issuer.
	checked, err := found.Verifier(&oidc.Config{ClientID: p.clientID, SkipIssuerCheck: p.issuer != nil}).Verify(ctx, raw)
	if err != nil {
		return none, fmt.Errorf("check identity token: %w", err)
	}
	if checked.Nonce != nonce {
		return none, errors.New("the identity token answers another request")
	}
	var c claims
	if err := checked.Claims(&c); err != nil {
		return none, fmt.Errorf("read identity token: %w", err)
	}
	if p.issuer != nil {
		if err := p.issuer(checked.Issuer, c); err != nil {
			return none, err
		}
	}
	if checked.Subject == "" {
		return none, errors.New("the identity token names nobody")
	}
	identity := auth.ExternalIdentity{
		Provider: p.method, Issuer: checked.Issuer, Subject: checked.Subject,
		Email: strings.TrimSpace(c.Email), FirstName: c.GivenName, LastName: c.FamilyName,
	}
	identity.EmailVerified = identity.Email != "" && p.verified(c)
	if identity.FirstName == "" && identity.LastName == "" {
		identity.FirstName, identity.LastName, _ = strings.Cut(strings.TrimSpace(c.Name), " ")
	}
	return identity, nil
}
