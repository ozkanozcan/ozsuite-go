// Package holidays computes public holidays and business days for 26
// countries, with regional calendars, localized names and business-day
// arithmetic. It uses only the standard library and does not need a web
// framework. It is the Go counterpart of the PHP packages spatie/holidays and
// azuyalabs/yasumi (the holiday engine; Laravel Go integration lives in the
// laravelgo/holidays adapter) and a port of the laravel-holidays Rust crate.
//
// Holidays are computed from rules (fixed dates, nth weekdays, Western and
// Orthodox Easter, weekend observance and substitute days), not copied from
// data files. The only embedded dates are the Islamic feasts Turkiye observes,
// from the table the Presidency of Religious Affairs (Diyanet) publishes.
//
//	cal, _ := holidays.New(holidays.Turkiye)
//	list, _ := cal.Holidays(2026)            // every holiday of the year, in date order
//	ok, _ := cal.IsHoliday(holidays.Date(2026, time.October, 29)) // true
//	name, _, _ := cal.HolidayName(holidays.Date(2026, time.March, 20)) // Ramadan Feast Day 1
//
//	bavaria, _ := holidays.New(holidays.Germany, holidays.WithRegion("BY"))
//	next, _ := bavaria.AddBusinessDays(holidays.Date(2026, time.January, 5), 1)
//
// # Dates
//
// Go has no calendar-date type, so the package uses [time.Time] and treats it
// as a calendar day: every method reads the year, month and day of its
// argument in the argument's own location and ignores the time of day. Every
// date the package returns is that day at 00:00 UTC. [Date] builds such a
// value and [Day] normalizes an existing one. Compare results with
// [time.Time.Equal].
//
// It is a community package, not an official Laravel package.
package holidays
