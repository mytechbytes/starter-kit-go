package notifications

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"text/template"
	"text/template/parse"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Source is the language every message has wording in, which stands where another has none.
const Source = "en"

// Languages says which language a message is for.
type Languages interface {
	// For is the language of a person; with none, the one asked for by whoever is causing the message.
	For(ctx context.Context, userID *uuid.UUID) (string, error)
	// Say puts one of the program's own phrases, such as a role's name, into a language.
	Say(ctx context.Context, language, phrase string) string
	// Known reports whether there is such a language.
	Known(ctx context.Context, language string) (bool, error)
}

// phrases are the variables filled with words of the program's own, which are translated as the message is.
var phrases = []string{"Change", "Devices", "Role"}

// worded is the data as a message in a language shows it.
func worded(ctx context.Context, languages Languages, language string, data map[string]string) map[string]string {
	out := maps.Clone(data)
	for _, name := range dated {
		if value, ok := out[name]; ok {
			out[name] = spelled(language, value)
		}
	}
	for _, name := range phrases {
		if value, ok := out[name]; ok && language != Source {
			out[name] = languages.Say(ctx, language, value)
		}
	}
	return out
}

// Override is wording an administrator put in place of the built-in one.
type Override struct {
	Wording
	UpdatedAt time.Time
}

// Key names one wording.
type Key struct {
	Event   Event
	Channel Channel
}

// TemplateRepository stores the wording administrators change.
type TemplateRepository interface {
	// Template reports false if the built-in wording is in use.
	Template(ctx context.Context, key Key, locale string) (Override, bool, error)
	Templates(ctx context.Context, locale string) (map[Key]Override, error)
	SaveTemplate(ctx context.Context, key Key, locale string, wording Wording, by uuid.UUID) error
	// DeleteTemplate reports whether there was one.
	DeleteTemplate(ctx context.Context, key Key, locale string) (bool, error)
}

// Templates writes messages from their wording.
type Templates struct {
	Repository TemplateRepository
	Logger     *slog.Logger
}

// ErrNoWording means the event does not use the channel, or does not exist.
var ErrNoWording = errors.New("there is no such message")

// Write fills the wording of an event on a channel in a language: what an administrator wrote there, else what comes
// with the program there, else the same in English. Wording an administrator changed that cannot be filled is passed
// over: a message, and the change that causes it, must not fail for how it was reworded.
func (t Templates) Write(ctx context.Context, event Event, channel Channel, language string, data map[string]string) (Wording, error) {
	definition, ok := DefinitionOf(event)
	if _, uses := definition.Wordings[channel]; !ok || !uses {
		return Wording{}, fmt.Errorf("%q on %q: %w", event, channel, ErrNoWording)
	}
	for _, tongue := range []string{language, Source} {
		override, changed, err := t.Repository.Template(ctx, Key{event, channel}, tongue)
		if err != nil {
			return Wording{}, err
		}
		if changed {
			written, err := fill(event, override.Wording, data)
			if err == nil {
				return written, nil
			}
			t.Logger.ErrorContext(ctx, "changed wording cannot be filled, using the built-in one",
				"event", string(event), "channel", string(channel), "language", tongue, "error", err.Error())
		}
		if built, there := BuiltIn(definition, channel, tongue); there {
			return fill(event, built, data)
		}
	}
	return Wording{}, fmt.Errorf("%q on %q: %w", event, channel, ErrNoWording)
}

func fill(event Event, wording Wording, data map[string]string) (Wording, error) {
	one := func(text string) (string, error) {
		// A value the template names and the caller forgot is a mistake, not an empty space.
		t, err := template.New(string(event)).Option("missingkey=error").Parse(text)
		if err != nil {
			return "", err
		}
		var b bytes.Buffer
		if err := t.Execute(&b, data); err != nil {
			return "", fmt.Errorf("write %s message: %w", event, err)
		}
		return b.String(), nil
	}
	subject, err := one(wording.Subject)
	if err != nil {
		return Wording{}, err
	}
	body, err := one(wording.Body)
	if err != nil {
		return Wording{}, err
	}
	// A subject or title is one line, whatever was filled in.
	return Wording{Subject: strings.Join(strings.FieldsFunc(subject, func(r rune) bool { return r == '\r' || r == '\n' }), " "), Body: body}, nil
}

