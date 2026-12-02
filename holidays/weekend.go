package holidays

import (
	"strings"
	"time"
)

// Weekend is the set of days of the week that are not working days. The zero
// value is no weekend. Build one with [NewWeekend] or [ParseWeekend], or use
// the constants.
type Weekend uint8

// Common weekends. The bit of a day is its offset from Monday.
const (
	// WeekendNone has no weekend: every day that is not a holiday is a
	// business day.
	WeekendNone Weekend = 0
	// WeekendSaturdaySunday is Saturday and Sunday, the weekend of every
	// country this package ships.
	WeekendSaturdaySunday Weekend = 1<<5 | 1<<6
	// WeekendFridaySaturday is Friday and Saturday, as in much of the Middle
	// East.
	WeekendFridaySaturday Weekend = 1<<4 | 1<<5
	// WeekendSunday is Sunday only.
	WeekendSunday Weekend = 1 << 6
)

const weekendEveryDay Weekend = 0b111_1111

// weekdayOrder lists the days Monday first.
func weekdayOrder() [7]time.Weekday {
	return [7]time.Weekday{
		time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday,
	}
}

func weekdayBit(day time.Weekday) Weekend {
	return 1 << ((int(day) + 6) % 7)
}

// NewWeekend returns the weekend made of days.
func NewWeekend(days ...time.Weekday) Weekend {
	var w Weekend
	for _, day := range days {
		w |= weekdayBit(day)
	}
	return w
}

// ParseWeekend parses day names or three-letter abbreviations separated by
// commas, spaces, semicolons or "-": "sat,sun", "Friday Saturday". "none" or an
// empty string is no weekend. It fails with an error matching ErrInvalidWeekend
// for an unknown day or when every day of the week would be a weekend day.
func ParseWeekend(text string) (Weekend, error) {
	var w Weekend
	words := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '-' || r == ';' || r == '\t'
	})
	for _, word := range words {
		if strings.EqualFold(word, "none") {
			continue
		}
		found := false
		for _, day := range weekdayOrder() {
			name := day.String()
			if strings.EqualFold(word, name) || strings.EqualFold(word, name[:3]) {
				w |= weekdayBit(day)
				found = true
				break
			}
		}
		if !found {
			return 0, &InvalidWeekendError{Value: text}
		}
	}
	if w == weekendEveryDay {
		return 0, &InvalidWeekendError{Value: text}
	}
	return w, nil
}

// Contains reports whether day is part of the weekend.
func (w Weekend) Contains(day time.Weekday) bool {
	return w&weekdayBit(day) != 0
}

// Days returns the weekend days, Monday first.
func (w Weekend) Days() []time.Weekday {
	var days []time.Weekday
	for _, day := range weekdayOrder() {
		if w.Contains(day) {
			days = append(days, day)
		}
	}
	return days
}

// String returns the weekend as ParseWeekend reads it: "sat,sun", or "none".
func (w Weekend) String() string {
	days := w.Days()
	if len(days) == 0 {
		return "none"
	}
	names := make([]string, len(days))
	for i, day := range days {
		names[i] = strings.ToLower(day.String()[:3])
	}
	return strings.Join(names, ",")
}
