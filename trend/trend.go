package trend

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Aggregate is the aggregate function a trend computes over each period.
type Aggregate int

// Aggregates. The zero value is not an aggregate.
const (
	// Count is count(column), or count(*) for the column "*".
	Count Aggregate = iota + 1
	// Sum is sum(column).
	Sum
	// Average is avg(column).
	Average
	// Min is min(column).
	Min
	// Max is max(column).
	Max
)

// String returns the SQL function name.
func (a Aggregate) String() string {
	switch a {
	case Count:
		return "count"
	case Sum:
		return "sum"
	case Average:
		return "avg"
	case Min:
		return "min"
	case Max:
		return "max"
	}
	return fmt.Sprintf("Aggregate(%d)", int(a))
}

// ParseAggregate parses count, sum, avg (or average), min or max,
// case-insensitively.
func ParseAggregate(name string) (Aggregate, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "count":
		return Count, nil
	case "sum":
		return Sum, nil
	case "avg", "average":
		return Average, nil
	case "min":
		return Min, nil
	case "max":
		return Max, nil
	}
	return 0, fmt.Errorf("%w [%s]", ErrInvalidAggregate, name)
}

// Querier runs a SQL query. *sql.DB, *sql.Tx and *sql.Conn satisfy it.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// DateColumnDefault and DateAliasDefault are the PHP package's defaults.
const (
	DateColumnDefault = "created_at"
	DateAliasDefault  = "date"
)

// Trend generates a trend straight over database/sql: an aggregate per
// minute, hour, day, week, month or year between two dates, with 0 for the
// periods that have no rows. It is the counterpart of PHP's
// Flowframe\Trend\Trend for programs without a framework; the Laravel Go
// adapter builds the same query with the framework's query builder.
//
//	values, err := trend.New(trend.SQLite, "orders").
//		Between(start, end).
//		PerMonth().
//		Count(ctx, db)
//
// A Trend is a value: every method returns a changed copy.
type Trend struct {
	dialect    Dialect
	table      string
	interval   Interval
	start, end time.Time
	hasRange   bool
	dateColumn string
	dateAlias  string
	maxPeriods int
	where      string
	whereArgs  []any
}

// New starts a trend on table for dialect. The table may be qualified
// (main.orders); it must be a plain identifier.
func New(dialect Dialect, table string) Trend {
	return Trend{dialect: dialect, table: table, dateColumn: DateColumnDefault, dateAlias: DateAliasDefault}
}

// Between sets the range. Rows whose date column is between start and end,
// both included, are aggregated, and every period from the one holding start
// to the one holding end appears in the result. Both are read in UTC.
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

// PerWeek groups by week (weeks start on Monday, see Interval.Format).
func (t Trend) PerWeek() Trend { return t.Interval(Week) }

// PerMonth groups by month.
func (t Trend) PerMonth() Trend { return t.Interval(Month) }

// PerYear groups by year.
func (t Trend) PerYear() Trend { return t.Interval(Year) }

// DateColumn sets the date column to group and filter by, created_at by
// default. It may be qualified (orders.paid_at).
func (t Trend) DateColumn(column string) Trend { t.dateColumn = column; return t }

// DateAlias sets the SQL alias of the date expression, date by default.
func (t Trend) DateAlias(alias string) Trend { t.dateAlias = alias; return t }

// MaxPeriods sets the most periods a range may hold, DefaultMaxPeriods
// by default.
func (t Trend) MaxPeriods(n int) Trend { t.maxPeriods = n; return t }

// Where adds a raw SQL condition, joined to the range with AND, with ? as the
// placeholder of each argument (PostgreSQL's numbering is handled for you).
// The text is put in the statement as it is: never build it from untrusted
// input, pass values as arguments. Calling Where again replaces the condition.
func (t Trend) Where(condition string, args ...any) Trend {
	t.where, t.whereArgs = condition, append([]any(nil), args...)
	return t
}

