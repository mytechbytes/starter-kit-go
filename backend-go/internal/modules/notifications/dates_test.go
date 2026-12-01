package notifications

import (
	"context"
	"testing"
	"time"
)

type noWords struct{ Languages }

func (noWords) Say(_ context.Context, _, phrase string) string { return phrase }

func TestDatesAreSpelledForTheirReader(t *testing.T) {
	day := time.Date(2026, time.October, 5, 0, 0, 0, 0, time.UTC)
	// A moment given in another zone is the same moment, shown in UTC.
	moment := time.Date(2026, time.March, 1, 2, 30, 0, 0, time.FixedZone("IST", 5*3600+1800))
	given := map[string]string{"Due": On(day), "Time": At(moment), "Number": "2026-10-05"}
	for language, want := range map[string][2]string{
		"en": {"5 October 2026", "28 Feb 2026, 21:00 UTC"},
		"hi": {"5 अक्तूबर 2026", "28 फ़रवरी 2026, 21:00 UTC"},
		"ta": {"5 October 2026", "28 Feb 2026, 21:00 UTC"},
	} {
		got := worded(context.Background(), noWords{}, language, given)
		if got["Due"] != want[0] || got["Time"] != want[1] {
			t.Errorf("%s: %q, %q", language, got["Due"], got["Time"])
		}
		// Only what holds a date is touched, and the data given is left as it was.
		if got["Number"] != "2026-10-05" || given["Due"] != "2026-10-05" {
			t.Errorf("%s: %v %v", language, got, given)
		}
	}
	if got := worded(context.Background(), noWords{}, "hi", map[string]string{"Due": "soon"})["Due"]; got != "soon" {
		t.Errorf("%q", got)
	}
	for month := time.January; month <= time.December; month++ {
		if hindiMonths[month-1] == "" {
			t.Errorf("no Hindi for %s", month)
		}
	}
}
