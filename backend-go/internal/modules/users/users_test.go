package users

import "testing"

func TestNormalizeEmail(t *testing.T) {
	for input, want := range map[string]string{
		"  Sam@Example.com ":      "Sam@Example.com",
		"a.b+tag@sub.example.org": "a.b+tag@sub.example.org",
	} {
		if got, err := NormalizeEmail(input); err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "sam", "sam@", "@example.com", "sam@localhost", "Sam <sam@example.com>", "a@b.com, c@d.com"} {
		if got, err := NormalizeEmail(input); err == nil {
			t.Errorf("NormalizeEmail(%q) = %q, want an error", input, got)
		}
	}
}
