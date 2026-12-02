package holidays

import "time"

// Easter returns Western Easter Sunday of year with the anonymous Gregorian
// algorithm (Meeus/Jones/Butcher). It is valid for every Gregorian year (1583
// onwards).
func Easter(year int) time.Time {
	a := year % 19
	b := year / 100
	c := year % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return Date(year, time.Month(month), day)
}

// OrthodoxEaster returns Orthodox Easter Sunday of year as a Gregorian date
// (Meeus' Julian algorithm, then the Julian to Gregorian offset of the
// century).
func OrthodoxEaster(year int) time.Time {
	a := year % 4
	b := year % 7
	c := year % 19
	d := (19*c + 15) % 30
	e := (2*a + 4*b - d + 34) % 7
	month := (d + e + 114) / 31
	day := (d+e+114)%31 + 1
	// Days between the Julian and the Gregorian calendar in this century.
	offset := year/100 - year/400 - 2
	return addDays(Date(year, time.Month(month), 1), day-1+offset)
}
