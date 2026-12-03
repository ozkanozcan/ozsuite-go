package migrationgen

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/migrationgen"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// migrationsTable is the table that records the migrations that ran.
const migrationsTable = "migrations"

// generateCommand is migrate:generate.
type generateCommand struct {
	pkg *Package

	connection   string
	tables       string
	ignore       string
	path         string
	templatePath string
	date         string
	tableName    string
	viewName     string
	procName     string
	fkName       string
	logBatch     string

	defaultIndexNames bool
	defaultFKNames    bool
	useDBCollation    bool
	skipLog           bool
	skipViews         bool
	skipProc          bool
	skipForeignKeys   bool
	squash            bool
	withHasTable      bool
}

// Name implements laravel.Command.
func (*generateCommand) Name() string { return "migrate:generate" }

// Description implements laravel.Command.
func (*generateCommand) Description() string {
	return "Generate migrations from an existing database"
}

// Arguments implements the optional arguments interface of laravel.Command.
func (*generateCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        "TABLES",
		Description: "Tables or views to generate migrations for, separated by commas: users,posts,comments",
	}}
}

// Flags implements the optional flags interface of laravel.Command.
func (c *generateCommand) Flags(flags *flag.FlagSet) {
	both := func(target *string, long, short, usage string) {
		flags.StringVar(target, long, "", usage)
		flags.StringVar(target, short, "", usage)
	}
	both(&c.connection, "connection", "c", "The database `connection` to use")
	both(&c.tables, "tables", "t", "Tables or views to generate migrations for, separated by commas: users,posts,comments")
	both(&c.ignore, "ignore", "i", "Tables or views to leave out, separated by commas: users,posts,comments")
	both(&c.path, "path", "p", "Where the migrations are written, relative to the base path")
	both(&c.templatePath, "template-path", "tp", "A migration template with {{ package }}, {{ use }}, {{ function }} and {{ up }} placeholders")
	flags.StringVar(&c.date, "date", "", "The `date` of the migrations, such as `2026-12-02 10:30:00`. Views, procedures and foreign keys follow one second apart")
	flags.StringVar(&c.tableName, "table-filename", "", "Table migration filename pattern, default: "+core.DefaultTablePattern)
	flags.StringVar(&c.viewName, "view-filename", "", "View migration filename pattern, default: "+core.DefaultViewPattern)
	flags.StringVar(&c.procName, "proc-filename", "", "Stored procedure migration filename pattern, default: "+core.DefaultProcedurePattern)
	flags.StringVar(&c.fkName, "fk-filename", "", "Foreign key migration filename pattern, default: "+core.DefaultForeignKeyPattern)
	flags.StringVar(&c.logBatch, "log-with-batch", "", "Record the migrations in the migrations table with this `batch` number. 0 makes them the first batch")
	flags.BoolVar(&c.defaultIndexNames, "default-index-names", false, "Don't keep the database's index names")
	flags.BoolVar(&c.defaultFKNames, "default-fk-names", false, "Don't keep the database's foreign key names")
	flags.BoolVar(&c.useDBCollation, "use-db-collation", false, "Keep the database's charsets and collations")
	flags.BoolVar(&c.skipLog, "skip-log", false, "Don't record the migrations in the migrations table")
	flags.BoolVar(&c.skipViews, "skip-views", false, "Don't generate views")
	flags.BoolVar(&c.skipProc, "skip-proc", false, "Don't generate stored procedures")
	flags.BoolVar(&c.skipForeignKeys, "skip-foreign-keys", false, "Don't generate foreign keys")
	flags.BoolVar(&c.squash, "squash", false, "Generate everything into one migration")
	flags.BoolVar(&c.withHasTable, "with-has-table", false, "Create each table only when it doesn't exist, with HasTable")
}

