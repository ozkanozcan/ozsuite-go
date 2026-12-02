// Package holidays is the Laravel Go adapter of the holidays core module
// (github.com/ozkanozcan/ozsuite-go/holidays): public holidays and business
// days for 26 countries as an application service, with validation rules, view
// functions and a holidays:list command. It is the Go counterpart of the PHP
// package spatie/holidays and a community package, not an official Laravel
// package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{holidays.New()},
//
// then reach the configured calendar from any context with [From]:
//
//	cal := holidays.From(ctx)
//	ok, err := cal.IsHoliday(holidays.Date(2026, time.October, 29))
//
// The calendar is built from HOLIDAYS_COUNTRY, HOLIDAYS_REGION,
// HOLIDAYS_WEEKEND and HOLIDAYS_LOCALE.
package holidays

import (
	"context"
	"fmt"
	"strings"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/holidays"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Calendar holds the holidays and business days of one country.
	Calendar = core.Calendar
	// Holiday is one holiday on one date.
	Holiday = core.Holiday
	// HolidayKind says what a holiday means for work and banking.
	HolidayKind = core.HolidayKind
	// Country is a supported country, identified by its ISO 3166-1 alpha-2
	// code.
	Country = core.Country
	// Region is a region with its own holidays.
	Region = core.Region
	// Weekend is the set of non-working days of the week.
	Weekend = core.Weekend
	// Option configures a Calendar.
	Option = core.Option
	// FeastTable is a published table of Islamic feast first days.
	FeastTable = core.FeastTable
	// UnknownCountryError is returned for an unsupported country code.
	UnknownCountryError = core.UnknownCountryError
	// UnknownRegionError is returned for a region the country does not
	// define.
	UnknownRegionError = core.UnknownRegionError
	// YearOutOfRangeError is returned for a year the country cannot compute.
	YearOutOfRangeError = core.YearOutOfRangeError
	// InvalidWeekendError is returned for a weekend that cannot be used.
	InvalidWeekendError = core.InvalidWeekendError
)

// Kinds of holiday.
const (
	// Public is a statutory public holiday: a day off by law.
	Public = core.Public
	// Bank is a day banks and most offices close without a statute.
	Bank = core.Bank
	// Observance is marked in the calendar but is a working day.
	Observance = core.Observance
	// HalfDay is half a working day.
	HalfDay = core.HalfDay
)

// Weekends.
const (
	// WeekendNone has no weekend.
	WeekendNone = core.WeekendNone
	// WeekendSaturdaySunday is Saturday and Sunday.
	WeekendSaturdaySunday = core.WeekendSaturdaySunday
	// WeekendFridaySaturday is Friday and Saturday.
	WeekendFridaySaturday = core.WeekendFridaySaturday
	// WeekendSunday is Sunday only.
	WeekendSunday = core.WeekendSunday
)

// Supported countries.
const (
	// Australia is AU.
	Australia = core.Australia
	// Austria is AT.
	Austria = core.Austria
	// Belgium is BE.
	Belgium = core.Belgium
	// Brazil is BR.
	Brazil = core.Brazil
	// Canada is CA.
	Canada = core.Canada
	// Czechia is CZ.
	Czechia = core.Czechia
	// Denmark is DK.
	Denmark = core.Denmark
	// Finland is FI.
	Finland = core.Finland
	// France is FR.
	France = core.France
	// Germany is DE.
	Germany = core.Germany
	// Greece is GR.
	Greece = core.Greece
	// India is IN.
	India = core.India
	// Ireland is IE.
	Ireland = core.Ireland
	// Italy is IT.
	Italy = core.Italy
	// Japan is JP.
	Japan = core.Japan
	// Mexico is MX.
	Mexico = core.Mexico
	// Netherlands is NL.
	Netherlands = core.Netherlands
	// Norway is NO.
	Norway = core.Norway
	// Poland is PL.
	Poland = core.Poland
	// Portugal is PT.
	Portugal = core.Portugal
	// Spain is ES.
	Spain = core.Spain
	// Sweden is SE.
	Sweden = core.Sweden
	// Switzerland is CH.
	Switzerland = core.Switzerland
	// Turkiye is TR.
	Turkiye = core.Turkiye
	// UnitedKingdom is GB.
	UnitedKingdom = core.UnitedKingdom
	// UnitedStates is US.
	UnitedStates = core.UnitedStates
)