// Statement returns the grouped query for aggregate over column ("*" only for
// Count) and its arguments, without running it.
//
// The date expression is grouped and ordered as the expression itself rather
// than by its alias: PostgreSQL resolves a name in GROUP BY to an input column
// first, so an alias equal to a column name would group by the wrong thing.
func (t Trend) Statement(aggregate Aggregate, column string) (string, []any, error) {
	if !t.interval.Valid() {
		return "", nil, ErrMissingInterval
	}
	if !t.hasRange {
		return "", nil, ErrMissingRange
	}
	if t.dialect < SQLite || t.dialect > Postgres {
		return "", nil, ErrUnsupportedDriver
	}
	if aggregate < Count || aggregate > Max {
		return "", nil, fmt.Errorf("%w [%s]", ErrInvalidAggregate, aggregate)
	}
	measure := "*"
	if column != "*" || aggregate != Count {
		q, err := t.dialect.Quote(column)
		if err != nil {
			return "", nil, err
		}
		measure = q
	}
	if strings.Contains(t.dateAlias, ".") {
		return "", nil, fmt.Errorf("%w [%s]", ErrInvalidColumn, t.dateAlias)
	}
	alias, err := t.dialect.Quote(t.dateAlias)
	if err != nil {
		return "", nil, err
	}
	dateColumn, err := t.dialect.Quote(t.dateColumn)
	if err != nil {
		return "", nil, err
	}
	table, err := t.dialect.Quote(t.table)
	if err != nil {
		return "", nil, err
	}
	expr, err := t.dialect.Expression(dateColumn, t.interval)
	if err != nil {
		return "", nil, err
	}
	// Fail on a range that cannot be listed before any query runs.
	if _, err := t.interval.PeriodsMax(t.start, t.end, t.maxPeriods); err != nil {
		return "", nil, err
	}

	where := dateColumn + " between ? and ?"
	args := []any{t.bound(t.start), t.bound(t.end)}
	if strings.TrimSpace(t.where) != "" {
		where += " and (" + t.where + ")"
		args = append(args, t.whereArgs...)
	}
	sqlText := "select " + expr + " as " + alias + ", " + t.aggregateSQL(aggregate, measure) + " as " + t.dialect.mustQuote("aggregate") +
		" from " + table + " where " + where + " group by " + expr + " order by " + expr
	return t.rebind(sqlText), args, nil
}

func (t Trend) aggregateSQL(a Aggregate, measure string) string {
	return a.String() + "(" + measure + ")"
}

// mustQuote quotes a fixed, known-good identifier.
func (d Dialect) mustQuote(name string) string {
	q, _ := d.Quote(name)
	return q
}

// bound returns the value a range end is bound as: UTC text on SQLite, which
// compares times as text, and the UTC time elsewhere.
func (t Trend) bound(v time.Time) any {
	if t.dialect == SQLite {
		return v.Format("2006-01-02 15:04:05")
	}
	return v
}

// rebind numbers the placeholders $1, $2 and so on for PostgreSQL. A ? inside
// a quoted literal is left alone.
func (t Trend) rebind(query string) string {
	if t.dialect != Postgres || !strings.Contains(query, "?") {
		return query
	}
	var b strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Aggregate runs aggregate over column for every period. column is "*" only
// for Count.
//
// The aggregate is a float64. A period whose aggregate is SQL NULL (the
// minimum of an all-NULL column, say) is 0, like a period without rows;
// integer sums beyond 2^53 lose precision.
func (t Trend) Aggregate(ctx context.Context, q Querier, aggregate Aggregate, column string) ([]Value, error) {
	statement, args, err := t.Statement(aggregate, column)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("trend: %w", err)
	}
	defer rows.Close()

	var found []Value
	for rows.Next() {
		var label string
		var raw any
		if err := rows.Scan(&label, &raw); err != nil {
			return nil, fmt.Errorf("trend: %w", err)
		}
		n, err := ToFloat(raw)
		if err != nil {
			return nil, err
		}
		found = append(found, Value{Date: label, Aggregate: n})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("trend: %w", err)
	}
	return FillMax(found, t.interval, t.start, t.end, t.maxPeriods)
}

// Average returns the average of column per period.
func (t Trend) Average(ctx context.Context, q Querier, column string) ([]Value, error) {
	return t.Aggregate(ctx, q, Average, column)
}

// Min returns the minimum of column per period.
func (t Trend) Min(ctx context.Context, q Querier, column string) ([]Value, error) {
	return t.Aggregate(ctx, q, Min, column)
}

// Max returns the maximum of column per period.
func (t Trend) Max(ctx context.Context, q Querier, column string) ([]Value, error) {
	return t.Aggregate(ctx, q, Max, column)
}

// Sum returns the sum of column per period.
func (t Trend) Sum(ctx context.Context, q Querier, column string) ([]Value, error) {
	return t.Aggregate(ctx, q, Sum, column)
}

// Count returns the number of rows per period (count(*)).
func (t Trend) Count(ctx context.Context, q Querier) ([]Value, error) {
	return t.Aggregate(ctx, q, Count, "*")
}

// CountColumn returns the number of rows per period where column is not NULL
// (count(column)).
func (t Trend) CountColumn(ctx context.Context, q Querier, column string) ([]Value, error) {
	return t.Aggregate(ctx, q, Count, column)
}
