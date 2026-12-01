package security

import (
	"errors"
	"net/http"
	"time"

	"starterkit/internal/shared/principal"
)

// Cookie paths: the access token goes with every request to the API, the refresh token only to the sign-in addresses.
const (
	accessPath  = "/api"
	refreshPath = "/api/v1/auth"
)

// Cookies puts tokens in the browser, where scripts cannot read them. Secure is on whenever the application is served
// over https.
type Cookies struct{ Secure bool }

func (c Cookies) name(base string) string {
	// The prefix makes browsers refuse a cookie of this name that was not set securely.
	if c.Secure {
		return "__Secure-" + base
	}
	return base
}

func (c Cookies) cookie(name, value, path string) *http.Cookie {
	return &http.Cookie{
		Name: c.name(name), Value: value, Path: path, HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteLaxMode,
	}
}

// Set stores the tokens. Unless the person asked to be remembered, the cookies go when the browser closes.
func (c Cookies) Set(w http.ResponseWriter, t Tokens) {
	access := c.cookie("access_token", t.Access, accessPath)
	if t.Remember {
		access.MaxAge = seconds(t.AccessExpires)
	}
	http.SetCookie(w, access)
	if t.Refresh == "" {
		return
	}
	refresh := c.cookie("refresh_token", t.Refresh, refreshPath)
	if t.Remember {
		refresh.MaxAge = seconds(t.RefreshExpires)
	}
	http.SetCookie(w, refresh)
}

func seconds(until time.Time) int { return max(1, int(time.Until(until).Seconds())) }

// Clear removes them all.
func (c Cookies) Clear(w http.ResponseWriter) {
	for _, cookie := range []*http.Cookie{c.cookie("access_token", "", accessPath), c.cookie("refresh_token", "", refreshPath)} {
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
	}
	c.ClearSupport(w)
}

// supportKept outlasts the view itself, so that the server can say it has ended rather than the browser quietly
// forgetting it and the next request being made as whoever was looking.
const supportKept = 24 * time.Hour

// SetSupport stores the token of a view of someone else's account, beside the sign-in of whoever is looking. While it
// is there, requests are made as that view.
func (c Cookies) SetSupport(w http.ResponseWriter, t Tokens) {
	cookie := c.cookie("support_token", t.Access, accessPath)
	cookie.MaxAge = int(supportKept.Seconds())
	http.SetCookie(w, cookie)
}

// ClearSupport removes it.
func (c Cookies) ClearSupport(w http.ResponseWriter) {
	cookie := c.cookie("support_token", "", accessPath)
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
}

// Support returns the request's token of a view, or "".
func (c Cookies) Support(r *http.Request) string { return value(r, c.name("support_token")) }

func value(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// Access returns the request's access token, or "".
func (c Cookies) Access(r *http.Request) string { return value(r, c.name("access_token")) }

// Refresh returns the request's refresh token, or "".
func (c Cookies) Refresh(r *http.Request) string { return value(r, c.name("refresh_token")) }

// Authenticator recognises callers by their cookies.
type Authenticator struct {
	Service *Service
	Cookies Cookies
}

// ClearSupport implements the part of auth.Authenticator that forgets a view that has ended.
func (a Authenticator) ClearSupport(w http.ResponseWriter) { a.Cookies.ClearSupport(w) }

// Authenticate reads who is calling.
func (a Authenticator) Authenticate(r *http.Request) (principal.Principal, error) {
	if view := a.Cookies.Support(r); view != "" {
		who, err := a.Service.Identify(r.Context(), view)
		if errors.Is(err, principal.ErrNotSignedIn) || (err == nil && who.Impersonator == nil) {
			return principal.Principal{}, principal.ErrViewEnded
		}
		return who, err
	}
	token := a.Cookies.Access(r)
	if token == "" {
		return principal.Principal{}, principal.ErrNotSignedIn
	}
	return a.Service.Identify(r.Context(), token)
}
