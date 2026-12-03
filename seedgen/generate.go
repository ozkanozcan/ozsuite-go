package seedgen

import (
	"fmt"
	"go/format"
	"regexp"
	"sort"
	"strings"
)

// DefaultChunkSize is the number of rows written per insert unless
// [Options.ChunkSize] says otherwise.
const DefaultChunkSize = 500

// DefaultPackage is the package of the generated file unless [Options.Package]
// says otherwise: the one of a new application's database/seeders.
const DefaultPackage = "seeders"

// maxParametersPerInsert keeps one insert below the smallest bound-parameter
// limit of the supported databases (32,766 on SQLite).
const maxParametersPerInsert = 30000

// Table holds the rows of one table, ready to be written as a seeder.
type Table struct {
	// Name is the table name.
	Name string
	// Columns are the column names, in the order of each row's values.
	Columns []string
	// Rows holds one value per column in each row. See the package comment
	// for the supported types.
	Rows [][]any
}

// Options say how a seeder is written. The fields mirror the options of
// `php artisan iseed`; the zero value is valid.
type Options struct {
	// Package is the package clause of the file (default [DefaultPackage]).
	Package string
	// Prefix is text put before the table in the seeder's name
	// (--classnameprefix).
	Prefix string
	// Suffix is text put after "table" in the seeder's name
	// (--classnamesuffix).
	Suffix string
	// Connection, when not empty, makes the seeder write to this named
	// connection (--database).
	Connection string
	// ChunkSize is the most rows in one insert (--chunksize, default
	// [DefaultChunkSize]). Wide tables get smaller chunks, so a single
	// statement never binds more than 30,000 values.
	ChunkSize int
	// Prerun is an event dispatched before the table is touched (--prerun):
	// "import/path.Type" for a struct type of another package, or "Type" for
	// one of the seeders package. The event is the zero value of the type.
	// A listener that returns an error stops the seeder.
	Prerun string
	// Postrun is an event dispatched after the rows are inserted
	// (--postrun), written like Prerun.
	Postrun string
	// SkipFKChecks runs the statements inside the framework's
	// schema.WithoutForeignKeyConstraints (--skip-fk-checks).
	SkipFKChecks bool
	// ResetSequences moves the PostgreSQL sequence of the id column past the
	// largest id after the insert; other databases are left alone
	// (--reset-sequences).
	ResetSequences bool
	// BlobFormat is how binary columns are written (default [BlobHex]).
	BlobFormat BlobFormat
	// Stub is a custom template (stub_path). Empty uses [DefaultStub].
	Stub string
}

// Seeder is a generated seeder.
type Seeder struct {
	// Name is the seeder's name for db:seed, such as "users_table_seeder".
	Name string
	// Func is the Go function, such as "usersTableSeeder".
	Func string
	// File is the file name, "<Name>.go".
	File string
	// Source is the gofmt'd source of the file.
	Source string
}

// Entry returns the element that lists the seeder in database/seeders'
// All slice.
func (s Seeder) Entry() string {
	return fmt.Sprintf("{Name: %s, Run: %s},", Quote(s.Name), s.Func)
}

