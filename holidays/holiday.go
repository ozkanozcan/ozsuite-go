package holidays

import (
	"encoding/json"
	"fmt"
	"time"
)

// HolidayKind says what a holiday means for work and banking.
type HolidayKind uint8

// Kinds of holiday.
const (
	// Public is a statutory public holiday: a day off by law.
	Public HolidayKind = iota + 1
	// Bank is not a statutory holiday, but banks and most offices close
	// (bank holidays, de facto days off).
	Bank
	// Observance is marked in the calendar but is a normal working day.
	Observance
	// HalfDay is half a working day, such as the afternoon of a Turkish arife.
	HalfDay
)

// IsDayOff reports whether the whole day is off, so it is not a business day.
// Public and Bank holidays are days off; Observance and HalfDay are not.
func (k HolidayKind) IsDayOff() bool { return k == Public || k == Bank }

// String returns the snake_case name used in JSON: "public", "bank",
// "observance" or "half_day".
func (k HolidayKind) String() string {
	switch k {
	case Public:
		return "public"
	case Bank:
		return "bank"
	case Observance:
		return "observance"
	case HalfDay:
		return "half_day"
	}
	return fmt.Sprintf("HolidayKind(%d)", uint8(k))
}

// MarshalText implements encoding.TextMarshaler.
func (k HolidayKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler.
func (k *HolidayKind) UnmarshalText(text []byte) error {
	for _, kind := range []HolidayKind{Public, Bank, Observance, HalfDay} {
		if kind.String() == string(text) {
			*k = kind
			return nil
		}
	}
	return fmt.Errorf("holidays: unknown holiday kind %q", text)
}

// Holiday is one holiday on one date.
type Holiday struct {
	// Date is the day the holiday is on, at 00:00 UTC. For an observed or
	// substitute day this is the day off.
	Date time.Time
	// Key is a stable, language-independent identifier such as
	// "christmas_day" or "ramazan_bayrami_1".
	Key string
	// Name is the English name.
	Name string
	// LocalName is the name in the country's language (see Country.Language).
	LocalName string
	// Kind says what the holiday means for work.
	Kind HolidayKind
	// ObservedFrom is, for an observed or substitute day, the date the holiday
	// itself fell on. It is the zero time otherwise.
	ObservedFrom time.Time
	// Regional is true when the holiday applies only to some regions of the
	// country.
	Regional bool
}

// IsObserved reports whether this entry is an observed or substitute day for a
// holiday on another date.
func (h Holiday) IsObserved() bool { return !h.ObservedFrom.IsZero() }

// String returns the date and the English name.
func (h Holiday) String() string { return h.Date.Format(time.DateOnly) + " " + h.Name }

type holidayJSON struct {
	Date         string `json:"date"`
	Key          string `json:"key"`
	Name         string `json:"name"`
	LocalName    string `json:"local_name"`
	Kind         string `json:"kind"`
	ObservedFrom string `json:"observed_from,omitempty"`
	Regional     bool   `json:"regional"`
}

// MarshalJSON encodes the holiday with dates as YYYY-MM-DD, the kind as its
// snake_case name, and observed_from only for observed days.
func (h Holiday) MarshalJSON() ([]byte, error) {
	out := holidayJSON{
		Date:      h.Date.Format(time.DateOnly),
		Key:       h.Key,
		Name:      h.Name,
		LocalName: h.LocalName,
		Kind:      h.Kind.String(),
		Regional:  h.Regional,
	}
	if h.IsObserved() {
		out.ObservedFrom = h.ObservedFrom.Format(time.DateOnly)
	}
	return json.Marshal(out)
}
