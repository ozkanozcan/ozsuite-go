package holidays

import "time"

// Holidays returns the national holidays of country in year, in date order.
func Holidays(country Country, year int) ([]Holiday, error) {
	return country.Holidays(year)
}

// IsHoliday reports whether date is a public or bank holiday in the national
// calendar of country.
func IsHoliday(country Country, date time.Time) (bool, error) {
	cal, err := New(country)
	if err != nil {
		return false, err
	}
	return cal.IsHoliday(date)
}

// NextHoliday returns the first public or bank holiday after date in the
// national calendar of country.
func NextHoliday(country Country, date time.Time) (Holiday, bool, error) {
	cal, err := New(country)
	if err != nil {
		return Holiday{}, false, err
	}
	return cal.NextHoliday(date)
}

// Between returns the holidays of the national calendar of country from from
// to to, both included.
func Between(country Country, from, to time.Time) ([]Holiday, error) {
	cal, err := New(country)
	if err != nil {
		return nil, err
	}
	return cal.Between(from, to)
}
