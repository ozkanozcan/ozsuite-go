package migrationgen

import (
	"fmt"
	"strings"
	"time"
)

// Filename patterns. [datetime] becomes the migration's time and [name] the
// table, view or procedure name with every character other than letters,
// digits and _ replaced by _.
const (
	// DefaultTablePattern is the default filename pattern of table
	// migrations.
	DefaultTablePattern = "[datetime]_create_[name]_table.go"
	// DefaultViewPattern is the default filename pattern of view migrations.
	DefaultViewPattern = "[datetime]_create_[name]_view.go"
	// DefaultProcedurePattern is the default filename pattern of stored
	// procedure migrations.
	DefaultProcedurePattern = "[datetime]_create_[name]_proc.go"
	// DefaultForeignKeyPattern is the default filename pattern of foreign key
	// migrations.
	DefaultForeignKeyPattern = "[datetime]_add_foreign_keys_to_[name]_table.go"
)

// DatetimeLayout is the format of [datetime] in filenames, the same as
// make:migration.
const DatetimeLayout = "2006_01_02_150405"

// DefaultTemplate is the migration template. {{ package }} becomes the
// package name, {{ use }} the import declaration, {{ function }} the name of
// the migration function and {{ up }} the body of the function.
const DefaultTemplate = `package {{ package }}

{{ use }}

func {{ function }}(ctx context.Context) error {
{{ up }}
}
`

// DefaultPackage is the package name of generated migrations.
const DefaultPackage = "migrations"

// FilenamePatterns are the filename patterns of the generated migrations.
type FilenamePatterns struct {
	// Table is the pattern of table migrations.
	Table string
	// View is the pattern of view migrations.
	View string
	// Procedure is the pattern of stored procedure migrations.
	Procedure string
	// ForeignKey is the pattern of foreign key migrations.
	ForeignKey string
}

// DefaultPatterns returns the default filename patterns.
func DefaultPatterns() FilenamePatterns {
	return FilenamePatterns{
		Table:      DefaultTablePattern,
		View:       DefaultViewPattern,
		Procedure:  DefaultProcedurePattern,
		ForeignKey: DefaultForeignKeyPattern,
	}
}

// Validate checks that every pattern ends in .go, contains [name] and names
// a file in the migrations directory. The error matches ErrInvalidPattern.
func (p FilenamePatterns) Validate() error {
	for _, pattern := range []string{p.Table, p.View, p.Procedure, p.ForeignKey} {
		if !strings.HasSuffix(pattern, ".go") || strings.ContainsAny(pattern, `/\`) || !strings.Contains(pattern, "[name]") {
			return fmt.Errorf("%w: `%s` must end in .go, contain [name] and have no / or \\", ErrInvalidPattern, pattern)
		}
	}
	return nil
}

// Options say how the generator writes migrations. They mirror the options
// of migrate:generate.
type Options struct {
	// Date is the time of the table migrations. Views, procedures and foreign
	// keys each follow one second later, so they run after the tables.
	Date time.Time
	// Patterns are the filename patterns.
	Patterns FilenamePatterns
	// DefaultIndexNames does not keep the database's index names
	// (--default-index-names).
	DefaultIndexNames bool
	// DefaultFKNames does not keep the database's foreign key names
	// (--default-fk-names).
	DefaultFKNames bool
	// UseDBCollation keeps the database's charsets and collations
	// (--use-db-collation).
	UseDBCollation bool
	// SkipViews does not write view migrations (--skip-views).
	SkipViews bool
	// SkipProcedures does not write stored procedure migrations
	// (--skip-proc).
	SkipProcedures bool
	// SkipForeignKeys does not write foreign key migrations
	// (--skip-foreign-keys).
	SkipForeignKeys bool
	// Squash writes everything into one migration (--squash).
	Squash bool
	// WithHasTable creates each table only when it does not exist
	// (--with-has-table).
	WithHasTable bool
	// Template is the migration template, DefaultTemplate when empty.
	Template string
	// Package is the package name of the migrations, DefaultPackage when
	// empty.
	Package string
	// ReservedFunctions are top-level names that already exist in the
	// migrations package, so generated functions avoid them.
	ReservedFunctions []string
}

// NewOptions returns options with the default patterns and every switch off,
// dated date.
func NewOptions(date time.Time) Options {
	return Options{Date: date, Patterns: DefaultPatterns()}
}

// NowOptions returns options dated now, in UTC.
func NowOptions() Options { return NewOptions(NowUTC()) }

// NowUTC returns the current time in UTC without fractional seconds.
func NowUTC() time.Time { return time.Now().UTC().Truncate(time.Second) }

// ParseDate parses the --date option: "2026-12-02 10:30:00",
// "2026-12-02T10:30:00", "2026-12-02", or an instant with an offset such as
// "2026-12-02T10:30:00Z", which is converted to UTC. The error matches
// ErrInvalidDate.
func ParseDate(text string) (time.Time, error) {
	trimmed := strings.TrimSpace(text)
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t.UTC().Truncate(time.Second), nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, trimmed, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: `%s` is not a date; use a format such as `2026-12-02 10:30:00`, `2026-12-02` or `2026-12-02T10:30:00Z`", ErrInvalidDate, text)
}
