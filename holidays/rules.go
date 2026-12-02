package holidays

import (
	"math"
	"slices"
	"sort"
	"time"
)

// customFunc is a rule computed by a function, for one-off moves and rules
// that fit no other strategy. It reports false when the year has no date.
type customFunc func(year int) (time.Time, bool)

// postFunc is a country hook that runs after the rules, such as Japan's
// substitute and sandwiched days. It returns the extended list.
type postFunc func(holidays []Holiday, year int) []Holiday

type whenKind uint8

const (
	whenFixedKind whenKind = iota
	whenNthKind
	whenOnOrAfterKind
	whenEasterKind
	whenOrthodoxKind
	whenIslamicKind
	whenCustomKind
	whenDatesKind
)

// when says where a holiday falls in a given year.
type when struct {
	kind    whenKind
	month   time.Month
	day     int // day of month, or the nth of whenNthKind
	weekday time.Weekday
	offset  int // days relative to Easter or to a feast
	table   FeastTable
	feast   Feast
	custom  customFunc
	dates   []time.Time
}

// whenFixed is the same month and day every year.
func whenFixed(month time.Month, day int) when {
	return when{kind: whenFixedKind, month: month, day: day}
}

// whenNth is the nth weekday of a month; a negative nth counts from the end
// (-1 is the last).
func whenNth(month time.Month, nth int, weekday time.Weekday) when {
	return when{kind: whenNthKind, month: month, day: nth, weekday: weekday}
}

// whenOnOrAfter is the first given weekday on or after a month and day.
func whenOnOrAfter(month time.Month, day int, weekday time.Weekday) when {
	return when{kind: whenOnOrAfterKind, month: month, day: day, weekday: weekday}
}

// whenEaster is days relative to Western Easter Sunday.
func whenEaster(offset int) when { return when{kind: whenEasterKind, offset: offset} }

// whenOrthodox is days relative to Orthodox Easter Sunday.
func whenOrthodox(offset int) when { return when{kind: whenOrthodoxKind, offset: offset} }

// whenIslamic is days relative to the first day of a feast from a table.
func whenIslamic(table FeastTable, feast Feast, offset int) when {
	return when{kind: whenIslamicKind, table: table, feast: feast, offset: offset}
}

// whenCustom is a function of the year.
func whenCustom(fn customFunc) when { return when{kind: whenCustomKind, custom: fn} }

// whenDates is one-off dates; only those in the year apply.
func whenDates(dates ...time.Time) when { return when{kind: whenDatesKind, dates: dates} }

// observe says what happens when a holiday falls on a weekend.
type observe uint8

const (
	// observeNever leaves the holiday where it is.
	observeNever observe = iota
	// observeNearestWeekday moves Saturday to Friday and Sunday to Monday (US
	// federal).
	observeNearestWeekday
	// observeSubstitute moves it to the next weekday that is not already a
	// holiday (UK substitute bank holidays).
	observeSubstitute
)

// rule is one holiday rule of a country.
type rule struct {
	key, name, localName string
	kind                 HolidayKind
	when                 when
	observe              observe
	regions              []string
	since, until         int
}

func newRule(key, name, localName string, w when) rule {
	return rule{
		key:       key,
		name:      name,
		localName: localName,
		kind:      Public,
		when:      w,
		since:     math.MinInt,
		until:     math.MaxInt,
	}
}

func (r rule) bank() rule                 { r.kind = Bank; return r }
func (r rule) observance() rule           { r.kind = Observance; return r }
func (r rule) halfDay() rule              { r.kind = HalfDay; return r }
func (r rule) observed(o observe) rule    { r.observe = o; return r }
func (r rule) inRegions(c ...string) rule { r.regions = c; return r }
func (r rule) from(year int) rule         { r.since = year; return r }
func (r rule) to(year int) rule           { r.until = year; return r }

func (r rule) applies(year int, region string) bool {
	if year < r.since || year > r.until {
		return false
	}
	return len(r.regions) == 0 || (region != "" && slices.Contains(r.regions, region))
}

