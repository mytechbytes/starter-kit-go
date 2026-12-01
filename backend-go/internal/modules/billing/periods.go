package billing

import "time"

// addMonths moves a date by whole months, staying at the end of a shorter month: 31 January and one month is 28 or 29
// February.
func addMonths(from time.Time, months int) time.Time {
	y, m, d := from.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, time.UTC)
}

// periodEnd is the first day after the period starting on start, of a subscription begun on began. Counting from the
// beginning keeps a month that started on the 31st returning to it. Nil for a plan paid once.
func periodEnd(interval Interval, began, start time.Time) *time.Time {
	step := map[Interval]int{Monthly: 1, Yearly: 12}[interval]
	if step == 0 {
		return nil
	}
	passed := (start.Year()-began.Year())*12 + int(start.Month()) - int(began.Month())
	end := addMonths(began, passed+step)
	return &end
}
