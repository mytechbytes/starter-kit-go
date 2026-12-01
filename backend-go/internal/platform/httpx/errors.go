// Package httpx is the one way requests are read and answered, so that every refusal has the same shape.
package httpx

import (
	"fmt"
	"math"
	"net/http"
	"time"
)

// Codes name each kind of refusal. Clients may rely on them; messages are for people and may change.
const (
	CodeBadRequest         = "bad_request"
	CodeValidation         = "validation_failed"
	CodeUnauthorized       = "unauthorized"
	CodeInvalidCredentials = "invalid_credentials"
	CodeForbidden          = "forbidden"
	CodeCrossOrigin        = "cross_origin_refused"
	CodeEmailUnverified    = "email_unverified"
	CodeAccountDisabled    = "account_disabled"
	CodeRegistrationClosed = "registration_closed"
	CodeInvalidCode        = "invalid_code"
	CodeNotFound           = "not_found"
	CodeMethodNotAllowed   = "method_not_allowed"
	CodeConflict           = "conflict"
	CodeExpired            = "link_expired"
	CodeRateLimited        = "rate_limited"
	CodePlanLimit          = "plan_limit"
	CodeReauthentication   = "reauthentication_required"
	CodeFeatureOff         = "feature_disabled"
	CodeMaintenance        = "maintenance"
	CodeViewOnly           = "view_only"
	CodeSupportEnded       = "support_ended"
	CodeProviderAway       = "provider_unavailable"
	CodeCaptcha            = "captcha_required"
	CodeInternal           = "internal_error"
)

// Codes lists every code, for the API description's test.
var Codes = []string{
	CodeBadRequest, CodeValidation, CodeUnauthorized, CodeInvalidCredentials, CodeForbidden, CodeCrossOrigin,
	CodeEmailUnverified, CodeAccountDisabled, CodeRegistrationClosed, CodeInvalidCode, CodeNotFound, CodeMethodNotAllowed,
	CodeConflict, CodeExpired, CodeRateLimited, CodeReauthentication, CodeFeatureOff, CodeMaintenance, CodeViewOnly,
	CodeSupportEnded, CodeProviderAway, CodeCaptcha, CodePlanLimit, CodeInternal,
}

// Error is a refusal that is safe to show to the caller.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	// RetryAfter, if set, is sent as the Retry-After header.
	RetryAfter time.Duration `json:"-"`
}

func (e *Error) Error() string { return e.Message }

// New makes a refusal.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// BadRequest refuses a request that cannot be understood.
func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, CodeBadRequest, message)
}

// Invalid refuses inputs, each named with what is wrong with it.
func Invalid(fields map[string]string) *Error {
	e := New(http.StatusUnprocessableEntity, CodeValidation, "Check the highlighted fields.")
	e.Fields = fields
	return e
}

// InvalidField refuses one input.
func InvalidField(name, message string) *Error {
	e := Invalid(map[string]string{name: message})
	e.Message = message
	return e
}

// Unauthorized refuses someone who is not signed in.
func Unauthorized() *Error {
	return New(http.StatusUnauthorized, CodeUnauthorized, "Please sign in.")
}

// Forbidden refuses someone signed in who may not do this.
func Forbidden() *Error {
	return New(http.StatusForbidden, CodeForbidden, "You do not have permission to do this.")
}

// NotFound says there is nothing here, also for what the caller may not know exists.
func NotFound() *Error {
	return New(http.StatusNotFound, CodeNotFound, "There is nothing at this address.")
}

// Conflict refuses what clashes with something that exists.
func Conflict(message string) *Error {
	return New(http.StatusConflict, CodeConflict, message)
}

// Expired refuses a link or step that has run out or was used already.
func Expired(message string) *Error {
	return New(http.StatusGone, CodeExpired, message)
}

// TooMany refuses someone who has tried too often, saying how long to wait.
func TooMany(wait time.Duration) *Error {
	unit, n := "second", int(math.Ceil(wait.Seconds()))
	if n > 90 {
		unit, n = "minute", int(math.Ceil(wait.Minutes()))
	}
	if n < 1 {
		n = 1
	}
	if n != 1 {
		unit += "s"
	}
	e := New(http.StatusTooManyRequests, CodeRateLimited, fmt.Sprintf("Too many attempts. Try again in %d %s.", n, unit))
	e.RetryAfter = wait
	return e
}
