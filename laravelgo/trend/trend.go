// Package trend is the Laravel Go adapter of the trend core module
// (github.com/ozkanozcan/ozsuite-go/trend): count, sum, average, min and max
// per minute, hour, day, week, month or year between two dates, with 0 for the
// periods that have no rows, run through the framework's query builder.
//
// It is a community package, not an official Laravel package. It is the Laravel
// Go counterpart of flowframe/laravel-trend.
//
// Install it in bootstrap/app.go to read the TREND_* defaults from the
// environment:
//
//	Packages: []laravel.Package{trend.New()},
//
// Then start from a model query or a table query:
//
//	signups, err := trend.Model(model.Query[User]()).
//		Between(start, end).
//		PerMonth().
//		Count(ctx)
//
//	revenue, err := trend.Table("orders").
//		Between(start, end).
//		PerDay().
//		Sum(ctx, "total")
//
// The package does not need to be installed for trends to work: without it the
// defaults of [DefaultConfig] apply.
package trend

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/trend"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Value is one period of a trend: its label and its aggregate.
	Value = core.Value
	// Interval is the size of the periods a trend groups by.
	Interval = core.Interval
	// Aggregate is the aggregate function of a trend.
	Aggregate = core.Aggregate
	// Dialect is a SQL dialect with its own date formatting function.
	Dialect = core.Dialect
)

// Intervals.
const (
	// Minute is one period per minute.
	Minute = core.Minute
	// Hour is one period per hour.
	Hour = core.Hour
	// Day is one period per day.
	Day = core.Day
	// Week is one period per week; weeks start on Monday.
	Week = core.Week
	// Month is one period per month.
	Month = core.Month
	// Year is one period per year.
	Year = core.Year
)

// Aggregates.
const (
	// Count is count(column), or count(*) for the column "*".
	Count = core.Count
	// Sum is sum(column).
	Sum = core.Sum
	// Average is avg(column).
	Average = core.Average
	// Min is min(column).
	Min = core.Min
	// Max is max(column).
	Max = core.Max
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidInterval means a name that is not an interval.
	ErrInvalidInterval = core.ErrInvalidInterval
	// ErrTooManyPeriods means the range holds more periods than the limit.
	ErrTooManyPeriods = core.ErrTooManyPeriods
	// ErrMissingRange means Between was not called.
	ErrMissingRange = core.ErrMissingRange
	// ErrMissingInterval means no interval was chosen.
	ErrMissingInterval = core.ErrMissingInterval
	// ErrInvalidColumn means a column or alias that is not a plain identifier.
	ErrInvalidColumn = core.ErrInvalidColumn
	// ErrUnsupportedDriver means a database that is not SQLite, MySQL,
	// MariaDB or PostgreSQL.
	ErrUnsupportedDriver = core.ErrUnsupportedDriver
	// ErrInvalidAggregate means an unknown aggregate.
	ErrInvalidAggregate = core.ErrInvalidAggregate
)

// ParseInterval parses an interval name such as "month".
func ParseInterval(name string) (Interval, error) { return core.ParseInterval(name) }

// Fill merges grouped rows with a zero for every period between start and
// end, see the core module.
var Fill = core.Fill

// Series splits values into the labels and the numbers a chart takes.
func Series(values []Value) ([]string, []float64) { return core.Series(values) }

// Config is the application-wide trend configuration, read from the
// environment by Register. Change single fields with the functions given to
// [New].
type Config struct {
	// DateColumn is the date column trends group and filter by
	// (TREND_DATE_COLUMN, default "created_at"). It may be qualified
	// (orders.paid_at).
	DateColumn string
	// MaxPeriods is the most periods a range may hold, so a per-minute trend
	// over years is refused instead of exhausting memory
	// (TREND_MAX_PERIODS, default 1000000).
	MaxPeriods int
}

// DefaultConfig returns the configuration used when no environment variable is
// set.
func DefaultConfig() Config {
	return Config{DateColumn: core.DateColumnDefault, MaxPeriods: core.DefaultMaxPeriods}
}

func (c Config) validate() error {
	if !core.IsIdentifierPath(c.DateColumn) {
		return fmt.Errorf("%w [%s] (TREND_DATE_COLUMN)", core.ErrInvalidColumn, c.DateColumn)
	}
	if c.MaxPeriods < 1 {
		return fmt.Errorf("trend: MaxPeriods must be at least 1, got %d (TREND_MAX_PERIODS)", c.MaxPeriods)
	}
	return nil
}

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Config is the application-wide configuration.
	Config Config
}

// Package installs the trend configuration. Add it to
// laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it is
// read from the environment:
//
//	trend.New(func(c *trend.Config) { c.DateColumn = "occurred_at" })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the TREND_* environment variables, applies the configure
// functions, checks the result and registers the Service. It is idempotent.
// An invalid value (a bad number, a column that is not a plain identifier)
// returns an error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		DateColumn: env.String("TREND_DATE_COLUMN", core.DateColumnDefault),
		MaxPeriods: env.Int("TREND_MAX_PERIODS", core.DefaultMaxPeriods),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("trend: %w", err)
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	app.Services(&Service{Config: cfg})
	return nil
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// configFrom returns the installed configuration, or DefaultConfig when the
// package is not installed or ctx has no application.
func configFrom(ctx context.Context) (cfg Config) {
	defer func() {
		if recover() != nil {
			cfg = DefaultConfig()
		}
	}()
	return From(ctx).Config
}