var (
	identifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	sqlNamePattern    = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	packagePattern    = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

// event is a parsed --prerun or --postrun value.
type event struct {
	path, typeName string
}

// parseEvent reads "import/path.Type" or "Type". An empty text is no event.
func parseEvent(text string) (*event, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	path, typeName := "", text
	if i := strings.LastIndex(text, "."); i >= 0 {
		path, typeName = text[:i], text[i+1:]
	}
	if !identifierPattern.MatchString(typeName) || strings.ContainsAny(path, " \t\r\n\"`\\") || (text != typeName && path == "") {
		return nil, invalidName(text, `an event is "import/path.Type" or "Type"`)
	}
	return &event{path: path, typeName: typeName}, nil
}

// Generate writes the seeder for t: a function that deletes the table's rows
// and inserts the given ones in chunks, like iSeed's DB::table(..)->delete()
// and insert().
//
// It returns an error when the table name cannot make a seeder name, a row
// has the wrong number of values, a value has an unsupported type, an event
// is not written as "import/path.Type", or a custom stub uses an unknown
// placeholder or does not produce valid Go.
func Generate(t Table, opts Options) (Seeder, error) {
	name, err := SeederName(t.Name, opts.Prefix, opts.Suffix)
	if err != nil {
		return Seeder{}, err
	}
	funcName, err := FuncName(t.Name, opts.Prefix, opts.Suffix)
	if err != nil {
		return Seeder{}, err
	}
	pkg := opts.Package
	if pkg == "" {
		pkg = DefaultPackage
	}
	if !packagePattern.MatchString(pkg) {
		return Seeder{}, invalidName(pkg, "a package name is lowercase letters, digits and underscores")
	}
	for i, row := range t.Rows {
		if len(row) != len(t.Columns) {
			return Seeder{}, fmt.Errorf("%w: table %s, row %d has %d values, expected %d",
				ErrRowWidth, t.Name, i, len(row), len(t.Columns))
		}
	}
	pre, err := parseEvent(opts.Prerun)
	if err != nil {
		return Seeder{}, err
	}
	post, err := parseEvent(opts.Postrun)
	if err != nil {
		return Seeder{}, err
	}
	blobs := opts.BlobFormat
	if blobs == "" {
		blobs = BlobHex
	}
	if _, err := ParseBlobFormat(string(blobs)); err != nil {
		return Seeder{}, err
	}

	g := &generator{
		table:  t,
		opts:   opts,
		render: &renderer{blobs: blobs, funcName: funcName},
		imports: map[string]string{
			"context": "", "go.laravel.com/db": "",
		},
	}
	preAlias, postAlias := "prerun", "postrun"
	if pre != nil && post != nil && pre.path != "" && pre.path == post.path {
		// One package for both events is imported once.
		preAlias, postAlias = "seedevent", "seedevent"
	}
	prerun := g.eventStatement(pre, preAlias)
	postrun := g.eventStatement(post, postAlias)

	level := 1
	if opts.SkipFKChecks {
		level = 2
	}
	deletes, inserts, err := g.data(level)
	if err != nil {
		return Seeder{}, err
	}

	var statements strings.Builder
	connection := ""
	if opts.Connection != "" {
		connection = "ctx = db.Connection(ctx, " + Quote(opts.Connection) + ")"
		statements.WriteString("\t" + connection + "\n\n")
	}
	if opts.SkipFKChecks {
		g.imports["go.laravel.com/schema"] = ""
		statements.WriteString("\tif err := schema.WithoutForeignKeyConstraints(ctx, func(ctx context.Context) error {\n")
		statements.WriteString(deletes + inserts)
		statements.WriteString("\n\t\treturn nil\n\t}); err != nil {\n\t\treturn err\n\t}\n")
	} else {
		statements.WriteString(deletes + inserts)
	}
	if opts.ResetSequences {
		reset, err := g.resetSequence()
		if err != nil {
			return Seeder{}, err
		}
		statements.WriteString(reset)
	}
	statements.WriteString("\n")

	stub := opts.Stub
	if stub == "" {
		stub = DefaultStub
	}
	source, err := fill(stub, map[string]string{
		"package":           pkg,
		"imports":           g.importBlock(),
		"function":          funcName,
		"class":             funcName,
		"table":             t.Name,
		"connection":        connection,
		"statements":        statements.String(),
		"insert_statements": inserts,
		"prerun_event":      prerun,
		"postrun_event":     postrun,
		"helpers":           g.render.helpers(),
	})
	if err != nil {
		return Seeder{}, err
	}
	formatted, err := format.Source([]byte(source))
	if err != nil {
		return Seeder{}, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}

	return Seeder{Name: name, Func: funcName, File: name + ".go", Source: string(formatted)}, nil
}

type generator struct {
	table  Table
	opts   Options
	render *renderer
	// imports maps an import path to its alias ("" for none).
	imports map[string]string
}

func (g *generator) importBlock() string {
	r := g.render
	for path, used := range map[string]bool{"time": r.time, "math": r.math, "encoding/hex": r.hex, "encoding/base64": r.base64} {
		if used {
			g.imports[path] = ""
		}
	}
	var std, other []string
	for path, alias := range g.imports {
		line := "\t" + Quote(path)
		if alias != "" {
			line = "\t" + alias + " " + Quote(path)
		}
		if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
			other = append(other, line)
		} else {
			std = append(std, line)
		}
	}
	sort.Strings(std)
	sort.Strings(other)
	block := "import (\n" + strings.Join(std, "\n")
	if len(other) > 0 {
		block += "\n\n" + strings.Join(other, "\n")
	}
	return block + "\n)"
}

