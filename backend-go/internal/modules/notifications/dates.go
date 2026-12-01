package notifications

import (
	"strconv"
	"time"
)

// A date in a message is given to the message in a form a program reads, and spelled when the message is written, in the
// language of whoever it is for.

// On is a day, for a message's data.
func On(day time.Time) string { return day.Format(time.DateOnly) }

// At is a moment, for a message's data. It is shown in UTC, and says so.
func At(moment time.Time) string { return moment.UTC().Format(time.RFC3339) }

// dated are the values of messages that hold a day or a moment.
var dated = []string{"Due", "Time", "Until"}

var hindiMonths = [...]string{
	"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्तूबर", "नवंबर", "दिसंबर",
}

// SpellDay writes a day: "2 January 2006" in English, which also stands for a language whose months are not known here.
func SpellDay(language string, day time.Time) string {
	if language == "hi" {
		return strconv.Itoa(day.Day()) + " " + hindiMonths[day.Month()-1] + " " + strconv.Itoa(day.Year())
	}
	return day.Format("2 January 2006")
}

// spellMoment writes a moment in UTC: "2 Jan 2006, 15:04 UTC".
func spellMoment(language string, moment time.Time) string {
	moment = moment.UTC()
	if language == "hi" {
		return SpellDay(language, moment) + moment.Format(", 15:04 UTC")
	}
	return moment.Format("2 Jan 2006, 15:04 UTC")
}

// spelled writes a value of a message that holds a date; anything else stands as it is.
func spelled(language, value string) string {
	if day, err := time.Parse(time.DateOnly, value); err == nil {
		return SpellDay(language, day)
	}
	if moment, err := time.Parse(time.RFC3339, value); err == nil {
		return spellMoment(language, moment)
	}
	return value
}
