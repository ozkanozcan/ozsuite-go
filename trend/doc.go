// Package trend computes trends: count, sum, average, min and max per minute,
// hour, day, week, month or year between two dates, with 0 for the periods
// that have no rows. Ready for charts and reports.
//
// It is the Go counterpart of flowframe/laravel-trend for PHP Laravel, with
// its API, aggregates and period labels (see NOTICE for the original
// license). This is a community package, not an official Laravel package.
//
// The package uses only the standard library. Interval, Value, Fill and
// Dialect are pure logic (period generation, labels, the database date
// expressions and the merge of rows with empty periods) and need neither a
// database nor a framework. Trend runs the grouped query over database/sql.
// For Laravel Go models and query builders use the adapter module
// github.com/ozkanozcan/ozsuite-go/laravelgo/trend.
//
// All dates are read as UTC wall-clock times.
package trend
