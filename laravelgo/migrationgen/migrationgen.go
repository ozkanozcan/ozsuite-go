// Package migrationgen is the Laravel Go adapter of the migrationgen core
// module (github.com/ozkanozcan/ozsuite-go/migrationgen): the migrate:generate
// command that writes Laravel Go migrations from an existing SQLite,
// PostgreSQL, MySQL or MariaDB database.
//
// It is a community package, not an official Laravel package. It is the Go
// counterpart of kitloong/laravel-migrations-generator.
//
// Install it in bootstrap/app.go (a development tool, so you may register it
// only in a build of your own):
//
//	Packages: []laravel.Package{migrationgen.New()},
//
// and run:
//
//	go run . migrate:generate
//
// The command reads the default connection (or --connection), writes one
// migration per table, view and stored procedure into database/migrations,
// adds each to the All list in migrations.go and, when asked, records them in
// the migrations table so migrate does not run them against the database
// they came from.
package migrationgen

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/migrationgen"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Schema is everything read from one database connection.
	Schema = core.Schema
	// Table is a table with its columns, indexes and foreign keys.
	Table = core.Table
	// Column is a column and the schema builder method that recreates it.
	Column = core.Column
	// Database is what introspection runs its queries on.
	Database = core.Database
	// Row is one introspection result row.
	Row = core.Row
	// Driver is the database a schema was read from.
	Driver = core.Driver
	// IntrospectOptions say which tables, views and procedures to read.
	IntrospectOptions = core.IntrospectOptions
	// Options say how the generator writes migrations.
	Options = core.Options
	// FilenamePatterns are the filename patterns of the generated migrations.
	FilenamePatterns = core.FilenamePatterns
	// Generator writes migrations for a schema.
	Generator = core.Generator
	// Generation is the generated migrations and the notes about them.
	Generation = core.Generation
	// MigrationFile is one generated migration file.
	MigrationFile = core.MigrationFile
	// Note is something the generator could not carry over exactly.
	Note = core.Note
)

// Databases.
const (
	// SQLite is SQLite.
	SQLite = core.SQLite
	// MySQL is MySQL.
	MySQL = core.MySQL
	// MariaDB is MariaDB.
	MariaDB = core.MariaDB
	// Postgres is PostgreSQL.
	Postgres = core.Postgres
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidPattern means a filename pattern does not end in .go, has no
	// [name], or contains a path separator.
	ErrInvalidPattern = core.ErrInvalidPattern
	// ErrInvalidTemplate means the migration template lacks a placeholder.
	ErrInvalidTemplate = core.ErrInvalidTemplate
	// ErrInvalidDate means the date option is not a date.
	ErrInvalidDate = core.ErrInvalidDate
	// ErrQuery wraps a failed introspection query.
	ErrQuery = core.ErrQuery
)

// ErrNotRegistered means migrate:generate ran before the package registered,
// which does not happen in a normal application.
var ErrNotRegistered = errors.New("migrationgen: the package is not registered")

// Config is the configuration of migrate:generate, read from the environment
// by Register. It holds the defaults that the command's options override
// (config/migrations-generator.php in the PHP package).
type Config struct {
	// Path is where migrations are written, relative to the application's
	// base path (MIGRATION_GENERATOR_PATH, default database/migrations;
	// migration_target_path in PHP).
	Path string
	// TableFilename is the filename pattern of table migrations
	// (MIGRATION_GENERATOR_TABLE_FILENAME; filename_pattern.table).
	TableFilename string
	// ViewFilename is the pattern of view migrations
	// (MIGRATION_GENERATOR_VIEW_FILENAME; filename_pattern.view).
	ViewFilename string
	// ProcedureFilename is the pattern of stored procedure migrations
	// (MIGRATION_GENERATOR_PROC_FILENAME; filename_pattern.procedure).
	ProcedureFilename string
	// ForeignKeyFilename is the pattern of foreign key migrations
	// (MIGRATION_GENERATOR_FK_FILENAME; filename_pattern.foreign_key).
	ForeignKeyFilename string
	// TemplatePath is a migration template file with {{ package }},
	// {{ use }}, {{ function }} and {{ up }} placeholders
	// (MIGRATION_GENERATOR_TEMPLATE_PATH; migration_template_path). The
	// built-in template is used when empty.
	TemplatePath string
}

// DefaultConfig returns the configuration used when no environment variable
// is set.
func DefaultConfig() Config {
	return Config{
		Path:               "database/migrations",
		TableFilename:      core.DefaultTablePattern,
		ViewFilename:       core.DefaultViewPattern,
		ProcedureFilename:  core.DefaultProcedurePattern,
		ForeignKeyFilename: core.DefaultForeignKeyPattern,
	}
}

// Patterns returns the filename patterns of the configuration.
func (c Config) Patterns() FilenamePatterns {
	return FilenamePatterns{
		Table:      c.TableFilename,
		View:       c.ViewFilename,
		Procedure:  c.ProcedureFilename,
		ForeignKey: c.ForeignKeyFilename,
	}
}

// Package installs the migrate:generate command. Add it to
// laravel.Options.Packages. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

// state is what Register built.
type state struct {
	cfg  Config
	app  *config.Config
	base string
}

// New returns the package. The functions change the configuration after it
// is read from the environment:
//
//	migrationgen.New(func(c *migrationgen.Config) { c.Path = "database/generated" })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the MIGRATION_GENERATOR_* environment variables, applies the
// configure functions, checks the filename patterns and registers the
// migrate:generate command. An invalid pattern returns an error, so the
// application refuses to start. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	def := DefaultConfig()
	cfg := Config{
		Path:               env.String("MIGRATION_GENERATOR_PATH", def.Path),
		TableFilename:      env.String("MIGRATION_GENERATOR_TABLE_FILENAME", def.TableFilename),
		ViewFilename:       env.String("MIGRATION_GENERATOR_VIEW_FILENAME", def.ViewFilename),
		ProcedureFilename:  env.String("MIGRATION_GENERATOR_PROC_FILENAME", def.ProcedureFilename),
		ForeignKeyFilename: env.String("MIGRATION_GENERATOR_FK_FILENAME", def.ForeignKeyFilename),
		TemplatePath:       env.String("MIGRATION_GENERATOR_TEMPLATE_PATH", ""),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("migrationgen: %w", err)
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if err := cfg.Patterns().Validate(); err != nil {
		return fmt.Errorf("migrationgen: %w", err)
	}

	appConfig := app.Config()
	base := "."
	if appConfig != nil && appConfig.App.BasePath != "" {
		base = appConfig.App.BasePath
	}
	p.state.Store(&state{cfg: cfg, app: appConfig, base: base})

	app.Services(p)
	app.Commands(&generateCommand{pkg: p})
	return nil
}

// Config returns the settings Register ended up with, after the environment
// and the configure functions. It is the zero Config before Register.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}
	return Config{}
}

// From returns the package installed on ctx's application. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Introspect reads the schema of a connection.
func Introspect(ctx context.Context, conn *db.DB, options IntrospectOptions) (*Schema, error) {
	return core.Introspect(ctx, ConnectionDatabase{Conn: conn}, options)
}

// Generate reads the schema of a connection and generates its migrations,
// without writing them.
func Generate(ctx context.Context, conn *db.DB, introspect IntrospectOptions, options Options) (*Generation, error) {
	schema, err := Introspect(ctx, conn, introspect)
	if err != nil {
		return nil, err
	}
	return core.NewGenerator(options).Generate(schema)
}
