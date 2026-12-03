package trend

import "errors"

// Errors of the package, for errors.Is. Errors that carry detail wrap one of
// these with fmt.Errorf.
var (
	// ErrInvalidInterval means a name that is not minute, hour, day, week,
	// month or year.
	ErrInvalidInterval = errors.New("trend: invalid interval")
	// ErrTooManyPeriods means the range holds more periods than the limit.
	ErrTooManyPeriods = errors.New("trend: too many periods")
	// ErrMissingRange means Between was not called.
	ErrMissingRange = errors.New("trend: the trend needs a range, call Between")
	// ErrMissingInterval means no interval was chosen.
	ErrMissingInterval = errors.New("trend: the trend needs an interval, call PerDay, PerMonth or another")
	// ErrInvalidColumn means a column, table or alias name that is not a
	// plain identifier (letters, digits and underscores, optionally
	// table.column).
	ErrInvalidColumn = errors.New("trend: invalid column name")
	// ErrUnsupportedDriver means a database that is not SQLite, MySQL,
	// MariaDB or PostgreSQL.
	ErrUnsupportedDriver = errors.New("trend: unsupported database driver")
	// ErrInvalidAggregate means an aggregate that is not count, sum, avg, min
	// or max, or a column rule it breaks (only count takes *).
	ErrInvalidAggregate = errors.New("trend: invalid aggregate")
)