// Sentinel errors of the core module, for errors.Is.
var (
	// ErrUnknownCountry means the country code is not supported.
	ErrUnknownCountry = core.ErrUnknownCountry
	// ErrUnknownRegion means the country has no such region.
	ErrUnknownRegion = core.ErrUnknownRegion
	// ErrYearOutOfRange means the year is outside the supported range.
	ErrYearOutOfRange = core.ErrYearOutOfRange
	// ErrInvalidWeekend means an unusable weekend.
	ErrInvalidWeekend = core.ErrInvalidWeekend
)

// NewCalendar returns the national calendar of country, changed by opts, for a
// calendar other than the configured one. See the core module's New.
func NewCalendar(country Country, opts ...Option) (*Calendar, error) {
	return core.New(country, opts...)
}

// WithRegion narrows a calendar to a region such as "BY" or "SCT".
func WithRegion(code string) Option { return core.WithRegion(code) }

// WithWeekend replaces a calendar's weekend.
func WithWeekend(weekend Weekend) Option { return core.WithWeekend(weekend) }

// WithLocale sets the language of the names a calendar returns.
func WithLocale(locale string) Option { return core.WithLocale(locale) }

// ParseCountry finds a country by its ISO code, ignoring case.
func ParseCountry(code string) (Country, error) { return core.ParseCountry(code) }

// ParseWeekend parses a weekend such as "sat,sun" or "fri,sat".
func ParseWeekend(text string) (Weekend, error) { return core.ParseWeekend(text) }

// Date returns the calendar day year-month-day as 00:00 UTC, the form every
// date of the package takes.
func Date(year int, month time.Month, day int) time.Time { return core.Date(year, month, day) }

// Day returns the calendar day of t as 00:00 UTC.
func Day(t time.Time) time.Time { return core.Day(t) }

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Country is the ISO 3166-1 alpha-2 country code (HOLIDAYS_COUNTRY),
	// such as "TR", "US" or "DE". The default is "US".
	Country string
	// Region is the region code (HOLIDAYS_REGION), such as "BY" for Bavaria
	// or "SCT" for Scotland. Empty means national holidays only.
	Region string
	// Weekend lists the weekend days (HOLIDAYS_WEEKEND), such as "sat,sun" or
	// "fri,sat". Empty means the country's usual weekend.
	Weekend string
	// Locale is the language of holiday names (HOLIDAYS_LOCALE), such as "tr".
	// The country's own language gives the local names, any other language the
	// English names. Empty means English.
	Locale string
}

// Calendar builds the calendar the settings describe. It fails with an error
// matching ErrUnknownCountry, ErrUnknownRegion or ErrInvalidWeekend for a bad
// setting.
func (c Config) Calendar() (*Calendar, error) {
	var opts []core.Option
	if region := strings.TrimSpace(c.Region); region != "" {
		opts = append(opts, core.WithRegion(region))
	}
	if text := strings.TrimSpace(c.Weekend); text != "" {
		weekend, err := core.ParseWeekend(text)
		if err != nil {
			return nil, err
		}
		opts = append(opts, core.WithWeekend(weekend))
	}
	if locale := strings.TrimSpace(c.Locale); locale != "" {
		opts = append(opts, core.WithLocale(locale))
	}
	return core.ForCode(c.Country, opts...)
}

// Service is the value Register adds to the application's services. Use From
// to reach the calendar instead of using it directly.
type Service struct {
	// Calendar is the calendar the settings describe.
	Calendar *core.Calendar
}

// Package installs the holidays calendar in a Laravel Go application. Create
// it with [New].
type Package struct {
	configure []func(*Config)
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the calendar is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the HOLIDAYS_* settings, applies the configure functions,
// builds the calendar and registers it as a service, together with the
// "isHoliday", "isBusinessDay" and "holidayName" view functions and the
// holidays:list command. It returns an error, which stops the application from
// starting, when the country, region or weekend is invalid. It is safe to call
// more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Country: env.String("HOLIDAYS_COUNTRY", "US"),
		Region:  env.String("HOLIDAYS_REGION", ""),
		Weekend: env.String("HOLIDAYS_WEEKEND", ""),
		Locale:  env.String("HOLIDAYS_LOCALE", ""),
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	cal, err := cfg.Calendar()
	if err != nil {
		return fmt.Errorf("holidays: invalid HOLIDAYS_* settings: %w", err)
	}

	app.Services(&Service{Calendar: cal})
	app.ViewFuncs(viewFuncs(cal))
	app.Commands(&ListCommand{})
	return nil
}

// From returns the calendar installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Calendar {
	return laravel.ServicesOf[*Service](ctx).Calendar
}
