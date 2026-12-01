package notifications

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
)

// held is a template store with one changed wording.
type held struct{ changed map[Key]Override }

func (h held) Template(_ context.Context, key Key, _ string) (Override, bool, error) {
	o, ok := h.changed[key]
	return o, ok, nil
}
func (h held) Templates(context.Context, string) (map[Key]Override, error) { return h.changed, nil }
func (h held) SaveTemplate(context.Context, Key, string, Wording, uuid.UUID) error {
	return nil
}
func (h held) DeleteTemplate(context.Context, Key, string) (bool, error) { return false, nil }

func writer(changed map[Key]Override) Templates {
	return Templates{Repository: held{changed}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// Every built-in wording passes the check an administrator's would, and can be filled from the event's variables.
func TestEveryWordingHoldsToItsDefinition(t *testing.T) {
	seen := map[Event]bool{}
	for _, d := range Definitions() {
		if seen[d.Event] || d.Name == "" || len(d.Wordings) == 0 {
			t.Errorf("%s is defined twice, or without a name or wording", d.Event)
		}
		seen[d.Event] = true
		for channel, wording := range d.Wordings {
			checked, problems := Check(d, channel, wording)
			if len(problems) != 0 || checked != wording {
				t.Errorf("%s on %s: %v", d.Event, channel, problems)
			}
			filled, err := Preview(d, wording, "Acme")
			if err != nil || filled.Body == "" || strings.Contains(filled.Subject+filled.Body, "{{") {
				t.Errorf("%s on %s: %q %v", d.Event, channel, filled, err)
			}
			if channel == SMS && utf8.RuneCountInString(filled.Body) > 320 {
				t.Errorf("%s: a text message of %d characters", d.Event, utf8.RuneCountInString(filled.Body))
			}
		}
	}
	if len(definitions) != len(seen) || len(Definitions()) != len(definitions) {
		t.Error("an event was lost")
	}
}

func TestMissingValuesAreAnError(t *testing.T) {
	templates := writer(nil)
	if _, err := templates.Write(context.Background(), ResetPassword, Email, Source, map[string]string{"App": "A", "Name": "Sam"}); err == nil {
		t.Error("a message without its link was accepted")
	}
	if _, err := templates.Write(context.Background(), "unknown", Email, Source, nil); err == nil {
		t.Error("an unknown event was accepted")
	}
	if _, err := templates.Write(context.Background(), ResetPassword, SMS, Source, nil); err == nil {
		t.Error("a channel the event does not use was accepted")
	}
}

func TestValuesAreNotAltered(t *testing.T) {
	data := map[string]string{"App": "A & B", "Name": "<b>{{.App}}", "Link": "https://x/#token=a&b"}
	c, err := writer(nil).Write(context.Background(), ResetPassword, Email, Source, data)
	if err != nil || !strings.Contains(c.Body, "https://x/#token=a&b") || !strings.Contains(c.Subject, "A & B") || !strings.Contains(c.Body, "<b>{{.App}}") {
		t.Errorf("%q %q %v", c.Subject, c.Body, err)
	}
}

func TestASubjectStaysOneLine(t *testing.T) {
	data := map[string]string{"App": "A\r\nBcc: x@example.com", "Name": "Sam", "Link": "l"}
	c, err := writer(nil).Write(context.Background(), ResetPassword, Email, Source, data)
	if err != nil || strings.ContainsAny(c.Subject, "\r\n") {
		t.Errorf("%q %v", c.Subject, err)
	}
}

func TestChangedWordingIsUsedUnlessItCannotBeFilled(t *testing.T) {
	key := Key{ResetPassword, Email}
	data := map[string]string{"App": "A", "Name": "Sam", "Link": "l"}
	c, err := writer(map[Key]Override{key: {Wording: Wording{"Mine", "Go {{.Link}}"}}}).Write(context.Background(), ResetPassword, Email, Source, data)
	if err != nil || c.Subject != "Mine" || c.Body != "Go l" {
		t.Errorf("%+v %v", c, err)
	}
	c, err = writer(map[Key]Override{key: {Wording: Wording{"Mine", "{{.Nothing}}"}}}).Write(context.Background(), ResetPassword, Email, Source, data)
	if err != nil || c.Subject == "Mine" || !strings.Contains(c.Body, "Choose a new password") {
		t.Errorf("a broken wording was not passed over: %+v %v", c, err)
	}
}

func TestOnlyPlainPlaceholdersMayBeWritten(t *testing.T) {
	d, _ := DefinitionOf(ResetPassword)
	check := func(channel Channel, subject, body string) map[string]string {
		_, problems := Check(d, channel, Wording{subject, body})
		return problems
	}
	if p := check(Email, " Hi {{.Name}} ", "{{ .Link }}\r\n{{.App}}"); len(p) != 0 {
		t.Errorf("%v", p)
	}
	for _, body := range []string{
		"no link", "{{.Link}} {{.Password}}", "{{.Link}}{{if .Name}}x{{end}}", "{{.Link}}{{range .Name}}x{{end}}",
		`{{.Link}}{{printf "%999999999d" 1}}`, "{{.Link}}{{$x := .Name}}", `{{.Link}}{{define "x"}}{{end}}`, `{{.Link}}{{template "x"}}`,
		"{{.Link}}{{.Name.First}}", "{{.Link}}{{.}}", "{{.Link}} {{", "{{.Link}}{{.Name | len}}", "{{.Link}}{{with .Name}}{{end}}",
		"", "{{.Link}}" + strings.Repeat("x", 5000),
	} {
		if p := check(Email, "Subject", body); p["body"] == "" {
			t.Errorf("accepted %.60q", body)
		}
	}
	for _, subject := range []string{"", "two\nlines", "{{.Nothing}}", strings.Repeat("x", 201)} {
		if p := check(Email, subject, "{{.Link}}"); p["subject"] == "" {
			t.Errorf("accepted subject %.60q", subject)
		}
	}
	sms, _ := DefinitionOf(SignInCode)
	if _, p := Check(sms, SMS, Wording{"Title", "{{.Code}}"}); p["subject"] == "" {
		t.Error("a text message took a subject")
	}
	if _, p := Check(sms, SMS, Wording{"", "no code"}); p["body"] == "" {
		t.Error("a code message without its code was accepted")
	}
}

func TestWhatPeopleChoose(t *testing.T) {
	off := []Preference{{TeamNews, Email, false}, {TeamNews, SMS, true}, {SecurityAlerts, Email, false}}
	for _, c := range []struct {
		category Category
		channel  Channel
		chosen   []Preference
		want     bool
	}{
		{TeamNews, InApp, nil, true},
		{TeamNews, Email, nil, true},
		{TeamNews, SMS, nil, false},
		{TeamNews, Email, off, false},
		{TeamNews, SMS, off, true},
		{SecurityAlerts, Email, off, true},
		{SecurityAlerts, SMS, nil, false},
		{AccountMessages, SMS, nil, true},
	} {
		if got := wanted(c.category, c.channel, c.chosen); got != c.want {
			t.Errorf("%s by %s with %v = %v", c.category, c.channel, c.chosen, got)
		}
	}
}

// Hindi says what the English does: every message, on every channel, filling in the same names.
func TestEveryWordingHasHindi(t *testing.T) {
	for _, d := range Definitions() {
		for channel, english := range d.Wordings {
			wording, there := BuiltIn(d, channel, "hi")
			if !there {
				t.Errorf("%s on %s has no Hindi", d.Event, channel)
				continue
			}
			if checked, problems := Check(d, channel, wording); len(problems) != 0 || checked != wording {
				t.Errorf("%s on %s: %v", d.Event, channel, problems)
			}
			if got, want := filledNames(t, wording), filledNames(t, english); !slices.Equal(got, want) {
				t.Errorf("%s on %s fills in %v, the English %v", d.Event, channel, got, want)
			}
			filled, err := Preview(d, wording, "Acme")
			if err != nil || filled.Body == "" || strings.Contains(filled.Subject+filled.Body, "{{") {
				t.Errorf("%s on %s: %q %v", d.Event, channel, filled, err)
			}
			if channel == SMS && utf8.RuneCountInString(filled.Body) > 320 {
				t.Errorf("%s: a text message of %d characters", d.Event, utf8.RuneCountInString(filled.Body))
			}
		}
	}
	for event, channels := range hindi {
		for channel := range channels {
			if d, ok := DefinitionOf(event); !ok || d.Wordings[channel] == (Wording{}) {
				t.Errorf("Hindi for %s on %s, which sends nothing", event, channel)
			}
		}
	}
}

// filledNames is every name a wording fills in, once each.
func filledNames(t *testing.T, w Wording) []string {
	t.Helper()
	var all []string
	for _, text := range []string{w.Subject, w.Body} {
		used, err := placeholders(text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		all = append(all, used...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}
