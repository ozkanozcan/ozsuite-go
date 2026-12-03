package seedgen

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/seedgen"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// stubFile is the name of a custom template inside Config.StubPath.
const stubFile = "seed.stub"

// seedersFile is the file whose All list the command adds seeders to.
const seedersFile = "seeders.go"

// iseedCommand is the iseed console command, with iSeed's options.
type iseedCommand struct {
	cfg Config

	clean, force, noregister, noindex, dumpauto bool
	skipFKChecks, resetSequences                bool
	database, exclude, prerun, postrun          string
	orderBy, direction, where, blobFormat       string
	prefix, suffix                              string
	max, skip, chunkSize                        int
}

func (*iseedCommand) Name() string        { return "iseed" }
func (*iseedCommand) Description() string { return "Generate seed file from table" }

func (*iseedCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        "TABLES",
		Description: "Comma separated table names; every table of the connection when omitted",
	}}
}

func (c *iseedCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.clean, "clean", false, "Empty the iseed section of seeders.go before registering new seeders")
	flags.BoolVar(&c.force, "force", false, "Overwrite existing seeder files without asking")
	flags.StringVar(&c.database, "database", "", "Read from this connection `name`; the seeder writes to it too")
	flags.IntVar(&c.max, "max", 0, "Export at most this many `rows` per table")
	flags.IntVar(&c.chunkSize, "chunksize", 0, "Rows per insert statement")
	flags.StringVar(&c.exclude, "exclude", "", "Comma separated `columns` to leave out")
	flags.StringVar(&c.prerun, "prerun", "", "Comma separated `events` (import/path.Type) dispatched before seeding each table")
	flags.StringVar(&c.postrun, "postrun", "", "Comma separated `events` (import/path.Type) dispatched after seeding each table")
	flags.BoolVar(&c.dumpauto, "dumpauto", true, "Accepted for compatibility with iSeed; seeders are found at compile time")
	flags.BoolVar(&c.noindex, "noindex", false, "Accepted for compatibility with iSeed; rows are always written without indexes")
	flags.BoolVar(&c.noregister, "noregister", false, "Write the seeder file without adding it to seeders.go")
	flags.StringVar(&c.orderBy, "orderby", "", "Sort rows by this `column`")
	flags.StringVar(&c.direction, "direction", "", "Sort direction: asc or desc")
	flags.StringVar(&c.prefix, "classnameprefix", "", "`Text` put before the table in the seeder's name")
	flags.StringVar(&c.suffix, "classnamesuffix", "", "`Text` put after the table in the seeder's name")
	flags.StringVar(&c.where, "where", "", "A SQL `condition` that limits the exported rows, added to the query as written")
	flags.BoolVar(&c.skipFKChecks, "skip-fk-checks", false, "Run the seeder inside schema.WithoutForeignKeyConstraints")
	flags.IntVar(&c.skip, "skip", 0, "Skip this many `rows` before exporting")
	flags.BoolVar(&c.resetSequences, "reset-sequences", false, "Reset the PostgreSQL sequence of id after seeding")
	flags.StringVar(&c.blobFormat, "blob-format", "", "How binary columns are written: hex, base64 or escaped (default ISEED_BLOB_FORMAT)")
}

