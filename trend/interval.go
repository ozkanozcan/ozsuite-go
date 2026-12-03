package trend

import (
	"fmt"
	"strings"
	"time"
)

// DefaultMaxPeriods is the most periods Interval.Periods produces unless a
// smaller or larger limit is given. It protects against a per-minute trend
// over years.
const DefaultMaxPeriods = 1_000_000

// Interval is the size of the periods a trend groups by.
type Interval int

// Intervals. The zero value is not an interval.
const (
	// Minute is one period per minute.
	Minute Interval = iota + 1
	// Hour is one period per hour.
	Hour
	// Day is one period per day.
	Day
	// Week is one period per week; weeks start on Monday.
	Week
	// Month is one period per month.
	Month
	// Year is one period per year.
	Year
)

// String returns the name the PHP package uses: minute, hour, day, week,
// month or year.
func (i Interval) String() string {
	switch i {
	case Minute:
		return "minute"
	case Hour:
		return "hour"
	case Day:
		return "day"
	case Week:
		return "week"
	case Month:
		return "month"
	case Year:
		return "year"
	}
	return fmt.Sprintf("Interval(%d)", int(i))
}

// Valid reports whether i is one of the six intervals.
func (i Interval) Valid() bool { return i >= Minute && i <= Year }

// ParseInterval parses an interval name, case-insensitively.
func ParseInterval(name string) (Interval, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "minute":
		return Minute, nil
	case "hour":
		return Hour, nil
	case "day":
		return Day, nil
	case "week":
		return Week, nil
	case "month":
		return Month, nil
	case "year":
		return Year, nil
	}
	return 0, fmt.Errorf("%w [%s]", ErrInvalidInterval, name)
}

// Format returns the label of the period t falls in, with the PHP package's
// formats: Y-m-d H:i:00, Y-m-d H:00, Y-m-d, Y-W, Y-m and Y. t is read in UTC.
//
// The week label is the calendar year followed by the ISO-8601 week number,
// exactly as PHP's Y-W, so around the new year the two can disagree
// (2024-12-30 is 2024-01). An invalid interval gives "".
func (i Interval) Format(t time.Time) string {
	t = t.UTC()
	switch i {
	case Minute:
		return t.Format("2006-01-02 15:04:00")
	case Hour:
		return t.Format("2006-01-02 15:00")
	case Day:
		return t.Format("2006-01-02")
	case Week:
		_, week := t.ISOWeek()
		return fmt.Sprintf("%04d-%02d", t.Year(), week)
	case Month:
		return t.Format("2006-01")
	case Year:
		return fmt.Sprintf("%04d", t.Year())
	}
	return ""
}

// StartOfPeriod returns the first instant, in UTC, of the period t falls in:
// the minute, hour or day start, the Monday of the week, the first of the
// month or the first of the year.
func (i Interval) StartOfPeriod(t time.Time) time.Time {
	t = t.UTC()
	y, m, d := t.Date()
	switch i {
	case Minute:
		return time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, time.UTC)
	case Hour:
		return time.Date(y, m, d, t.Hour(), 0, 0, 0, time.UTC)
	case Day:
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	case Week:
		back := (int(t.Weekday()) + 6) % 7
		return time.Date(y, m, d-back, 0, 0, 0, 0, time.UTC)
	case Month:
		return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	case Year:
		return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
	}
	return t
}

// Next returns the start of the period after the one that starts at
// periodStart, which must be a value StartOfPeriod returned. Months step from
// the first of the month, so January 31st plus a month is February, never
// March.
func (i Interval) Next(periodStart time.Time) time.Time {
	t := periodStart.UTC()
	switch i {
	case Minute:
		return t.Add(time.Minute)
	case Hour:
		return t.Add(time.Hour)
	case Day:
		return t.AddDate(0, 0, 1)
	case Week:
		return t.AddDate(0, 0, 7)
	case Month:
		return t.AddDate(0, 1, 0)
	case Year:
		return t.AddDate(1, 0, 0)
	}
	return t
}

// Periods returns the start of every period from the one start falls in to
// the one end falls in, in order, with DefaultMaxPeriods as the limit.
//
// The PHP package steps from start itself and so leaves out the zero row of a
// partial last period; starting at the beginning of the period keeps every
// period that can hold a row. An end before start gives no periods.
func (i Interval) Periods(start, end time.Time) ([]time.Time, error) {
	return i.PeriodsMax(start, end, DefaultMaxPeriods)
}

// PeriodsMax is Periods with a limit. A limit of zero or less means
// DefaultMaxPeriods. More periods than the limit fail with an error that
// matches ErrTooManyPeriods.
func (i Interval) PeriodsMax(start, end time.Time, limit int) ([]time.Time, error) {
	if !i.Valid() {
		return nil, fmt.Errorf("%w [%s]", ErrInvalidInterval, i)
	}
	if limit <= 0 {
		limit = DefaultMaxPeriods
	}
	if end.Before(start) {
		return nil, nil
	}

	last := i.StartOfPeriod(end)
	var periods []time.Time
	for current := i.StartOfPeriod(start); !current.After(last); current = i.Next(current) {
		if len(periods) >= limit {
			return nil, fmt.Errorf("%w: the range holds more than %d periods, use a larger interval or a shorter range",
				ErrTooManyPeriods, limit)
		}
		periods = append(periods, current)
	}
	return periods, nil
}

// Labels returns the labels of Periods.
func (i Interval) Labels(start, end time.Time) ([]string, error) {
	periods, err := i.Periods(start, end)
	if err != nil {
		return nil, err
	}
	labels := make([]string, len(periods))
	for n, p := range periods {
		labels[n] = i.Format(p)
	}
	return labels, nil
}
