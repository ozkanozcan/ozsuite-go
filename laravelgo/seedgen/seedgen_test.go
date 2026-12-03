package seedgen_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/seedgen"
)

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_seed_tables", Run: createTables},
}

type testApp struct {
	*laraveltest.Client
	base string
}

func (a testApp) path(elem ...string) string {
	return filepath.Join(append([]string{a.base}, elem...)...)
}

func (a testApp) read(t *testing.T, elem ...string) string {
	t.Helper()
	data, err := os.ReadFile(a.path(elem...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// squash collapses the alignment gofmt adds between map keys and values.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func (a testApp) exists(elem ...string) bool {
	_, err := os.Stat(a.path(elem...))
	return err == nil
}

func options(env map[string]string, configure ...func(*seedgen.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{seedgen.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

// newApp starts an application on an empty SQLite database whose base path is
// a temporary directory. With seed, the tables hold the source rows.
func newApp(t *testing.T, seed bool, env map[string]string, configure ...func(*seedgen.Config)) testApp {
	t.Helper()
	base := t.TempDir()
	vars := map[string]string{"APP_BASE_PATH": base}
	for k, v := range env {
		vars[k] = v
	}
	client := laraveltest.New(t, options(vars, configure...), laraveltest.RefreshDatabase, laraveltest.Env(vars))
	if seed {
		if err := insertSource(client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return testApp{Client: client, base: base}
}

func TestRegisterDefaults(t *testing.T) {
	app := newApp(t, false, nil)
	cfg := seedgen.From(app.Context()).Config
	want := seedgen.DefaultConfig()
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
	if cfg.Path != "database/seeders" || cfg.ChunkSize != 500 || cfg.BlobFormat != seedgen.BlobHex || cfg.StubPath != "" {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestRegisterReadsTheEnvironmentAndConfigureFunctions(t *testing.T) {
	app := newApp(t, false, map[string]string{
		"ISEED_PATH": "db/seeds", "ISEED_CHUNK_SIZE": "10", "ISEED_STUB_PATH": "stubs", "ISEED_BLOB_FORMAT": "Base64",
	}, func(c *seedgen.Config) { c.ChunkSize = 7 })
	cfg := seedgen.From(app.Context()).Config
	want := seedgen.Config{Path: "db/seeds", ChunkSize: 7, StubPath: "stubs", BlobFormat: seedgen.BlobBase64}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
}

func TestRegisterFails(t *testing.T) {
	tests := map[string]struct {
		env       map[string]string
		configure func(*seedgen.Config)
		want      string
	}{
		"bad blob format":  {map[string]string{"ISEED_BLOB_FORMAT": "rot13"}, nil, "rot13"},
		"bad chunk number": {map[string]string{"ISEED_CHUNK_SIZE": "many"}, nil, "ISEED_CHUNK_SIZE"},
		"zero chunk size":  {map[string]string{"ISEED_CHUNK_SIZE": "0"}, nil, "chunk size"},
		"empty path":       {map[string]string{"ISEED_PATH": ""}, func(c *seedgen.Config) { c.Path = "" }, "path"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
			for k, v := range tt.env {
				vars[k] = v
			}
			opts := options(vars)
			opts.Packages = []laravel.Package{seedgen.New(tt.configure)}
			_, err := laravel.New(opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one that mentions %q", err, tt.want)
			}
		})
	}
}

func TestCommandWritesAndRegistersASeeder(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed users").AssertSuccessful().AssertErrorOutputContains("Created a seed file from table users")
	src := app.read(t, "database", "seeders", "users_table_seeder.go")
	flat := squash(src)
	for _, want := range []string{
		"package seeders",
		"func usersTableSeeder(ctx context.Context) error {",
		`db.Table("users").Delete(ctx)`,
		`"email": "admin@example.com"`,
		`"bio": nil`,
		"int64(9223372036854775807)",
		"time.Date(2024, time.February, 29, 15, 30, 0, 0, time.UTC)",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("seeder lacks %q:\n%s", want, src)
		}
	}
	seeders := app.read(t, "database", "seeders", "seeders.go")
	if !strings.Contains(seeders, `{Name: "users_table_seeder", Run: usersTableSeeder},`) || !strings.Contains(seeders, "// iseed_start") {
		t.Errorf("seeders.go:\n%s", seeders)
	}

	// Running it again for the same table asks, and the default answer is no.
	app.Command("iseed users", laraveltest.Answer("File users_table_seeder.go already exists. Do you wish to override it?", "no")).
		AssertSuccessful().AssertErrorOutputMissing("Created a seed file")
	app.Command("iseed users", laraveltest.Answer("File users_table_seeder.go already exists. Do you wish to override it?", "yes")).
		AssertSuccessful().AssertErrorOutputContains("Created a seed file from table users")
	if got := strings.Count(app.read(t, "database", "seeders", "seeders.go"), "users_table_seeder"); got != 1 {
		t.Errorf("the seeder is listed %d times", got)
	}
}

func TestCommandWithoutTablesSeedsEveryTable(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed --force").AssertSuccessful()
	for _, table := range roundTripTables {
		if !app.exists("database", "seeders", table+"_table_seeder.go") {
			t.Errorf("no seeder for %s", table)
		}
	}
	seeders := app.read(t, "database", "seeders", "seeders.go")
	for _, table := range roundTripTables {
		if !strings.Contains(seeders, table+"_table_seeder") {
			t.Errorf("%s is not listed:\n%s", table, seeders)
		}
	}
}

func TestCommandSeveralTablesAndSpacing(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed 'users, posts'").AssertSuccessful()
	if !app.exists("database", "seeders", "users_table_seeder.go") || !app.exists("database", "seeders", "posts_table_seeder.go") {
		t.Error("expected seeders for users and posts")
	}
	if app.exists("database", "seeders", "files_table_seeder.go") {
		t.Error("files was not asked for")
	}
}

func TestCommandRowOptions(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed users --max=2 --skip=1 --orderby=id --direction=desc --exclude=bio,score,big,created_at,active --where='id < 4'").AssertSuccessful()
	src := app.read(t, "database", "seeders", "users_table_seeder.go")
	// id < 4 leaves 3, 2, 1 in descending order; skip 1 and max 2 keep 2 and 1.
	if strings.Contains(src, "admin@example.com") == false || strings.Contains(src, "o'brien@example.com") == false {
		t.Errorf("rows 1 and 2 expected:\n%s", src)
	}
	if strings.Contains(src, "zero-width") || strings.Contains(src, "emoji@") {
		t.Errorf("rows 3 and 4 must be left out:\n%s", src)
	}
	if strings.Index(src, "o'brien") > strings.Index(src, "admin@") {
		t.Errorf("descending order expected:\n%s", src)
	}
	for _, column := range []string{`"bio"`, `"score"`, `"big"`, `"created_at"`, `"active"`} {
		if strings.Contains(src, column) {
			t.Errorf("column %s should be excluded", column)
		}
	}
	if !strings.Contains(src, `"id"`) || !strings.Contains(src, `"name"`) || !strings.Contains(src, `"email"`) {
		t.Errorf("kept columns missing:\n%s", src)
	}
}

func TestCommandChunkSizeAndNaming(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed users --chunksize=3 --classnameprefix=Demo --classnamesuffix=Backup").AssertSuccessful()
	src := app.read(t, "database", "seeders", "demo_users_table_backup_seeder.go")
	if got := strings.Count(src, ".Insert(ctx,"); got != 2 {
		t.Errorf("4 rows in chunks of 3 make 2 inserts, got %d", got)
	}
	if !strings.Contains(src, "func demoUsersTableBackupSeeder(") {
		t.Errorf("function name:\n%s", src)
	}
	if !strings.Contains(app.read(t, "database", "seeders", "seeders.go"), `{Name: "demo_users_table_backup_seeder", Run: demoUsersTableBackupSeeder},`) {
		t.Error("not listed")
	}
}

func TestCommandNoregisterAndAcceptedLegacyFlags(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed users --noregister --noindex --dumpauto=false").AssertSuccessful()
	if !app.exists("database", "seeders", "users_table_seeder.go") {
		t.Error("the seeder was not written")
	}
	if app.exists("database", "seeders", "seeders.go") {
		t.Error("--noregister must not create seeders.go")
	}
}

func TestCommandKeepsAnExistingSeedersFile(t *testing.T) {
	app := newApp(t, true, nil)
	existing := `package seeds

import laravel "go.laravel.com"

var All = []laravel.Seeder{
	{Name: "roles", Run: roles},
	// iseed_start
	{Name: "old_table_seeder", Run: oldTableSeeder},
	// iseed_end
	{Name: "last", Run: last},
}
`
	if err := os.MkdirAll(app.path("database", "seeders"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.path("database", "seeders", "seeders.go"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("iseed posts").AssertSuccessful()
	if !strings.HasPrefix(app.read(t, "database", "seeders", "posts_table_seeder.go"), "package seeds\n") {
		t.Error("the new seeder must use the package of the directory")
	}
	want := "\t{Name: \"roles\", Run: roles},\n\t// iseed_start\n\t{Name: \"old_table_seeder\", Run: oldTableSeeder},\n" +
		"\t{Name: \"posts_table_seeder\", Run: postsTableSeeder},\n\t// iseed_end\n\t{Name: \"last\", Run: last},\n"
	if got := app.read(t, "database", "seeders", "seeders.go"); !strings.Contains(got, want) {
		t.Errorf("seeders.go:\n%s", got)
	}

	app.Command("iseed users --clean").AssertSuccessful()
	want = "\t{Name: \"roles\", Run: roles},\n\t// iseed_start\n\t{Name: \"users_table_seeder\", Run: usersTableSeeder},\n\t// iseed_end\n\t{Name: \"last\", Run: last},\n"
	if got := app.read(t, "database", "seeders", "seeders.go"); !strings.Contains(got, want) {
		t.Errorf("after --clean:\n%s", got)
	}
}

func TestCommandWarnsWhenSeedersFileHasNoList(t *testing.T) {
	app := newApp(t, true, nil)
	if err := os.MkdirAll(app.path("database", "seeders"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.path("database", "seeders", "seeders.go"), []byte("package seeders\n\nvar Other = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := app.Command("iseed users").AssertSuccessful()
	res.AssertErrorOutputContains("has no All list")
	if !app.exists("database", "seeders", "users_table_seeder.go") {
		t.Error("the seeder is still written")
	}
}

func TestCommandBlobFormats(t *testing.T) {
	app := newApp(t, true, nil)
	for format, want := range map[string]string{
		"hex":     `filesTableSeederHex("00")`,
		"base64":  `filesTableSeederBase64("AA==")`,
		"escaped": `[]byte("\x00")`,
	} {
		app.Command("iseed files --force --noregister --blob-format=" + format).AssertSuccessful()
		if src := app.read(t, "database", "seeders", "files_table_seeder.go"); !strings.Contains(src, want) {
			t.Errorf("%s: want %s in\n%s", format, want, src)
		}
	}
	// The configuration sets the default, the flag overrides it.
	app = newApp(t, true, map[string]string{"ISEED_BLOB_FORMAT": "escaped"})
	app.Command("iseed files --noregister").AssertSuccessful()
	if src := app.read(t, "database", "seeders", "files_table_seeder.go"); !strings.Contains(src, `[]byte("\x00")`) {
		t.Errorf("ISEED_BLOB_FORMAT ignored:\n%s", src)
	}
}

func TestCommandEventsAndForeignKeyAndSequenceOptions(t *testing.T) {
	app := newApp(t, true, nil)
	app.Command("iseed users,posts --noregister --prerun=example.com/app/events.Started,Starting --postrun=,Done --skip-fk-checks --reset-sequences").AssertSuccessful()
	users := app.read(t, "database", "seeders", "users_table_seeder.go")
	for _, want := range []string{"prerun.Started{}", `prerun "example.com/app/events"`, "schema.WithoutForeignKeyConstraints", "setval(pg_get_serial_sequence('users', 'id')"} {
		if !strings.Contains(users, want) {
			t.Errorf("users seeder lacks %q:\n%s", want, users)
		}
	}
	if strings.Contains(users, "postrun") {
		t.Errorf("users has no postrun event:\n%s", users)
	}
	posts := app.read(t, "database", "seeders", "posts_table_seeder.go")
	if !strings.Contains(posts, "event.Dispatch(ctx, Starting{})") || !strings.Contains(posts, "event.Dispatch(ctx, Done{})") {
		t.Errorf("posts events:\n%s", posts)
	}
}

func TestCommandCustomPathAndStub(t *testing.T) {
	app := newApp(t, true, map[string]string{"ISEED_PATH": "db/seeds", "ISEED_STUB_PATH": "stubs"})
	if err := os.MkdirAll(app.path("stubs"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "package {{package}}\n\n{{imports}}\n\n// custom {{class}} for {{table}}\nfunc {{function}}(ctx context.Context) error {\n{{statements}}\treturn nil\n}\n"
	if err := os.WriteFile(app.path("stubs", "seed.stub"), []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("iseed files").AssertSuccessful()
	if src := app.read(t, "db", "seeds", "files_table_seeder.go"); !strings.Contains(src, "// custom filesTableSeeder for files") {
		t.Errorf("custom stub ignored:\n%s", src)
	}
	if !app.exists("db", "seeds", "seeders.go") {
		t.Error("seeders.go must be next to the seeders")
	}

	// A typo in a stub is an error, and the unknown stub file is too.
	if err := os.WriteFile(app.path("stubs", "seed.stub"), []byte("package {{package}}\n{{typo}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("iseed users").AssertFailed().AssertErrorOutputContains("typo")
	if err := os.Remove(app.path("stubs", "seed.stub")); err != nil {
		t.Fatal(err)
	}
	app.Command("iseed users").AssertFailed().AssertErrorOutputContains("could not read the stub")
}

func TestCommandFailures(t *testing.T) {
	app := newApp(t, true, nil)
	tests := map[string]string{
		"iseed nope":                              "Table nope was not found.",
		"iseed users --orderby=nope":              `"nope"`,
		"iseed users --direction=sideways":        "asc or desc",
		"iseed users --blob-format=rot13":         "rot13",
		"iseed users --database=elsewhere":        `"elsewhere" is not configured`,
		"iseed files --exclude=id,name,data":      "every column of files is excluded",
		"iseed users --prerun='not an event'":     "not an event",
		"iseed users --reset-sequences --max=abc": "invalid value",
		"iseed users --where='nope nope'":         "nope",
	}
	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			app.Command(line).AssertFailed().AssertErrorOutputContains(want)
		})
	}
	if app.exists("database") {
		t.Error("a failed run must not leave files behind")
	}
}

func TestReadTableConvertsValues(t *testing.T) {
	app := newApp(t, true, nil)
	table, err := seedgen.ReadTable(app.Context(), "files", seedgen.ReadOptions{OrderBy: "id"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(table.Columns, ",") != "id,name,data" || len(table.Rows) != 4 {
		t.Fatalf("table = %+v", table)
	}
	if b, ok := table.Rows[0][2].([]byte); !ok || len(b) != 1 {
		t.Errorf("blob = %#v", table.Rows[0][2])
	}
	if table.Rows[2][2] != nil {
		t.Errorf("NULL = %#v", table.Rows[2][2])
	}
	if _, ok := table.Rows[0][1].(string); !ok {
		t.Errorf("text = %#v", table.Rows[0][1])
	}

	var missing *seedgen.TableNotFoundError
	if _, err := seedgen.ReadTable(app.Context(), "ghost", seedgen.ReadOptions{}); !errors.As(err, &missing) || missing.Table != "ghost" {
		t.Errorf("error = %v", err)
	}
	names, err := seedgen.ListTables(app.Context())
	if err != nil || !strings.Contains(strings.Join(names, ","), "users") {
		t.Errorf("tables = %v, %v", names, err)
	}
}

func TestFromDatabaseGeneratesWithoutTheCommand(t *testing.T) {
	app := newApp(t, true, nil)
	seeder, err := seedgen.FromDatabase(app.Context(), "posts", seedgen.ReadOptions{Max: 1, OrderBy: "id"}, seedgen.Options{Package: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if seeder.Name != "posts_table_seeder" || !strings.HasPrefix(seeder.Source, "package demo\n") || strings.Contains(seeder.Source, "Second") {
		t.Errorf("seeder = %+v", seeder)
	}
}

func TestGenerateWithoutADatabase(t *testing.T) {
	s, err := seedgen.Generate(seedgen.Table{Name: "tags", Columns: []string{"id"}, Rows: [][]any{{1}}}, seedgen.Options{})
	if err != nil || s.File != "tags_table_seeder.go" {
		t.Errorf("seeder = %+v, %v", s, err)
	}
	if name, err := seedgen.SeederName("tags", "", ""); err != nil || name != "tags_table_seeder" {
		t.Errorf("name = %q, %v", name, err)
	}
	if _, err := seedgen.ParseBlobFormat("zip"); !errors.Is(err, seedgen.ErrBlobFormat) {
		t.Errorf("error = %v", err)
	}
}

var _ context.Context // keep the import when the helpers change
