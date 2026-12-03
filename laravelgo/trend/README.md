# laravelgo/trend

Laravel Go adapter for [trend](../../trend): count, sum, average, min and max per minute, hour, day, week, month or
year between two dates, with `0` for the periods that have no rows, run through the framework's query builder.

**Laravel Go counterpart of [flowframe/laravel-trend](https://github.com/Flowframe/laravel-trend).** The API, the
aggregates and the period labels follow that package; credit goes to its author, Lars Klopstra, and its contributors.
The original MIT notice is in [NOTICE](NOTICE).

A community package, not an official Laravel package. The core module has no Laravel dependency and works over
`database/sql` in any Go program; see its README for the pure functions and the label formats.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/trend
```

Requires Go 1.27 or newer, as Laravel Go does. In `bootstrap/app.go`:

```go
import trend "github.com/ozkanozcan/ozsuite-go/laravelgo/trend"

laravel.Options{
	Packages: []laravel.Package{trend.New()},
}
```

The package only registers defaults (see below); trends work without it too.

## Usage

Start from a model query, a table query or any `*db.Query`, give the range and the interval, then run an aggregate.

```go
start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
end := time.Date(2024, 12, 31, 23, 59, 59, 0, time.UTC)

// Signups per month of a model
signups, err := trend.Model(model.Query[User]()).Between(start, end).PerMonth().Count(ctx)

// A model query keeps its filters
weight, err := trend.Model(model.Query[User]().Where("name", "like", "a%")).
	Between(start, end).PerYear().Average(ctx, "weight")

// A table query works the same way
revenue, err := trend.Query(db.Table("orders").WhereEq("paid", true)).
	Between(start, end).PerDay().Sum(ctx, "total")

for _, v := range revenue {
	fmt.Println(v.Date, v.Aggregate) // "2024-03-09 120.5"
}

labels, data := trend.Series(revenue) // for a chart
```

`trend.Table("orders")` is shorthand for `trend.Query(db.Table("orders"))`. The result is a `[]trend.Value` sorted by
date; `Value{Date string, Aggregate float64}` (JSON: `date`, `aggregate`) carries the period label and the aggregate.

| PHP | Go |
| --- | --- |
| `Trend::model(User::class)` | `trend.Model(model.Query[User]())` |
| `Trend::query(User::where(..))` | `trend.Model(model.Query[User]().Where(..))` or `trend.Query(db.Table("users").Where(..))` |
| `->between(start, end)` | `.Between(start, end)` (`time.Time`, read as UTC) |
| `->perMinute()` .. `->perYear()` | `.PerMinute()` .. `.PerYear()`, or `.Interval(trend.Day)` |
| `->dateColumn('paid_at')` | `.DateColumn("paid_at")` (default `TREND_DATE_COLUMN`) |
| `->dateAlias('d')` | not needed, see below |
| `->count()` / `->count('col')` | `.Count(ctx)` / `.CountColumn(ctx, "col")` |
| `->sum('c')`, `average`, `min`, `max` | `.Sum(ctx, "c")`, `.Average`, `.Min`, `.Max` |
| `->aggregate('c', 'sum')` | `.Aggregate(ctx, trend.Sum, "c")` |

### Dates and connections

Dates are `time.Time` read as UTC, the way the framework stores times; both ends of the range are included. The query
runs on the connection the context carries. For another connection call `.On(conn)` on the trend; a connection set
with `Query.On` on the query you pass in is not carried over.

### How the query is built

The grouped query selects from your query as a derived table: your query supplies the rows, the formatted date and the
measured value, and the outer query groups by the date. Your filters, joins and soft-delete scopes therefore apply as
written, and a column of a joined table named `date` cannot clash with the date alias (the PHP package needs
`dateAlias` for that; PostgreSQL would otherwise group by the column). Your query's select list, group and order
clauses are replaced; limits and unions are not supported.

The dialect comes from the connection: SQLite (`strftime`), MySQL and MariaDB (`date_format`), PostgreSQL
(`to_char`). Any other driver fails with `ErrUnsupportedDriver`.

### Differences from the PHP package

- Periods start at the beginning of the period holding the start date, so a partial last period still gets its zero
  row, and month steps never overflow.
- Column names must be plain identifiers (`created_at`, `orders.paid_at`); anything else is `ErrInvalidColumn`.
- PostgreSQL hours use `YYYY-MM-DD HH24:00`, which matches the label (the PHP adapter's `HH24:00:00` does not).
- A range of more than `TREND_MAX_PERIODS` periods is refused (`ErrTooManyPeriods`).
- The aggregate is a `float64`; a `NULL` aggregate is `0`.
- Week labels are the calendar year plus the ISO week, as in PHP, while the database groups with its own week
  function; they can disagree around the new year.

## Configuration

All keys are optional (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `TREND_DATE_COLUMN` | `created_at` | Date column trends group and filter by, unless a trend calls `DateColumn`. |
| `TREND_MAX_PERIODS` | `1000000` | Most periods a range may hold. |

An invalid value (a column that is not a plain identifier, a number below 1, text instead of a number) makes the
application refuse to start. Change settings in code by passing functions to `New`:

```go
trend.New(func(c *trend.Config) { c.DateColumn = "occurred_at" })
```

`trend.From(ctx)` returns the installed `Service` (its `Config`) and panics if the package is not installed, like
`laravel.ServicesOf`. `Register` is idempotent. `Value`, `Interval`, `Aggregate`, the interval and aggregate constants,
the sentinel errors, `ParseInterval`, `Fill` and `Series` are re-exported from the core, so applications import only
this package.

## Coverage of flowframe/laravel-trend

| Feature | Status |
| --- | --- |
| Intervals minute, hour, day, week, month, year and their labels | done |
| `model`, `query`, `between`, `perX`, `interval`, `dateColumn` | done |
| `dateAlias` | not needed (the derived table makes the alias safe) |
| `count`, `sum`, `average`, `min`, `max`, `aggregate` | done |
| Gap filling with `0`, sort by label, first row of a label wins | done |
| Per-driver date SQL for SQLite, MySQL/MariaDB, PostgreSQL | done |
| Service provider (package registration) and configuration | done (`New`, `TREND_*`) |
| Commands, events, routes, migrations | not applicable (the PHP package has none) |
| Arbitrary SQL in column names | not done on purpose (identifiers only) |

Estimated coverage: about 95 percent of the PHP package's behavior including its Laravel integration.

## Testing

```shell
go test ./...
```

The tests run the framework's query builder against in-memory SQLite and never touch a real service. The MySQL and
PostgreSQL statements are checked as text in the core module but have not been run against live servers.

## Credits

- [Lars Klopstra](https://github.com/flowframe) and the contributors of
  [flowframe/laravel-trend](https://github.com/Flowframe/laravel-trend), the package this one follows.

## License

MIT, see [LICENSE](LICENSE). The original package's MIT notice is in [NOTICE](NOTICE).
