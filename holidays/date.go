package holidays

import "time"

// Date returns the calendar day year-month-day as 00:00 UTC, the form every
// date of this package takes. Out-of-range month and day values normalize like
// [time.Date].
func Date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Day returns the calendar day of t, read in t's own location, as 00:00 UTC.
// A local time of 2026-10-29 23:30 in Istanbul is the day 2026-10-29.
func Day(t time.Time) time.Time {
	year, month, day := t.Date()
	return Date(year, month, day)
}

func addDays(t time.Time, days int) time.Time {
	return t.AddDate(0, 0, days)
}

// floorDiv divides rounding toward negative infinity.
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// weekdaysSince is the number of days from from to to, in 0 to 6.
func weekdaysSince(to, from time.Weekday) int {
	return (int(to) - int(from) + 7) % 7
}

// onOrAfter returns the first weekday on or after t.
func onOrAfter(t time.Time, weekday time.Weekday) time.Time {
	return addDays(t, weekdaysSince(weekday, t.Weekday()))
}

// nthWeekday returns the nth weekday of a month; a negative nth counts from
// the end (-1 is the last). It reports false when the month has no such day.
func nthWeekday(year int, month time.Month, nth int, weekday time.Weekday) (time.Time, bool) {
	switch {
	case nth > 0:
		first := Date(year, month, 1)
		day := first.AddDate(0, 0, weekdaysSince(weekday, first.Weekday())+7*(nth-1))
		return day, day.Month() == month
	case nth < 0:
		last := Date(year, month+1, 0)
		day := last.AddDate(0, 0, -(weekdaysSince(last.Weekday(), weekday) + 7*(-nth-1)))
		return day, day.Month() == month
	}
	return time.Time{}, false
}

func isSaturdayOrSunday(t time.Time) bool {
	wd := t.Weekday()
	return wd == time.Saturday || wd == time.Sunday
}
