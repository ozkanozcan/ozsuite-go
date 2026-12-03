package trend

import (
	"context"
	"fmt"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/trend"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The names of the two columns of the wrapped query. The date alias and the
// value column never meet a column of the caller's tables, so an alias such as
// "date" cannot clash with one.
const (
	dateAlias  = "trend_date"
	valueAlias = "trend_value"
	derived    = "trend_periods"
)

// Trend generates a trend: an aggregate per minute, hour, day, week, month or
// year between two dates, with 0 for the periods that have no rows. It is the
// counterpart of PHP's Flowframe\Trend\Trend.
//
// The query keeps its own filters and joins, so
// Model(model.Query[User]().WhereEq("active", true)) trends only the matching
// rows. Run through the framework's query builder, the grouped query selects
// from the caller's query as a subquery, which makes it safe on every
// database. A Trend is a value: every method returns a changed copy.
type Trend struct {
	query      *db.Query
	conn       *db.DB
	interval   Interval
	start, end time.Time
	hasRange   bool
	dateColumn string
	maxPeriods int
}

// Table starts a trend on a table.
func Table(name string) Trend { return Query(db.Table(name)) }

// Query starts a trend on a query, such as
// db.Table("orders").WhereEq("paid", true). The query's select list, group
// and order clauses are replaced. To use a connection other than the one on
// the context, call [Trend.On]; a connection set with Query.On on the
// argument is not carried over.
func Query(q *db.Query) Trend { return Trend{query: q} }

// Model starts a trend on a model query, such as model.Query[Order]() or
// model.Query[Order]().WhereEq("paid", true).
func Model[M any](b *model.Builder[M]) Trend { return Query(b.Select()) }

// On runs the trend on conn instead of the connection the context carries.
func (t Trend) On(conn *db.DB) Trend { t.conn = conn; return t }

// Between sets the range. Rows whose date column is between start and end,
// both included, are aggregated, and every period from the one holding start
// to the one holding end appears in the result. Both are read in UTC, the way
// the framework stores times.
func (t Trend) Between(start, end time.Time) Trend {
	t.start, t.end, t.hasRange = start.UTC(), end.UTC(), true
	return t
}

// Interval groups by interval.
func (t Trend) Interval(interval Interval) Trend { t.interval = interval; return t }

// PerMinute groups by minute.
func (t Trend) PerMinute() Trend { return t.Interval(Minute) }

// PerHour groups by hour.
func (t Trend) PerHour() Trend { return t.Interval(Hour) }

// PerDay groups by day.
func (t Trend) PerDay() Trend { return t.Interval(Day) }

// PerWeek groups by week (weeks start on Monday; the label is the calendar
// year and the ISO week number, as in PHP).
func (t Trend) PerWeek() Trend { return t.Interval(Week) }

// PerMonth groups by month.
func (t Trend) PerMonth() Trend { return t.Interval(Month) }

// PerYear groups by year.
func (t Trend) PerYear() Trend { return t.Interval(Year) }

// DateColumn sets the date column to group and filter by, TREND_DATE_COLUMN
// ("created_at") by default. It may be qualified (orders.paid_at).
func (t Trend) DateColumn(column string) Trend { t.dateColumn = column; return t }

// MaxPeriods sets the most periods a range may hold, TREND_MAX_PERIODS by
// default.
func (t Trend) MaxPeriods(n int) Trend { t.maxPeriods = n; return t }

// Aggregate runs aggregate over column for every period. column is "*" only
// for Count.
//
// The aggregate is a float64. A period whose aggregate is SQL NULL (the minimum
// of an all-NULL column, say) is 0, like a period without rows; integer sums
// beyond 2^53 lose precision.
func (t Trend) Aggregate(ctx context.Context, aggregate Aggregate, column string) ([]Value, error) {
	cfg := configFrom(ctx)
	dateColumn, limit := t.dateColumn, t.maxPeriods
	if dateColumn == "" {
		dateColumn = cfg.DateColumn
	}
	if limit == 0 {
		limit = cfg.MaxPeriods
	}

	if !t.interval.Valid() {
		return nil, core.ErrMissingInterval
	}
	if !t.hasRange {
		return nil, core.ErrMissingRange
	}
	if aggregate < Count || aggregate > Max {
		return nil, fmt.Errorf("%w [%s]", core.ErrInvalidAggregate, aggregate)
	}
	for _, name := range []string{dateColumn, column} {
		if name == "*" && aggregate == Count {
			continue
		}
		if !core.IsIdentifierPath(name) {
			return nil, fmt.Errorf("%w [%s]", core.ErrInvalidColumn, name)
		}
	}
	// Fail on a range that cannot be listed before any query runs.
	if _, err := t.interval.PeriodsMax(t.start, t.end, limit); err != nil {
		return nil, err
	}

	dialect, err := t.dialect(ctx)
	if err != nil {
		return nil, err
	}
	quoted, err := dialect.Quote(dateColumn)
	if err != nil {
		return nil, err
	}
	expr, err := dialect.Expression(quoted, t.interval)
	if err != nil {
		return nil, err
	}

	// The caller's query supplies rows, the date label and the measured
	// value; the outer query groups by the label. Grouping the derived table
	// keeps the alias away from every column of the caller's tables, which
	// PostgreSQL would otherwise prefer to the alias in GROUP BY.
	inner := t.query.Reselect().Reorder().SelectRaw(expr + " as " + quote(dialect, dateAlias))
	if column == "*" {
		inner = inner.SelectRaw("1 as " + quote(dialect, valueAlias))
	} else {
		inner = inner.Select(column + " as " + valueAlias)
	}
	inner = inner.WhereBetween(dateColumn, t.start, t.end)

	measure := aggregate.String() + "(" + quote(dialect, valueAlias) + ")"
	outer := db.TableSub(inner, derived).
		Select(dateAlias).
		SelectRaw(measure + " as " + quote(dialect, "aggregate")).
		GroupBy(dateAlias).
		OrderBy(dateAlias)
	if t.conn != nil {
		outer = outer.On(t.conn)
	}

	rows, err := outer.Get[row](ctx)
	if err != nil {
		return nil, fmt.Errorf("trend: %w", err)
	}
	found := make([]Value, len(rows))
	for i, r := range rows {
		n, err := core.ToFloat(r.Aggregate)
		if err != nil {
			return nil, err
		}
		found[i] = Value{Date: r.Date, Aggregate: n}
	}
	return core.FillMax(found, t.interval, t.start, t.end, limit)
}

// row is a row of the grouped query.
type row struct {
	Date      string `db:"trend_date"`
	Aggregate any    `db:"aggregate"`
}

// dialect returns the dialect of the connection the trend runs on.
func (t Trend) dialect(ctx context.Context) (d core.Dialect, err error) {
	conn := t.conn
	if conn == nil {
		defer func() {
			if recover() != nil {
				err = fmt.Errorf("trend: no database connection on the context: %w", core.ErrUnsupportedDriver)
			}
		}()
		conn = db.From(ctx)
	}
	switch conn.Dialect() {
	case db.SQLite:
		return core.SQLite, nil
	case db.MySQL, db.MariaDB:
		return core.MySQL, nil
	case db.Postgres:
		return core.Postgres, nil
	}
	return 0, fmt.Errorf("%w [%s]", core.ErrUnsupportedDriver, conn.Dialect())
}

func quote(d core.Dialect, name string) string {
	q, _ := d.Quote(name)
	return q
}

// Average returns the average of column per period.
func (t Trend) Average(ctx context.Context, column string) ([]Value, error) {
	return t.Aggregate(ctx, Average, column)
}

// Min returns the minimum of column per period.
func (t Trend) Min(ctx context.Context, column string) ([]Value, error) {
	return t.Aggregate(ctx, Min, column)
}

// Max returns the maximum of column per period.
func (t Trend) Max(ctx context.Context, column string) ([]Value, error) {
	return t.Aggregate(ctx, Max, column)
}

// Sum returns the sum of column per period.
func (t Trend) Sum(ctx context.Context, column string) ([]Value, error) {
	return t.Aggregate(ctx, Sum, column)
}

// Count returns the number of rows per period (count(*)).
func (t Trend) Count(ctx context.Context) ([]Value, error) {
	return t.Aggregate(ctx, Count, "*")
}

// CountColumn returns the number of rows per period where column is not NULL
// (count(column)).
func (t Trend) CountColumn(ctx context.Context, column string) ([]Value, error) {
	return t.Aggregate(ctx, Count, column)
}
