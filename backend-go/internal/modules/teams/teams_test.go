package teams

import (
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	for name, want := range map[string]string{
		"Design & Brand":        "design-brand",
		"  --Acme--  ":          "acme",
		"Team 42":               "team-42",
		"टीम":                   "team",
		strings.Repeat("a", 90): strings.Repeat("a", 60),
	} {
		if got := Slugify(name); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNamesStayOnOneLine(t *testing.T) {
	name, _, problems := checkDetails("  Acme\r\nClick here:\u2028now\t ", "")
	if name != "Acme  Click here: now" || len(problems) != 0 {
		t.Errorf("%q %v", name, problems)
	}
	if _, _, problems := checkDetails("\n\t", ""); problems["name"] == "" {
		t.Error("a name of nothing but breaks was accepted")
	}
}