func (r rule) dates(year int) []time.Time {
	w := r.when
	switch w.kind {
	case whenFixedKind:
		return []time.Time{Date(year, w.month, w.day)}
	case whenNthKind:
		if d, ok := nthWeekday(year, w.month, w.day, w.weekday); ok {
			return []time.Time{d}
		}
	case whenOnOrAfterKind:
		return []time.Time{onOrAfter(Date(year, w.month, w.day), w.weekday)}
	case whenEasterKind:
		return []time.Time{addDays(Easter(year), w.offset)}
	case whenOrthodoxKind:
		return []time.Time{addDays(OrthodoxEaster(year), w.offset)}
	case whenIslamicKind:
		var out []time.Time
		for _, first := range w.table.FirstDays(w.feast) {
			if d := addDays(first, w.offset); d.Year() == year {
				out = append(out, d)
			}
		}
		return out
	case whenCustomKind:
		if d, ok := w.custom(year); ok {
			return []time.Time{d}
		}
	case whenDatesKind:
		var out []time.Time
		for _, d := range w.dates {
			if d.Year() == year {
				out = append(out, d)
			}
		}
		return out
	}
	return nil
}

type entry struct {
	holiday Holiday
	observe observe
}

// evaluate returns every holiday the rules produce for base, after weekend
// observance, before filtering to a calendar year (US New Year's Day can be
// observed on 31 December of the year before).
func evaluate(def definition, region string, base int) []Holiday {
	var entries []entry
	for _, r := range def.rules {
		if !r.applies(base, region) {
			continue
		}
		for _, d := range r.dates(base) {
			entries = append(entries, entry{
				holiday: Holiday{
					Date:      d,
					Key:       r.key,
					Name:      r.name,
					LocalName: r.localName,
					Kind:      r.kind,
					Regional:  len(r.regions) > 0,
				},
				observe: r.observe,
			})
		}
	}

	for i := range entries {
		h := &entries[i].holiday
		shift := 0
		if entries[i].observe == observeNearestWeekday {
			switch h.Date.Weekday() {
			case time.Saturday:
				shift = -1
			case time.Sunday:
				shift = 1
			}
		}
		if shift != 0 {
			h.ObservedFrom = h.Date
			h.Date = addDays(h.Date, shift)
		}
	}

	substitute(entries)

	holidays := make([]Holiday, len(entries))
	for i, e := range entries {
		holidays[i] = e.holiday
	}
	sortByDate(holidays)

	if def.post != nil {
		holidays = def.post(holidays, base)
		sortByDate(holidays)
	}
	return holidays
}

func sortByDate(holidays []Holiday) {
	sort.SliceStable(holidays, func(i, j int) bool { return holidays[i].Date.Before(holidays[j].Date) })
}

// substitute moves weekend holidays with observeSubstitute to the next weekday
// that is not already a day off, in date order, so Christmas on Saturday and
// Boxing Day on Sunday become Monday and Tuesday.
func substitute(entries []entry) {
	moves := func(e entry) bool {
		return e.observe == observeSubstitute && isSaturdayOrSunday(e.holiday.Date)
	}

	taken := make(map[int64]struct{})
	var pending []int
	for i, e := range entries {
		switch {
		case moves(e):
			pending = append(pending, i)
		case e.holiday.Kind.IsDayOff():
			taken[e.holiday.Date.Unix()] = struct{}{}
		}
	}
	sort.SliceStable(pending, func(a, b int) bool {
		return entries[pending[a]].holiday.Date.Before(entries[pending[b]].holiday.Date)
	})

	for _, i := range pending {
		h := &entries[i].holiday
		d := addDays(h.Date, 1)
		for {
			if _, used := taken[d.Unix()]; !isSaturdayOrSunday(d) && !used {
				break
			}
			d = addDays(d, 1)
		}
		taken[d.Unix()] = struct{}{}
		h.ObservedFrom = h.Date
		h.Date = d
	}
}
