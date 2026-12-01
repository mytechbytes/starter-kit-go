package auth

import (
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// Authenticator reads who is calling from a request.
type Authenticator interface {
	// Authenticate returns principal.ErrNotSignedIn for a request without valid credentials; any other error is a fault.
	Authenticate(*http.Request) (principal.Principal, error)
}

// Authenticate notes who is calling, if anyone. It refuses nothing: RequireSignedIn and the permission guards do.
func Authenticate(authenticator Authenticator, responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			who, err := authenticator.Authenticate(r)
			switch {
			case err == nil:
				r = r.WithContext(principal.With(r.Context(), who))
			case errors.Is(err, principal.ErrViewEnded):
				if views, ok := authenticator.(interface{ ClearSupport(http.ResponseWriter) }); ok {
					views.ClearSupport(w)
				}
				responder.Fail(w, r, httpx.New(http.StatusUnauthorized, httpx.CodeSupportEnded, "The view of this account has ended."))
				return
			case !errors.Is(err, principal.ErrNotSignedIn):
				responder.Fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireSignedIn refuses a request from nobody.
func RequireSignedIn(responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := principal.From(r.Context()); !ok {
				responder.Fail(w, r, httpx.Unauthorized())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// What may be asked while looking as someone else beyond reading, and what may not be read. Switching team changes
// only the view itself, and signing in leaves it. A download takes a copy away, and the audit log's records that it
// did.
var (
	viewMay     = regexp.MustCompile(`^/api/v1/(teams/[^/]+/switch|auth/(login|otp/request|otp/verify|mfa/verify))$`)
	viewMayNot  = regexp.MustCompile(`^/api/v1/(profile/export|admin/audit/export)$`)
	readMethods = map[string]bool{http.MethodGet: true, http.MethodHead: true, http.MethodOptions: true}
)

// ViewOnly refuses whatever would change something, or take a copy away, while someone looks as another person. It
// goes after authentication, which says whether they do.
func ViewOnly(responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if who, ok := principal.From(r.Context()); ok && who.Impersonator != nil {
				path := strings.TrimSuffix(r.URL.Path, "/")
				if refused := viewMayNot.MatchString(path); refused || (!readMethods[r.Method] && !viewMay.MatchString(path)) {
					responder.Fail(w, r, httpx.New(http.StatusForbidden, httpx.CodeViewOnly,
						"You are viewing this account. Nothing can be changed or downloaded."))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func secretsHex(b []byte) string { return hex.EncodeToString(b) }
