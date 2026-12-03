# Changelog

## v0.1.0

- Laravel Go package: reads the `TREND_DATE_COLUMN` and `TREND_MAX_PERIODS` environment variables, registers the
  `Service` and `From(ctx)`. It works without being installed, with the defaults.
- `Trend` on a model query (`Model`), a table query (`Table`) or a `*db.Query` (`Query`), run through the
  framework's query builder: `Between`, `PerMinute` ... `PerYear`, `Interval`, `DateColumn`, `MaxPeriods`, `On`,
  and the aggregates `Count`, `CountColumn`, `Sum`, `Average`, `Min`, `Max` (or `Aggregate`).
- Per-driver date SQL for SQLite, MySQL, MariaDB and PostgreSQL, taken from the connection the query runs on.
- Core types, errors and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/trend`.
