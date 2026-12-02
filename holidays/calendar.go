package holidays

import (
	"slices"
	"strings"
	"time"
)

// Calendar holds the holidays and business days of one country, optionally
// narrowed to a region, with its weekend and locale. Without a region it holds
// only the holidays observed in the whole country; with a region it adds that
// region's holidays.
//
// A Calendar is immutable after New and safe for concurrent use.
type Calendar struct {
	def     definition
	country Country
	region  *Region
	weekend Weekend
	locale  string
}

// Option configures a Calendar in [New] and [Calendar.With].
type Option func(*Calendar) error

// WithRegion narrows the calendar to a region, such as "BY" (or "DE-BY") for
// Bavaria. It fails with an error matching ErrUnknownRegion when the country
// has no such region.
func WithRegion(code string) Option {
	return func(c *Calendar) error {
		region, err := c.def.region(code)
		if err != nil {
			return err
		}
		c.region = &region
		return nil
	}
}

// WithWeekend replaces the weekend, for organisations that do not follow the
// country's usual weekend. A weekend that covers every day of the week fails
// with an error matching ErrInvalidWeekend.
func WithWeekend(weekend Weekend) Option {
	return func(c *Calendar) error {
		if weekend&weekendEveryDay == weekendEveryDay {
			return &InvalidWeekendError{Value: weekend.String()}
		}
		c.weekend = weekend & weekendEveryDay
		return nil
	}
}

// WithLocale sets the language of the names [Calendar.Name] and
// [Calendar.HolidayName] return: an ISO 639-1 code, optionally with a region
// ("tr", "tr-TR", "tr_TR"). The country's own language gives the local names;
// every other language gives the English names. The default is English.
func WithLocale(locale string) Option {
	return func(c *Calendar) error {
		c.locale = languageOf(locale)
		return nil
	}
}

func languageOf(locale string) string {
	lang := strings.TrimSpace(locale)
	if i := strings.IndexAny(lang, "-_"); i >= 0 {
		lang = lang[:i]
	}
	return strings.ToLower(lang)
}