// list splits a comma separated option. It returns nil for an empty one.
func list(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// Run implements laravel.Command.
func (c *generateCommand) Run(ctx context.Context, out *console.Console) (err error) {
	st := c.pkg.state.Load()
	if st == nil {
		return ErrNotRegistered
	}

	// db.Connection panics for a name that is not configured.
	name := "default"
	if st.app != nil && st.app.Database.Default != "" {
		name = st.app.Database.Default
	}
	if c.connection != "" {
		if st.app == nil || !hasConnection(st.app.Database.Connections, c.connection) {
			return fmt.Errorf("the connection `%s` is not configured", c.connection)
		}
		name = c.connection
		ctx = db.Connection(ctx, c.connection)
	}
	conn := db.From(ctx)

	introspect := core.DefaultIntrospectOptions()
	if len(out.Args) > 0 {
		introspect.Tables = list(out.Args[0])
	}
	if introspect.Tables == nil {
		introspect.Tables = list(c.tables)
	}
	introspect.Ignore = list(c.ignore)
	introspect.Views = !c.skipViews
	introspect.Procedures = !c.skipProc

	options, err := c.options(st)
	if err != nil {
		return err
	}

	out.Infof("Using connection: %s", name)
	schema, err := Introspect(ctx, conn, introspect)
	if err != nil {
		return err
	}
	var names []string
	for _, table := range schema.Tables {
		names = append(names, table.Name)
	}
	for _, view := range schema.Views {
		names = append(names, view.Name)
	}
	out.Infof("Generating migrations for: %s", strings.Join(names, ","))

	batch, err := c.batch(ctx, out, conn)
	if err != nil {
		return err
	}

	directory := resolve(st.base, c.pathOr(st.cfg.Path))
	generation, err := core.NewGenerator(options).GenerateIn(schema, directory)
	if err != nil {
		return err
	}
	written, err := core.WriteFiles(directory, generation)
	if err != nil {
		return err
	}
	for _, path := range written {
		shown := path
		if relative, err := filepath.Rel(st.base, path); err == nil && !strings.HasPrefix(relative, "..") {
			shown = relative
		}
		out.Linef("Created: %s", filepath.ToSlash(shown))
	}
	for _, note := range generation.Notes {
		out.Warnf("%s: %s", note.Object, note.Message)
	}
	if batch != nil {
		if err := record(ctx, conn, generation, *batch); err != nil {
			return err
		}
		out.Infof("Recorded %d migrations in batch %d.", len(generation.Files), *batch)
	}

	out.Successf("Generated %d migrations.", len(generation.Files))
	return nil
}

func hasConnection(connections map[string]config.Connection, name string) bool {
	_, ok := connections[name]
	return ok
}

func (c *generateCommand) pathOr(fallback string) string {
	if c.path != "" {
		return c.path
	}
	return fallback
}

// options builds the generator's options from the configuration and the
// command's options.
func (c *generateCommand) options(st *state) (core.Options, error) {
	date := core.NowUTC()
	if c.date != "" {
		parsed, err := core.ParseDate(c.date)
		if err != nil {
			return core.Options{}, err
		}
		date = parsed
	}
	options := core.NewOptions(date)
	options.Patterns = st.cfg.Patterns()
	for pattern, value := range map[*string]string{
		&options.Patterns.Table:      c.tableName,
		&options.Patterns.View:       c.viewName,
		&options.Patterns.Procedure:  c.procName,
		&options.Patterns.ForeignKey: c.fkName,
	} {
		if value != "" {
			*pattern = value
		}
	}
	if err := options.Patterns.Validate(); err != nil {
		return options, err
	}
	options.DefaultIndexNames = c.defaultIndexNames
	options.DefaultFKNames = c.defaultFKNames
	options.UseDBCollation = c.useDBCollation
	options.SkipViews = c.skipViews
	options.SkipProcedures = c.skipProc
	options.SkipForeignKeys = c.skipForeignKeys
	options.Squash = c.squash
	options.WithHasTable = c.withHasTable

	template := c.templatePath
	if template == "" {
		template = st.cfg.TemplatePath
	}
	if template != "" {
		path := resolve(st.base, template)
		source, err := os.ReadFile(path)
		if err != nil {
			return options, fmt.Errorf("the migration template: %w", err)
		}
		if err := core.ValidateTemplate(string(source)); err != nil {
			return options, err
		}
		options.Template = string(source)
	}
	return options, nil
}

// batch returns the batch to record the migrations in, if any:
// --log-with-batch, or the answers to two questions when the command runs
// interactively.
func (c *generateCommand) batch(ctx context.Context, out *console.Console, conn *db.DB) (*int, error) {
	if c.skipLog {
		return nil, nil
	}
	if c.logBatch != "" {
		batch, err := strconv.Atoi(strings.TrimSpace(c.logBatch))
		if err != nil {
			return nil, console.Usagef("invalid value `%s` for `--log-with-batch`: it must be a whole number", c.logBatch)
		}
		return &batch, nil
	}
	if out.Input == nil {
		return nil, nil
	}
	yes, err := out.Confirm(ctx, "Do you want to log these migrations in the migrations table?", true)
	if err != nil || !yes {
		return nil, err
	}
	next, err := nextBatch(ctx, conn)
	if err != nil {
		return nil, err
	}
	answer, err := out.Ask(ctx, fmt.Sprintf(
		"Next Batch Number is: %d. We recommend using Batch Number 0 so that it becomes the \"first\" migration.", next),
		console.Default("0"))
	if err != nil {
		return nil, err
	}
	batch, err := strconv.Atoi(strings.TrimSpace(answer))
	if err != nil {
		batch = 0
	}
	return &batch, nil
}

func nextBatch(ctx context.Context, conn *db.DB) (int, error) {
	exists, err := conn.Schema().HasTable(ctx, migrationsTable)
	if err != nil || !exists {
		return 1, err
	}
	batches, err := db.Select[int](ctx, "select coalesce(max(batch), 0) from "+conn.Dialect().Quote(migrationsTable))
	if err != nil {
		return 0, err
	}
	if len(batches) == 0 {
		return 1, nil
	}
	return batches[0] + 1, nil
}

// record records the migrations as run, creating the migrations table as
// migrate does.
func record(ctx context.Context, conn *db.DB, generation *core.Generation, batch int) error {
	exists, err := conn.Schema().HasTable(ctx, migrationsTable)
	if err != nil {
		return err
	}
	if !exists {
		err := conn.Schema().Create(ctx, migrationsTable, func(table *db.Blueprint) {
			table.Increments("id")
			table.String("migration")
			table.Integer("batch")
		})
		if err != nil {
			return err
		}
	}
	for _, file := range generation.Files {
		err := db.Table(migrationsTable).On(conn).Insert(ctx, db.Values{"migration": file.Name(), "batch": batch})
		if err != nil {
			return err
		}
	}
	return nil
}

func resolve(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}