// eventStatement returns the statement that dispatches ev, or "".
func (g *generator) eventStatement(ev *event, alias string) string {
	if ev == nil {
		return ""
	}
	g.imports["go.laravel.com/event"] = ""
	literal := ev.typeName + "{}"
	if ev.path != "" {
		g.imports[ev.path] = alias
		literal = alias + "." + literal
	}
	return "\tif err := event.Dispatch(ctx, " + literal + "); err != nil {\n\t\treturn err\n\t}\n\n"
}

func tableExpr(table string) string { return "db.Table(" + Quote(table) + ")" }

// data returns the delete and insert statements, indented by level tabs.
func (g *generator) data(level int) (deletes, inserts string, err error) {
	t := g.table
	tabs := func(n int) string { return strings.Repeat("\t", n) }
	deletes = tabs(level) + "if _, err := " + tableExpr(t.Name) + ".Delete(ctx); err != nil {\n" +
		tabs(level+1) + "return err\n" + tabs(level) + "}\n"

	chunk := g.opts.ChunkSize
	if chunk < 1 {
		chunk = DefaultChunkSize
	}
	columns := max(len(t.Columns), 1)
	chunk = min(chunk, max(maxParametersPerInsert/columns, 1))

	var b strings.Builder
	for start := 0; start < len(t.Rows); start += chunk {
		rows := t.Rows[start:min(start+chunk, len(t.Rows))]
		b.WriteString("\n" + tabs(level) + "if err := " + tableExpr(t.Name) + ".Insert(ctx,\n")
		for _, row := range rows {
			b.WriteString(tabs(level+1) + "db.Values{\n")
			for i, value := range row {
				expr, err := g.render.expr(value)
				if err != nil {
					return "", "", fmt.Errorf("table %s, column %s: %w", t.Name, t.Columns[i], err)
				}
				b.WriteString(tabs(level+2) + Quote(t.Columns[i]) + ": " + expr + ",\n")
			}
			b.WriteString(tabs(level+1) + "},\n")
		}
		b.WriteString(tabs(level) + "); err != nil {\n" + tabs(level+1) + "return err\n" + tabs(level) + "}\n")
	}
	return deletes, b.String(), nil
}

// resetSequence returns the PostgreSQL sequence reset, or "" for a table
// without an id column.
func (g *generator) resetSequence() (string, error) {
	hasID := false
	for _, column := range g.table.Columns {
		hasID = hasID || column == "id"
	}
	if !hasID {
		return "", nil
	}
	if !sqlNamePattern.MatchString(g.table.Name) {
		return "", invalidName(g.table.Name, "ResetSequences needs a table name of letters, digits and underscores")
	}
	sql := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), COALESCE((SELECT MAX(id) FROM %[1]s), 1))", g.table.Name)
	return "\n\t// Move the PostgreSQL sequence of `id` past the largest seeded id.\n" +
		"\tif db.From(ctx).Dialect() == db.Postgres {\n" +
		"\t\tif _, err := db.Exec(ctx, " + Quote(sql) + "); err != nil {\n\t\t\treturn err\n\t\t}\n\t}\n", nil
}
