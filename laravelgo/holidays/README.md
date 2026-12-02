# laravelgo/holidays

Laravel Go adapter for [holidays](../../holidays): public holidays and business days for 26 countries as an application
service, with validation rules, view functions and a `holidays:list` command. It is the Go counterpart of the PHP package
[`spatie/holidays`](https://github.com/spatie/holidays) for Laravel Go.

This is a community package, not an official Laravel package. The core module has no Laravel dependency and works in any
Go program; see its README for the full API, the country list and the supported years. No third-party library does the
work: the core uses only the Go standard library (see Credits there).

## Install

```sh
go get github.com/ozkanozcan/ozsuite-go/laravelgo/holidays
```

In `bootstrap/app.go`:

```go
import holidays "github.com/ozkanozcan/ozsuite-go/laravelgo/holidays"

laravel.Options{
	Packages: []laravel.Package{holidays.New()},
}
```

## Configuration

All keys are optional (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `HOLIDAYS_COUNTRY` | `US` | ISO 3166-1 alpha-2 code, such as `TR`, `DE` or `GB` (`UK` works too). |
| `HOLIDAYS_REGION` | none | Region code, such as `BY` (Bavaria) or `SCT` (Scotland). Without it only nationwide holidays apply. |
| `HOLIDAYS_WEEKEND` | country's weekend | Weekend days for business-day helpers, such as `sat,sun` or `fri,sat`. |
| `HOLIDAYS_LOCALE` | `en` | Language of holiday names. The country's own language (`tr` for `TR`) gives local names, anything else English. |

An unknown country, region or weekend makes the application refuse to start, with an error that matches
`holidays.ErrUnknownCountry`, `ErrUnknownRegion` or `ErrInvalidWeekend`. Change settings in code by passing functions to
`New`:

```go
holidays.New(func(cfg *holidays.Config) { cfg.Country, cfg.Region = "DE", "BY" })
```

## The service

```go
cal := holidays.From(ctx) // *holidays.Calendar, the core calendar

ok, err := cal.IsHoliday(holidays.Date(2026, time.October, 29))
list, err := cal.Holidays(2026)
ships, err := cal.AddBusinessDays(date.Now(ctx), 3)
name, found, err := cal.HolidayName(holidays.Date(2026, time.March, 20))
```

`From` panics if the package is not installed, like `laravel.ServicesOf`. `Register` is idempotent. `Calendar`,
`Holiday`, `HolidayKind`, `Country`, `Region`, `Weekend`, the country and kind constants, the sentinel errors and
`NewCalendar`, `WithRegion`, `WithWeekend`, `WithLocale`, `ParseCountry`, `ParseWeekend`, `Date` and `Day` are re-exported
from the core, so applications import only this package. For a calendar other than the configured one:

```go
bavaria, err := holidays.NewCalendar(holidays.Germany, holidays.WithRegion("BY"))
```

Dates are `time.Time` read as calendar days (the time of day is ignored); results are at 00:00 UTC.

## Validation rules

Use them with `rule.Field` like any custom rule. Both accept a `time.Time`, a `date.Date`, or a string holding
`YYYY-MM-DD` or an RFC 3339 timestamp, and both accept an empty value, so add `rule.Required` when the field is mandatory.

| Rule | Passes when |
| --- | --- |
| `holidays.BusinessDay{}` | the day is not on the weekend and not a public or bank holiday (a half day passes) |
| `holidays.NotHoliday{}` | the day is not a public or bank holiday (weekends pass) |

```go
func (d *Delivery) Rules() validation.Rules {
	return validation.For(d,
		rule.Field(&d.DeliversOn, rule.Required, holidays.BusinessDay{}),
	)
}
```

The default messages are "The :attribute must be a business day." and "The :attribute must not be a public holiday."
A value that is not a date fails with "The :attribute must be a valid date.", and a date outside the calendar's supported
years (Turkiye: 2020 to 2035) with "The :attribute must be a date from 2020 to 2035." Override a message with
`rule.Message(holidays.BusinessDay{}, "...")`.

The rules use the installed package's calendar. Set `Calendar` to check another one, which also works without the package
installed: `holidays.BusinessDay{Calendar: bavaria}`. Without the package and without `Calendar` the rule returns an error
(not a validation failure).

## View functions

Three functions use the configured calendar in every view. Each takes a `time.Time`, a `date.Date` or a `YYYY-MM-DD`
string:

```html
{{if isHoliday .ShipsOn}}Ships after {{holidayName .ShipsOn}}{{end}}
{{if not (isBusinessDay .Delivery.Date)}}Closed{{end}}
```

`holidayName` returns the name in `HOLIDAYS_LOCALE` and an empty string when the day is not a holiday. A value that is not
a date fails the render.

## Console

```shell
go run . holidays:list 2026
go run . holidays:list 2026 --country=GB --region=SCT
```

The year defaults to the current year (the application clock). `--country` replaces `HOLIDAYS_COUNTRY` (and drops the
configured region, which belongs to the configured country); `--region` narrows the calendar. Output:

```
2026-10-29  Thu  Republic Day / Cumhuriyet Bayramı [public]
2026-12-28  Mon  Boxing Day [public, observed for 2026-12-26]
```

## Errors

`ErrUnknownCountry`, `ErrUnknownRegion`, `ErrYearOutOfRange` and `ErrInvalidWeekend` are re-exported from the core, with
the typed `*UnknownCountryError`, `*UnknownRegionError`, `*YearOutOfRangeError` and `*InvalidWeekendError` for `errors.As`.

## Coverage (compared with spatie/holidays)

| Feature of the PHP package | Status |
| --- | --- |
| Holidays of a country and year, in a range, `isHoliday`, holiday name | Supported (core `Calendar`). |
| Locale for names | Partly: English and the country's own language only. |
| Countries | 26 here; the PHP package covers more. |
| Regional holidays | Partly: Germany, United Kingdom and France (Alsace-Moselle). |
| Laravel Go integration | Added here: env configuration, service, validation rules, view functions, console command. |

## Not ported

The Rust crate's `HOLIDAYS_*` provider also registered a container singleton and a `BusinessDay` rule bound to it; here
the service is registered with `app.Services` and the rule reads it from the context. Template functions use Go
`html/template` names (`isHoliday`) instead of minijinja's `is_holiday`.

## Testing

Tests use `laraveltest` (service, validation, view rendering, the console command); no network. In the OzSuite workspace
the adapter needs a `replace` line in `go.work` for the unpublished core module (see the repository notes).