// How long wording may be on each channel.
var limits = map[Channel]struct{ subject, body int }{
	InApp: {150, 500},
	Email: {200, 5000},
	SMS:   {0, 480},
}

// Check trims wording someone wrote and says what is wrong with it, by input. Only plain placeholders are allowed:
// a template language is more than anyone needs to word a message, and more than should run on a server.
func Check(definition Definition, channel Channel, wording Wording) (Wording, map[string]string) {
	wording.Subject = strings.TrimSpace(wording.Subject)
	wording.Body = strings.TrimSpace(strings.ReplaceAll(wording.Body, "\r\n", "\n"))
	limit, problems := limits[channel], map[string]string{}
	switch {
	case channel == SMS && wording.Subject != "":
		problems["subject"] = "A text message has no subject."
	case channel != SMS && wording.Subject == "":
		problems["subject"] = "Enter a subject."
	case utf8.RuneCountInString(wording.Subject) > limit.subject && channel != SMS:
		problems["subject"] = fmt.Sprintf("Use at most %d characters.", limit.subject)
	case strings.ContainsAny(wording.Subject, "\r\n"):
		problems["subject"] = "Keep it to one line."
	}
	switch {
	case wording.Body == "":
		problems["body"] = "Enter the message."
	case utf8.RuneCountInString(wording.Body) > limit.body:
		problems["body"] = fmt.Sprintf("Use at most %d characters.", limit.body)
	}
	for name, text := range map[string]string{"subject": wording.Subject, "body": wording.Body} {
		used, err := placeholders(text)
		if err != nil {
			problems[name] = "Use only plain placeholders, such as {{.App}}."
			continue
		}
		for _, v := range used {
			if _, known := definition.Variables[v]; !known && v != "App" {
				problems[name] = fmt.Sprintf("This message has no {{.%s}}.", v)
			}
		}
		if name == "body" && channel != InApp && problems[name] == "" {
			for _, needed := range definition.Keep {
				if !slices.Contains(used, needed) {
					problems[name] = fmt.Sprintf("Keep {{.%s}}: the message is no use without it.", needed)
				}
			}
		}
	}
	return wording, problems
}

var errNotPlain = errors.New("not plain text and placeholders")

// placeholders returns the variables a text uses, refusing anything but text and {{.Name}}.
func placeholders(text string) ([]string, error) {
	t, err := template.New("wording").Parse(text)
	if err != nil {
		return nil, err
	}
	// A definition of another template inside the text.
	if len(t.Templates()) > 1 {
		return nil, errNotPlain
	}
	if t.Tree == nil || t.Tree.Root == nil {
		return nil, nil
	}
	var used []string
	for _, node := range t.Tree.Root.Nodes {
		switch n := node.(type) {
		case *parse.TextNode:
		case *parse.ActionNode:
			pipe := n.Pipe
			if len(pipe.Decl) != 0 || len(pipe.Cmds) != 1 || len(pipe.Cmds[0].Args) != 1 {
				return nil, errNotPlain
			}
			field, ok := pipe.Cmds[0].Args[0].(*parse.FieldNode)
			if !ok || len(field.Ident) != 1 {
				return nil, errNotPlain
			}
			used = append(used, field.Ident[0])
		default:
			return nil, errNotPlain
		}
	}
	return used, nil
}

// Example is an event's variables with their example values, for trying a wording out.
func Example(definition Definition, appName string) map[string]string {
	data := map[string]string{"App": appName}
	for k, v := range definition.Variables {
		data[k] = v
	}
	return data
}

// Preview fills wording, already checked, with the examples.
func Preview(definition Definition, wording Wording, appName string) (Wording, error) {
	return fill(definition.Event, wording, Example(definition, appName))
}