// list splits a comma separated option. Empty slots are kept, so --prerun
// values stay aligned with the tables.
func list(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func nth(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

// resolve returns path under base, unless it is absolute.
func resolve(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

// connection returns ctx bound to the named connection, and the name when the
// seeder has to select it. The default connection, by name or empty, needs no
// selection.
func connection(ctx context.Context, name string) (context.Context, string, error) {
	cfg := config.From(ctx)
	if name == "" || name == cfg.Database.Default {
		return ctx, "", nil
	}
	if _, ok := cfg.Database.Connections[name]; !ok {
		return ctx, "", fmt.Errorf("the database connection %q is not configured", name)
	}
	return db.Connection(ctx, name), name, nil
}

func (c *iseedCommand) Run(ctx context.Context, cons *console.Console) error {
	blobs := c.cfg.BlobFormat
	if c.blobFormat != "" {
		var err error
		if blobs, err = core.ParseBlobFormat(c.blobFormat); err != nil {
			return err
		}
	}
	switch strings.ToLower(c.direction) {
	case "", "asc", "desc":
	default:
		return fmt.Errorf("the direction %q is not asc or desc", c.direction)
	}
	chunk := c.cfg.ChunkSize
	if c.chunkSize > 0 {
		chunk = c.chunkSize
	}

	base := config.From(ctx).App.BasePath
	dir := resolve(base, c.cfg.Path)
	stub, err := readStub(base, c.cfg.StubPath)
	if err != nil {
		return err
	}
	pkg, err := packageOf(dir)
	if err != nil {
		return err
	}

	ctx, selected, err := connection(ctx, c.database)
	if err != nil {
		return err
	}
	var tables []string
	for _, table := range list(c.argument(cons)) {
		if table != "" {
			tables = append(tables, table)
		}
	}
	if len(tables) == 0 {
		if tables, err = ListTables(ctx); err != nil {
			return err
		}
	}
	prerun, postrun := list(c.prerun), list(c.postrun)

	if c.clean {
		if err := cleanSection(dir); err != nil {
			return err
		}
	}

	read := ReadOptions{
		Exclude:    slices.DeleteFunc(list(c.exclude), func(s string) bool { return s == "" }),
		OrderBy:    c.orderBy,
		Descending: strings.EqualFold(c.direction, "desc"),
		Where:      c.where,
		Max:        c.max,
		Skip:       c.skip,
	}
	for i, table := range tables {
		opts := Options{
			Package: pkg, Prefix: c.prefix, Suffix: c.suffix, Connection: selected, ChunkSize: chunk,
			Prerun: nth(prerun, i), Postrun: nth(postrun, i),
			SkipFKChecks: c.skipFKChecks, ResetSequences: c.resetSequences, BlobFormat: blobs, Stub: stub,
		}
		name, err := core.SeederName(table, c.prefix, c.suffix)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, name+".go")
		if _, err := os.Stat(target); err == nil && !c.force {
			question := "File " + name + ".go already exists. Do you wish to override it?"
			if ok, err := cons.Confirm(ctx, question, false); err != nil || !ok {
				if err != nil && !errors.Is(err, context.Canceled) {
					return err
				}
				continue
			}
		}

		seeder, err := FromDatabase(ctx, table, read, opts)
		if err != nil {
			return err
		}
		if err := writeFile(target, []byte(seeder.Source)); err != nil {
			return err
		}
		if !c.noregister {
			switch err := register(dir, pkg, seeder); {
			case errors.Is(err, core.ErrNoSeederList):
				cons.Warnf("Created %s but %s has no All list to add it to.", seeder.File, seedersFile)
			case err != nil:
				return fmt.Errorf("could not create seed file from table %s: %w", table, err)
			}
		}
		cons.Infof("Created a seed file from table %s", table)
	}
	return nil
}

// argument returns the TABLES argument, or "".
func (c *iseedCommand) argument(cons *console.Console) string {
	if len(cons.Args) > 0 {
		return cons.Args[0]
	}
	return ""
}

func readStub(base, dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	path := filepath.Join(resolve(base, dir), stubFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("could not read the stub: %w", err)
	}
	return string(data), nil
}

// packageOf returns the package of the Go files already in dir, or the
// default seeders package.
func packageOf(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return core.DefaultPackage, nil
	}
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.PackageClauseOnly)
		if err == nil {
			return file.Name.Name, nil
		}
	}
	return core.DefaultPackage, nil
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	return nil
}

// register lists the seeder in dir/seeders.go, creating the file when the
// application has none.
func register(dir, pkg string, seeder Seeder) error {
	path := filepath.Join(dir, seedersFile)
	current, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		current = []byte(core.NewSeedersFile(pkg))
	} else if err != nil {
		return err
	}
	edited, err := core.AddSeeder(current, seeder)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); statErr == nil && string(edited) == string(current) {
		return nil
	}
	return writeFile(path, edited)
}

func cleanSection(dir string) error {
	path := filepath.Join(dir, seedersFile)
	current, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	edited, err := core.CleanSection(current)
	if err != nil {
		return fmt.Errorf("could not clean %s: %w", path, err)
	}
	return writeFile(path, edited)
}
