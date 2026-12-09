# trend

Trends for Go: count, sum, average, min and max per minute, hour, day, week, month or year between two dates, with `0`
for the periods that have no rows. Ready for charts and reports. Standard library only, no framework needed. Part of
OzSuite for Go.

**Laravel Go counterpart of [flowframe/laravel-trend](https://github.com/Flowframe/laravel-trend).** The API, the
aggregates and the period labels follow that package; credit for the design goes to its author, Lars Klopstra, and its
contributors. This module is a new implementation, not affiliated with Flowframe. The original MIT copyright notice is
kept in [NOTICE](NOTICE).

A community package, not an official Laravel package.

For Laravel Go models and query builders use the adapter module, see [laravelgo/trend](../laravelgo/trend).

**Laravel Go compatibility:** the adapter module [laravelgo/trend](../laravelgo/trend) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/trend
```

Requires Go 1.24 or newer.

## Usage

The core has two layers. The pure one needs no database:

```go
rows := []trend.Value{{Date: "2024-02", Aggregate: 12}}
start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
end := time.Date(2024, 3, 31, 23, 59, 59, 0, time.UTC)

values, err := trend.Fill(rows, trend.Month, start, end)
// 2024-01 0, 2024-02 12, 2024-03 0

labels, data := trend.Series(values) // for a chart

expr, _ := trend.SQLite.Expression(`"created_at"`, trend.Month) // strftime('%Y-%m', "created_at")
```

The other one runs the grouped query over `database/sql` (any `*sql.DB`, `*sql.Tx` or `*sql.Conn`):

```go
revenue, err := trend.New(trend.Postgres, "orders").
	Between(start, end).
	PerDay().
	Where("paid = ?", true).
	Sum(ctx, db, "total")

for _, v := range revenue {
	fmt.Println(v.Date, v.Aggregate) // "2024-03-09 120.5"
}
```

A `Trend` is a value: every method returns a changed copy. The result is a `[]trend.Value` sorted by date;
`Value{Date string, Aggregate float64}` carries the period label and the aggregate, periods without rows are `0`.

| PHP | Go |
| --- | --- |
| `Trend::model(User::class)` | `trend.New(dialect, "users")` |
| `->between(start, end)` | `.Between(start, end)` (`time.Time`, read as UTC) |
| `->perMinute()` .. `->perYear()` | `.PerMinute()` .. `.PerYear()`, or `.Interval(trend.Day)` |
| `->dateColumn('paid_at')` | `.DateColumn("paid_at")` (default `created_at`) |
| `->dateAlias('d')` | `.DateAlias("d")` (default `date`) |
| `->count()` / `->count('col')` | `.Count(ctx, q)` / `.CountColumn(ctx, q, "col")` |
| `->sum('c')`, `average`, `min`, `max` | `.Sum(ctx, q, "c")`, `.Average`, `.Min`, `.Max` |
| `->aggregate('c', 'sum')` | `.Aggregate(ctx, q, trend.Sum, "c")` |

`Statement(aggregate, column)` returns the SQL and arguments without running them. `Where` adds a raw condition (use
`?` placeholders, never put untrusted text in it).

### Period labels

| Interval | Label | Example |
| --- | --- | --- |
| minute | `Y-m-d H:i:00` | `2024-03-09 07:05:00` |
| hour | `Y-m-d H:00` | `2024-03-09 07:00` |
| day | `Y-m-d` | `2024-03-09` |
| week | `Y-W` | `2024-10` |
| month | `Y-m` | `2024-03` |
| year | `Y` | `2024` |

Weeks start on Monday. As in the PHP package, the week label is the calendar year plus the ISO-8601 week number, so
the days of ISO week 1 that fall in December are labelled `2024-01`. The database side of a weekly trend uses the
database's own week function (`%W` on SQLite, `%u` on MySQL, `IW` on PostgreSQL), which number weeks differently around
the new year, exactly as in the PHP package; weekly trends are most reliable mid-year or in years that start on a
Monday. Use day or month intervals when exact week boundaries matter.

### Differences from the PHP package

- Periods start at the beginning of the period holding the start date, so a partial last period still gets its zero
  row, and month steps never overflow (January 31st plus a month is February).
- Column names, the table and the alias must be plain identifiers (`created_at`, `orders.paid_at`); anything else is an
  error (`ErrInvalidColumn`) instead of being put in SQL.
- PostgreSQL hours use `YYYY-MM-DD HH24:00`, which matches the `Y-m-d H:00` label (the PHP adapter's `HH24:00:00` does
  not, and doubles every hour).
- A range of more than one million periods is refused (`ErrTooManyPeriods`, changeable with `MaxPeriods`).
- The aggregate is a `float64`. A `NULL` aggregate is `0`; integer sums beyond 2^53 lose precision.

## Databases

SQLite, MySQL, MariaDB and PostgreSQL, like the PHP package. The `Dialect` is given by the caller
(`trend.ParseDialect("pgsql")` maps a driver name).

## Config

The core has no configuration; everything is set on the `Trend`. The adapter reads environment variables.

## Coverage of flowframe/laravel-trend

| Feature | Status |
| --- | --- |
| Intervals minute, hour, day, week, month, year and their labels | done |
| `between`, `perX`, `interval`, `dateColumn`, `dateAlias` | done |
| `count`, `sum`, `average`, `min`, `max`, `aggregate` | done |
| Gap filling with `0`, sort by label, first row of a label wins | done |
| Per-driver date SQL for SQLite, MySQL/MariaDB, PostgreSQL | done |
| `TrendValue` result | done (`Value`, float64 aggregate) |
| `Trend::model` / `Trend::query` on an Eloquent builder | done in the adapter (framework query builder) |
| Service provider / package registration | done in the adapter |
| Config file, commands, events | not applicable (the PHP package has none) |
| Carbon dates and `CarbonPeriod` | not applicable (`time.Time`, own period generation) |
| Arbitrary SQL in column names | not done on purpose (identifiers only) |

Estimated coverage: about 95 percent of the PHP package's behavior, the rest being deliberate hardening.

## Testing

```shell
go test ./...
```

The core tests use a fake `database/sql` driver; the SQL for every dialect is checked as text. The adapter runs the
queries against SQLite. The MySQL and PostgreSQL statements have not been run against live servers.

## Credits

- [Lars Klopstra](https://github.com/flowframe) and the contributors of
  [flowframe/laravel-trend](https://github.com/Flowframe/laravel-trend), the package this one follows.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-trend): I reply within one working day.

## License

MIT, see [LICENSE](LICENSE). The original package's MIT notice is in [NOTICE](NOTICE).
