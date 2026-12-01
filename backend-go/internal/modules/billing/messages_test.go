package billing

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"starterkit/internal/modules/notifications"
)

var filled = regexp.MustCompile(`\{\{\s*\.(\w+)\s*\}\}`)

// names is every name a wording fills in, once each.
func names(w notifications.Wording) []string {
	var out []string
	for _, found := range filled.FindAllStringSubmatch(w.Subject+" "+w.Body, -1) {
		out = append(out, found[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Billing's messages hold to what the core's are held to: each wording passes the check an administrator's would, can
// be filled from the event's variables, and says in Hindi what it says in English, filling in the same names.
func TestEveryMessageOfBillingHoldsToItsDefinition(t *testing.T) {
	for _, d := range messages {
		if known, ok := notifications.DefinitionOf(d.Event); !ok || known.Category != NewsCategory || d.Name == "" {
			t.Errorf("%s is not among the application's messages", d.Event)
		}
		for channel, english := range d.Wordings {
			hindi, there := notifications.BuiltIn(d, channel, "hi")
			if !there {
				t.Errorf("%s on %s has no Hindi", d.Event, channel)
				continue
			}
			if got, want := names(hindi), names(english); !slices.Equal(got, want) {
				t.Errorf("%s on %s fills in %v, the English %v", d.Event, channel, got, want)
			}
			for _, wording := range []notifications.Wording{english, hindi} {
				if checked, problems := notifications.Check(d, channel, wording); len(problems) != 0 || checked != wording {
					t.Errorf("%s on %s: %v", d.Event, channel, problems)
				}
				made, err := notifications.Preview(d, wording, "Acme")
				if err != nil || made.Body == "" || strings.Contains(made.Subject+made.Body, "{{") {
					t.Errorf("%s on %s: %q %v", d.Event, channel, made, err)
				}
				if channel == notifications.SMS && utf8.RuneCountInString(made.Body) > 320 {
					t.Errorf("%s: a text message of %d characters", d.Event, utf8.RuneCountInString(made.Body))
				}
			}
		}
	}
	for event, channels := range messagesInHindi {
		for channel := range channels {
			if d, ok := notifications.DefinitionOf(event); !ok || d.Wordings[channel] == (notifications.Wording{}) {
				t.Errorf("Hindi for %s on %s, which sends nothing", event, channel)
			}
		}
	}
}
