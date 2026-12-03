# Changelog

## v0.1.0

- Go counterpart of `flowframe/laravel-trend`, standard library only.
- `Interval` (minute, hour, day, week, month, year) with the PHP label formats, `StartOfPeriod`, `Periods`
  and `Labels`.
- `Fill`, which merges grouped rows with a `0` for every empty period and sorts by label; `Value`; `Series`.
- `Dialect` with the SQLite, MySQL/MariaDB and PostgreSQL date expressions of the PHP adapters, plus identifier
  validation and quoting.
- `Trend` over `database/sql`: `Between`, `PerMinute` ... `PerYear`, `DateColumn`, `DateAlias`, `Where`,
  `MaxPeriods`, and the aggregates `Count`, `CountColumn`, `Sum`, `Average`, `Min`, `Max` (or `Aggregate`).

### Differences from the PHP package

- Periods start at the beginning of the period holding the start date, so a partial last period still gets its
  zero row, and month steps never overflow (January 31st plus a month is February, not March).
- Column names, the table and the alias must be plain identifiers and are quoted; anything else is an error.
- PostgreSQL hours use `YYYY-MM-DD HH24:00`, which matches the `Y-m-d H:00` label (the PHP adapter's
  `HH24:00:00` does not).
- A range of more than one million periods is refused.
- The aggregate is a `float64`; a `NULL` aggregate is `0`.
