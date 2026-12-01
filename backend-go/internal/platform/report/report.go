// Package report sends the application's faults to an error tracking service, where they are grouped and watched.
// Reporter is what the application knows; Sentry speaks the protocol of Sentry and of services compatible with it.
//
// What is sent says what went wrong and where. It never says who: no account, address or caller is attached, and text
// is scrubbed of what looks like an address, a number or a secret before it leaves.
package report

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Source says which part of the application failed.
type Source string

const (
	Server  Source = "server"
	Worker  Source = "worker"
	Browser Source = "browser"
)

// Event is one fault.
type Event struct {
	Source Source
	// Kind groups faults, such as the message logged or the name of a browser's error.
	Kind    string
	Message string
	Stack   string
	// Route is the pattern of the address or page, never the address itself.
	Route     string
	RequestID string
}

// Reporter takes faults. Report returns at once and never fails the caller.
type Reporter interface {
	Report(context.Context, Event)
}

// None throws faults away: what is used when no service is configured.
type None struct{}

// Report implements Reporter.
func (None) Report(context.Context, Event) {}

// How much of a fault is sent.
const (
	maxKind    = 200
	maxMessage = 2000
	maxStack   = 8000
)

var secrets = []struct {
	form *regexp.Regexp
	with string
}{
	// The password in an address such as postgres://user:password@host.
	{regexp.MustCompile(`([a-z][a-z0-9+.-]*://[^\s/:@]+):[^\s/@]+@`), "$1:[secret]@"},
	// What follows "?" or "#" in an address: links carry their tokens there.
	{regexp.MustCompile(`((?:https?://|/)[^\s?#"']*)[?#][^\s"')]+`), "$1[query]"},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{6,}`), "$1 [secret]"},
	{regexp.MustCompile(`(?i)\b(token|password|secret|code|key|authorization)(["']?\s*[:=]\s*["']?)[^\s"',;&]+`), "$1$2[secret]"},
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), "[email]"},
	// Signed tokens, and long runs of letters and digits that are keys more often than words.
	{regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), "[token]"},
	{regexp.MustCompile(`\b[A-Za-z0-9_-]{40,}\b`), "[secret]"},
	{regexp.MustCompile(`\+\d[\d ]{7,17}\d`), "[number]"},
}

// Scrub removes from text what looks like an address, a number or a secret.
func Scrub(text string) string {
	for _, s := range secrets {
		text = s.form.ReplaceAllString(text, s.with)
	}
	return text
}

// cut keeps at most n bytes of text, whole characters only.
func cut(text string, n int) string {
	if len(text) <= n {
		return text
	}
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n] + "…"
}

// Clean is an event fit to leave the application.
func Clean(e Event) Event {
	clean := func(text string, n int) string { return cut(Scrub(strings.ToValidUTF8(text, "?")), n) }
	e.Kind, e.Message, e.Stack = clean(e.Kind, maxKind), clean(e.Message, maxMessage), clean(e.Stack, maxStack)
	e.Route = clean(e.Route, maxKind)
	return e
}