// New returns the national calendar of country, with the country's usual
// weekend and English names, changed by opts. It fails with an error matching
// ErrUnknownCountry for an unsupported country.
func New(country Country, opts ...Option) (*Calendar, error) {
	def, err := country.definition()
	if err != nil {
		return nil, err
	}
	c := &Calendar{def: def, country: country, weekend: def.weekend, locale: "en"}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// ForCode is [New] for a country given by its ISO code, as read from
// configuration. See [ParseCountry] for the accepted spellings.
func ForCode(code string, opts ...Option) (*Calendar, error) {
	country, err := ParseCountry(code)
	if err != nil {
		return nil, err
	}
	return New(country, opts...)
}

// With returns a copy of the calendar changed by opts.
func (c *Calendar) With(opts ...Option) (*Calendar, error) {
	next := *c
	for _, opt := range opts {
		if err := opt(&next); err != nil {
			return nil, err
		}
	}
	return &next, nil
}

// Country returns the calendar's country.
func (c *Calendar) Country() Country { return c.country }

// Region returns the region the calendar is narrowed to, if any.
func (c *Calendar) Region() (Region, bool) {
	if c.region == nil {
		return Region{}, false
	}
	r := *c.region
	r.Aliases = slices.Clone(r.Aliases)
	return r, true
}

// Weekend returns the weekend days.
func (c *Calendar) Weekend() Weekend { return c.weekend }

// Locale returns the language code names are returned in.
func (c *Calendar) Locale() string { return c.locale }

// Holidays returns every holiday in year, in date order. Observed and
// substitute days are listed on the day off, with ObservedFrom set. A year
// outside [Country.SupportedYears] fails with an error matching
// ErrYearOutOfRange.
func (c *Calendar) Holidays(year int) ([]Holiday, error) {
	if year < c.def.minYear || year > c.def.maxYear {
		return nil, &YearOutOfRangeError{Country: c.def.code, Year: year, Min: c.def.minYear, Max: c.def.maxYear}
	}

	region := ""
	if c.region != nil {
		region = c.region.Code
	}

	var holidays []Holiday
	// Observed days can cross the year boundary (US New Year's Day on 31
	// December).
	for base := year - 1; base <= year+1; base++ {
		for _, h := range evaluate(c.def, region, base) {
			if h.Date.Year() == year {
				holidays = append(holidays, h)
			}
		}
	}

	sortByDate(holidays)
	type seenKey struct {
		date int64
		key  string
	}
	seen := make(map[seenKey]struct{}, len(holidays))
	return slices.DeleteFunc(holidays, func(h Holiday) bool {
		k := seenKey{h.Date.Unix(), h.Key}
		if _, dup := seen[k]; dup {
			return true
		}
		seen[k] = struct{}{}
		return false
	}), nil
}

// HolidaysOn returns every holiday on date (usually none or one), of any
// kind.
func (c *Calendar) HolidaysOn(date time.Time) ([]Holiday, error) {
	day := Day(date)
	all, err := c.Holidays(day.Year())
	if err != nil {
		return nil, err
	}
	var out []Holiday
	for _, h := range all {
		if h.Date.Equal(day) {
			out = append(out, h)
		}
	}
	return out, nil
}

// Holiday returns the holiday on date that makes it a day off (a public or
// bank holiday), and false when there is none.
func (c *Calendar) Holiday(date time.Time) (Holiday, bool, error) {
	on, err := c.HolidaysOn(date)
	if err != nil {
		return Holiday{}, false, err
	}
	for _, h := range on {
		if h.Kind.IsDayOff() {
			return h, true, nil
		}
	}
	return Holiday{}, false, nil
}

// IsHoliday reports whether date is a public or bank holiday. Half days and
// observances are not.
func (c *Calendar) IsHoliday(date time.Time) (bool, error) {
	_, ok, err := c.Holiday(date)
	return ok, err
}

// Name returns the name of h in the calendar's locale: the local name when the
// locale is the country's language, the English name otherwise.
func (c *Calendar) Name(h Holiday) string { return c.NameIn(h, c.locale) }

// NameIn returns the name of h in language, an ISO 639-1 code: the local name
// when it is the country's language, the English name otherwise.
func (c *Calendar) NameIn(h Holiday, language string) string {
	if languageOf(language) == c.def.language {
		return h.LocalName
	}
	return h.Name
}

// HolidayName returns the name, in the calendar's locale, of the holiday that
// makes date a day off, and false when date is not a holiday.
func (c *Calendar) HolidayName(date time.Time) (string, bool, error) {
	h, ok, err := c.Holiday(date)
	if err != nil || !ok {
		return "", false, err
	}
	return c.Name(h), true, nil
}

// NextHoliday returns the first public or bank holiday after date (not on it).
// It reports false when the next holiday would be beyond the supported years.
// It fails when date itself is outside them.
func (c *Calendar) NextHoliday(date time.Time) (Holiday, bool, error) {
	day := Day(date)
	for year := day.Year(); year <= day.Year()+1; year++ {
		if year != day.Year() && (year < c.def.minYear || year > c.def.maxYear) {
			break
		}
		all, err := c.Holidays(year)
		if err != nil {
			return Holiday{}, false, err
		}
		for _, h := range all {
			if h.Date.After(day) && h.Kind.IsDayOff() {
				return h, true, nil
			}
		}
	}
	return Holiday{}, false, nil
}

// Between returns every holiday, of any kind, from from to to, both included,
// in date order. A range that reaches outside the supported years fails with
// an error matching ErrYearOutOfRange; an inverted range is empty.
func (c *Calendar) Between(from, to time.Time) ([]Holiday, error) {
	start, end := Day(from), Day(to)
	if start.After(end) {
		return nil, nil
	}
	var out []Holiday
	for year := start.Year(); year <= end.Year(); year++ {
		all, err := c.Holidays(year)
		if err != nil {
			return nil, err
		}
		for _, h := range all {
			if !h.Date.Before(start) && !h.Date.After(end) {
				out = append(out, h)
			}
		}
	}
	return out, nil
}

// IsWeekend reports whether date falls on the calendar's weekend.
func (c *Calendar) IsWeekend(date time.Time) bool {
	return c.weekend.Contains(Day(date).Weekday())
}

// IsBusinessDay reports whether date is a working day: not on the weekend and
// not a public or bank holiday. A half day is a business day.
func (c *Calendar) IsBusinessDay(date time.Time) (bool, error) {
	return c.daysOff().isBusinessDay(Day(date))
}

// NextBusinessDay returns the first business day after date.
func (c *Calendar) NextBusinessDay(date time.Time) (time.Time, error) {
	return c.AddBusinessDays(date, 1)
}

// AddBusinessDays moves days business days from date: forwards when positive,
// backwards when negative. date itself is never counted, so adding 1 to a
// Friday gives the next Monday (on a Saturday-Sunday weekend with no holiday).
// Adding 0 returns the day of date unchanged. It fails with an error matching
// ErrYearOutOfRange when the result leaves the supported years.
func (c *Calendar) AddBusinessDays(date time.Time, days int) (time.Time, error) {
	index := c.daysOff()
	step := 1
	remaining := days
	if days < 0 {
		step = -1
		remaining = -days
	}
	current := Day(date)
	for remaining > 0 {
		current = addDays(current, step)
		ok, err := index.isBusinessDay(current)
		if err != nil {
			return time.Time{}, err
		}
		if ok {
			remaining--
		}
	}
	return current, nil
}

// BusinessDaysBetween counts the business days from from (included) to to
// (excluded). The result is negative when to is before from, so
// AddBusinessDays(from, n) and this count agree.
func (c *Calendar) BusinessDaysBetween(from, to time.Time) (int, error) {
	start, end, sign := Day(from), Day(to), 1
	if start.After(end) {
		start, end, sign = end, start, -1
	}
	index := c.daysOff()
	count := 0
	for current := start; current.Before(end); current = addDays(current, 1) {
		ok, err := index.isBusinessDay(current)
		if err != nil {
			return 0, err
		}
		if ok {
			count++
		}
	}
	return sign * count, nil
}

// daysOff caches the days off per year for business-day loops.
type daysOff struct {
	calendar *Calendar
	years    map[int]map[int64]struct{}
}

func (c *Calendar) daysOff() *daysOff {
	return &daysOff{calendar: c, years: make(map[int]map[int64]struct{})}
}

func (d *daysOff) isBusinessDay(date time.Time) (bool, error) {
	if d.calendar.weekend.Contains(date.Weekday()) {
		return false, nil
	}
	year := date.Year()
	set, ok := d.years[year]
	if !ok {
		all, err := d.calendar.Holidays(year)
		if err != nil {
			return false, err
		}
		set = make(map[int64]struct{})
		for _, h := range all {
			if h.Kind.IsDayOff() {
				set[h.Date.Unix()] = struct{}{}
			}
		}
		d.years[year] = set
	}
	_, off := set[date.Unix()]
	return !off, nil
}
