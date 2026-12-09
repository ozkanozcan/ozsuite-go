# holidays

Public holidays and business days for Go: 26 countries, regional calendars, localized names and business-day arithmetic.
Standard library only, no framework needed. Part of OzSuite for Go.
It is the Go counterpart of the PHP package [`spatie/holidays`](https://github.com/spatie/holidays) (and of
[`azuyalabs/yasumi`](https://github.com/azuyalabs/yasumi)) and a port of the `laravel-holidays` Rust crate.

For Laravel Go (service from `.env`, validation rules, view functions, console command) use the adapter module,
see [laravelgo/holidays](../laravelgo/holidays). This is a community package, not an official Laravel package.

Holidays are computed from rules (fixed dates, nth weekdays, Western and Orthodox Easter, weekend observance and
substitute days), not copied from data files. The only embedded dates are the Islamic feasts Turkiye observes, from the
table the Presidency of Religious Affairs (Diyanet) publishes.

**Laravel Go compatibility:** the adapter module [laravelgo/holidays](../laravelgo/holidays) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/holidays
```

Requires Go 1.24 or newer.

## Usage

```go
turkiye, err := holidays.New(holidays.Turkiye)
if err != nil {
	return err
}

// Every holiday of a year, in date order.
list, err := turkiye.Holidays(2026)
for _, h := range list {
	fmt.Println(h.Date.Format("2006-01-02"), h.Name, "/", h.LocalName, h.Kind)
}

// Is it a holiday, and which one?
ok, err := turkiye.IsHoliday(holidays.Date(2026, time.October, 29)) // true
name, found, err := turkiye.HolidayName(holidays.Date(2026, time.March, 20)) // "Ramadan Feast Day 1"

// Holidays between two dates (both included), the next holiday.
between, err := turkiye.Between(holidays.Date(2026, 3, 1), holidays.Date(2026, 5, 31))
next, found, err := turkiye.NextHoliday(holidays.Date(2026, time.October, 28))

// Regions, weekend and locale are options.
bavaria, err := holidays.New(holidays.Germany,
	holidays.WithRegion("BY"),
	holidays.WithLocale("de"))           // names in German
gulf, err := holidays.New(holidays.Turkiye,
	holidays.WithWeekend(holidays.WeekendFridaySaturday))

// Business days.
ships, err := bavaria.AddBusinessDays(holidays.Date(2026, time.January, 5), 1) // 2026-01-07, Epiphany is skipped
count, err := bavaria.BusinessDaysBetween(holidays.Date(2026, 1, 1), holidays.Date(2026, 2, 1))

// Package-level shortcuts for the national calendar.
list, err = holidays.Holidays(holidays.Germany, 2026)
ok, err = holidays.IsHoliday(holidays.Italy, holidays.Date(2026, time.October, 4))

// Easter.
holidays.Easter(2026)         // 2026-04-05
holidays.OrthodoxEaster(2026) // 2026-04-12
```

Each `Holiday` has a `Date`, a stable `Key` (such as `christmas_day`), an English `Name`, a `LocalName` in the
country's language, a `Kind`, and for observed or substitute days `ObservedFrom` (the date the holiday itself fell on).
`Holiday` encodes to JSON with `date`, `key`, `name`, `local_name`, `kind`, `observed_from` (only when observed) and
`regional`.

| API | Meaning |
| --- | --- |
| `New(country, opts...)`, `ForCode(code, opts...)` | A calendar; `ForCode` takes an ISO code as read from configuration. |
| `WithRegion(code)`, `WithWeekend(w)`, `WithLocale(lang)` | Options. `Calendar.With(opts...)` returns a changed copy. |
| `Calendar.Holidays(year)` | Every holiday of the year, in date order. |
| `Calendar.HolidaysOn(date)`, `Holiday(date)` | Every entry on a date (half days included), or the one that makes it a day off. |
| `Calendar.IsHoliday(date)`, `HolidayName(date)` | Public or bank holiday check, and its name in the calendar's locale. |
| `Calendar.NextHoliday(date)`, `Between(from, to)` | First holiday after a date; holidays in a range. |
| `Calendar.IsWeekend`, `IsBusinessDay`, `NextBusinessDay` | Working-day checks. |
| `Calendar.AddBusinessDays(date, n)` | Moves `n` business days forwards or backwards. |
| `Calendar.BusinessDaysBetween(from, to)` | Business days from `from` (included) to `to` (excluded). |
| `Calendar.Name(h)`, `NameIn(h, lang)` | A holiday's name in the calendar's locale, or in another language. |
| `Holidays`, `IsHoliday`, `NextHoliday`, `Between` | The same for a country's national calendar, without building a calendar. |
| `Countries()`, `ParseCountry(code)`, `Country.Regions()`, `Country.Region(code)`, `Country.SupportedYears()` | Metadata. |
| `Easter(year)`, `OrthodoxEaster(year)` | Western and Orthodox Easter Sunday. |

A `Calendar` is immutable and safe for concurrent use.

### Dates

Go has no calendar-date type, so the package uses `time.Time` and treats it as a calendar day: every method reads the
year, month and day of its argument in the argument's own location and ignores the time of day. Every date the package
returns is that day at 00:00 UTC. `holidays.Date(2026, time.October, 29)` builds such a value and `holidays.Day(t)`
normalizes an existing one. Compare results with `Equal`.

### Holiday kinds

| Kind | Business day? | Examples |
| --- | --- | --- |
| `Public` | no | Statutory holidays. |
| `Bank` | no | Bank closing days and de facto days off: Irish Good Friday, Swedish Midsummer Eve, Brazilian Carnival. |
| `HalfDay` | yes | Turkish arife afternoons and 28 October. |
| `Observance` | yes | Dutch Liberation Day, Portuguese Carnival. |

### Locales

`WithLocale("tr")` (also `tr-TR`, `tr_TR`) makes `Calendar.Name` and `HolidayName` return the country's own language
names when the locale is the country's language (`Country.Language()`), and the English names otherwise. Each holiday
carries both names, so `Name` and `LocalName` are always available. Other languages are not translated.

### Countries

| Code | Country | Regions | Notes |
| --- | --- | --- | --- |
| AT | Austria | | |
| AU | Australia | | National holidays only; state holidays are not modelled. |
| BE | Belgium | | The ten legal holidays, Dutch names. |
| BR | Brazil | | National; Carnival and Corpus Christi as bank days. |
| CA | Canada | | Federal holidays of the Canada Labour Code, French local names. |
| CH | Switzerland | | Holidays observed in every canton (1 January, Ascension, 1 August, 25 December). Cantonal holidays are not modelled. |
| CZ | Czechia | | |
| DE | Germany | all 16 Laender | |
| DK | Denmark | | |
| ES | Spain | | National holidays; regional days change yearly and are not modelled. |
| FI | Finland | | |
| FR | France | `AM` Alsace-Moselle | |
| GB | United Kingdom | `ENG` England and Wales, `SCT` Scotland, `NIR` Northern Ireland | Substitute days and one-off bank holidays since 2020. |
| GR | Greece | | Orthodox Easter. |
| IE | Ireland | | Irish names. |
| IN | India | | Only the fixed national holidays: 26 January, 15 August, 2 October. |
| IT | Italy | | St Francis (4 October) from 2026. |
| JP | Japan | | Happy Monday rules, substitute and citizens' holidays, equinoxes. |
| MX | Mexico | | Ley Federal del Trabajo rest days, plus bank days. |
| NL | Netherlands | | |
| NO | Norway | | |
| PL | Poland | | Christmas Eve from 2025. |
| PT | Portugal | | |
| SE | Sweden | | |
| TR | Turkiye | | Ramazan and Kurban Bayrami from the Diyanet table, half-day eves. |
| US | United States | | Federal holidays, observed on the nearest weekday. |

Every country uses a Saturday-Sunday weekend; `WithWeekend` changes it.

### Supported years

The rules cover 1980 to 2099. Known law changes are applied by year (such as Juneteenth from 2021 or Japan's moved
holidays), but years before 2020 are verified only for Japan (from 1980), the United States (from 2011) and the United
Kingdom (from 2021). Turkiye's Islamic feasts depend on the lunar calendar and come from Diyanet's published table, so
Turkiye covers **2020 to 2035**; any other year returns an error matching `ErrYearOutOfRange`. Japan's equinox days use
the standard approximation the Cabinet Office's dates have matched since 1980; the official dates are announced a year
ahead.

## Error handling

Every failure is a typed error that matches a sentinel with `errors.Is`:

| Sentinel | Typed error | Meaning |
| --- | --- | --- |
| `ErrUnknownCountry` | `*UnknownCountryError` | Unsupported country code. |
| `ErrUnknownRegion` | `*UnknownRegionError` | The country has no such region. |
| `ErrYearOutOfRange` | `*YearOutOfRangeError` | Year outside the supported range (carries `Min` and `Max`). |
| `ErrInvalidWeekend` | `*InvalidWeekendError` | Unparsable weekend, or one that covers every day of the week. |

```go
_, err := turkiye.Holidays(2040)
var out *holidays.YearOutOfRangeError
if errors.As(err, &out) {
	fmt.Printf("only %d to %d\n", out.Min, out.Max)
}
```

## Coverage (compared with spatie/holidays)

| Feature of the PHP package | Status |
| --- | --- |
| Holidays of a country and year (`get`) | Supported: `Calendar.Holidays`. |
| Holidays between two dates (`getInRange`) | Supported: `Calendar.Between`. |
| `isHoliday(date)` and the holiday name for a date | Supported: `IsHoliday`, `HolidayName`. |
| List of supported countries | Supported: `Countries()`. |
| Locale for holiday names | Partly: English and the country's own language only. The PHP package ships more translations per country. |
| Number of countries | 26 here; the PHP package covers more. |
| Regional holidays | Partly: Germany (16 Laender), United Kingdom (3 regions) and France (Alsace-Moselle). Swiss cantons, Spanish communities, Australian and US states are not modelled. |
| Carbon dates | Not applicable: dates are `time.Time` read as calendar days (see Dates). |
| yasumi holiday categories (official, bank, observance, seasonal, other) | Partly: `Public`, `Bank`, `Observance` and `HalfDay`. No seasonal or other. |
| Not in the PHP package, added here | Business-day arithmetic, custom weekends, next holiday, observed and substitute days with `ObservedFrom`, JSON encoding. |

## Credits

There is no third-party library behind this module: it uses only the Go standard library. It ports the rule engine
(`calendar`, `easter`, `islamic`, `rules` and the country definitions) of the `laravel-holidays` Rust crate by the same
author. The golden test lists come from that crate's tests, which were checked against government sources (Diyanet, GOV.UK, the Japanese Cabinet Office,
OPM, the Canada Labour Code) and the Nager.Date public holiday data; code and data tables of those references are not
used. Package API shape follows `spatie/holidays`.

## Testing

```shell
go test ./...
```

The tests assert the full holiday list of every country for 2025 and 2026 (72 lists, including the regional calendars of
the United Kingdom, six German Laender and Alsace-Moselle), every Turkish religious holiday of 2020 to 2035, Easter dates,
observed and substitute day edge cases, Japan's equinoxes and Happy Monday rules, and the business-day arithmetic. No
network access.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-holidays): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
