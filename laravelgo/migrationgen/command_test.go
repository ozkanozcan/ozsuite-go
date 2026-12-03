package migrationgen_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	core "github.com/ozkanozcan/ozsuite-go/migrationgen"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen"
)

var smallSchema = []string{
	`create table "users" ("id" integer primary key autoincrement not null, "email" varchar not null)`,
	`create unique index "users_email_unique" on "users" ("email")`,
	`create table "logs" ("message" text not null)`,
	`create view "emails" as select "email" from "users"`,
}

func small(t *testing.T) *laraveltest.Client {
	t.Helper()

	client := newApp(t, nil)
	exec(t, client, smallSchema...)

	return client
}

func TestTheConfigReadsTheEnvironment(t *testing.T) {
	pkg := migrationgen.New()
	laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{pkg}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	if got := pkg.Config(); got != migrationgen.DefaultConfig() {
		t.Errorf("defaults: %+v", got)
	}

	pkg = migrationgen.New(func(c *migrationgen.Config) { c.ViewFilename = "[datetime]_view_[name].go" })
	laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{pkg}},
		laraveltest.Env(map[string]string{
			"DATABASE_URL":                      "sqlite::memory:",
			"MIGRATION_GENERATOR_PATH":          "database/generated",
			"MIGRATION_GENERATOR_FK_FILENAME":   "[datetime]_fk_[name].go",
			"MIGRATION_GENERATOR_TEMPLATE_PATH": "stubs/migration.stub",
		}))
	cfg := pkg.Config()
	if cfg.Path != "database/generated" || cfg.ForeignKeyFilename != "[datetime]_fk_[name].go" ||
		cfg.ViewFilename != "[datetime]_view_[name].go" || cfg.TemplatePath != "stubs/migration.stub" {
		t.Errorf("config %+v", cfg)
	}
	if patterns := cfg.Patterns(); patterns.Table != core.DefaultTablePattern || patterns.ForeignKey != "[datetime]_fk_[name].go" {
		t.Errorf("patterns %+v", patterns)
	}
}

func TestAnInvalidFilenamePatternStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{migrationgen.New(func(c *migrationgen.Config) { c.TableFilename = "[datetime]_[name].php" })},
	})
	if err == nil || !strings.Contains(err.Error(), "invalid filename pattern") {
		t.Errorf("error %v", err)
	}
}

func TestItFiltersTablesAndAppliesNamingOptions(t *testing.T) {
	client := small(t)
	dir := t.TempDir()
	client.CommandArgs([]string{
		"migrate:generate", "users,logs,emails", "--ignore=logs", "--skip-views", "--default-index-names",
		"--table-filename=[datetime]_make_[name].go", "--date=2026-12-02", "--skip-log", "--path", dir,
	}).AssertSuccessful().AssertErrorOutputContains("Generating migrations for: users")

	files := readDir(t, dir)
	if got := strings.Join(names(files), ","); got != "2026_12_02_000000_make_users.go,migrations.go" {
		t.Fatalf("files %s", got)
	}
	assertContains(t, files["2026_12_02_000000_make_users.go"], `table.String("email").Unique()`, "func makeUsers(")

	dir = t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "-t", "logs", "--skip-log", "--path", dir}).AssertSuccessful()
	got := names(readDir(t, dir))
	if len(got) != 2 || !strings.HasSuffix(got[0], "_create_logs_table.go") {
		t.Errorf("files %v", got)
	}
}

func assertContains(t *testing.T, text string, parts ...string) {
	t.Helper()

	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in:\n%s", part, text)
		}
	}
}

type recorded struct {
	Migration string
	Batch     int
}

func recordedMigrations(t *testing.T, client *laraveltest.Client) []recorded {
	t.Helper()

	rows, err := db.Select[recorded](client.Context(), "select migration, batch from migrations order by migration")
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func TestItRecordsTheMigrationsWithABatch(t *testing.T) {
	client := small(t)
	dir := t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "--log-with-batch=0", "--date=2026-12-02 08:00:00", "--path", dir}).
		AssertSuccessful().AssertErrorOutputContains("Recorded 3 migrations in batch 0.")

	want := []recorded{
		{"2026_12_02_080000_create_logs_table", 0},
		{"2026_12_02_080000_create_users_table", 0},
		{"2026_12_02_080001_create_emails_view", 0},
	}
	got := recordedMigrations(t, client)
	if len(got) != len(want) {
		t.Fatalf("recorded %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("recorded[%d] = %v, want %v", i, got[i], want[i])
		}
	}

	// The migrations table itself is never generated.
	again := t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "--skip-log", "--path", again}).AssertSuccessful()
	for name := range readDir(t, again) {
		if strings.Contains(name, "create_migrations_table") {
			t.Errorf("generated %s", name)
		}
	}
}

func TestItAsksWhetherToRecordTheMigrations(t *testing.T) {
	const confirm = "Do you want to log these migrations in the migrations table?"
	const batch = "Next Batch Number is: 1. We recommend using Batch Number 0 so that it becomes the \"first\" migration."

	client := small(t)
	client.CommandArgs([]string{"migrate:generate", "--path", t.TempDir()},
		laraveltest.Answer(confirm, "yes"), laraveltest.Answer(batch, "7")).AssertSuccessful()
	if got := recordedMigrations(t, client); len(got) != 3 || got[0].Batch != 7 {
		t.Errorf("recorded %v", got)
	}

	client = small(t)
	client.CommandArgs([]string{"migrate:generate", "--path", t.TempDir()}, laraveltest.Answer(confirm, "no")).AssertSuccessful()
	if ok, _ := db.From(client.Context()).Schema().HasTable(client.Context(), "migrations"); ok {
		t.Error("the migrations table exists after the answer no")
	}

	// Without a terminal nothing is asked and nothing is recorded.
	client = small(t)
	client.CommandArgs([]string{"migrate:generate", "--path", t.TempDir()}).AssertSuccessful()
	if ok, _ := db.From(client.Context()).Schema().HasTable(client.Context(), "migrations"); ok {
		t.Error("the migrations table exists without --log-with-batch")
	}

	// The next batch continues after the highest one in the table.
	client = small(t)
	client.CommandArgs([]string{"migrate:generate", "--log-with-batch=3", "--path", t.TempDir()}).AssertSuccessful()
	client.CommandArgs([]string{"migrate:generate", "--path", t.TempDir(), "--date=2027-01-01"},
		laraveltest.Answer(confirm, "yes"),
		laraveltest.Answer("Next Batch Number is: 4. We recommend using Batch Number 0 so that it becomes the \"first\" migration.", "4"),
	).AssertSuccessful()
	if got := recordedMigrations(t, client); got[len(got)-1].Batch != 4 {
		t.Errorf("recorded %v", got)
	}
}

func TestItUsesACustomTemplate(t *testing.T) {
	client := small(t)
	dir := t.TempDir()
	template := filepath.Join(dir, "template.stub")
	if err := os.WriteFile(template, []byte("// Generated from the legacy database.\npackage {{ package }}\n\n{{ use }}\n\nfunc {{ function }}(ctx context.Context) error {\n{{ up }}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "--tables=logs", "--skip-log", "--template-path", template, "--path", out}).AssertSuccessful()
	for name, contents := range readDir(t, out) {
		if name != "migrations.go" && !strings.HasPrefix(contents, "// Generated from the legacy database.\npackage migrations\n") {
			t.Errorf("%s:\n%s", name, contents)
		}
	}

	client.CommandArgs([]string{"migrate:generate", "--template-path", filepath.Join(dir, "missing.stub"), "--path", out}).AssertFailed()
	if err := os.WriteFile(template, []byte("no placeholders"), 0o644); err != nil {
		t.Fatal(err)
	}
	client.CommandArgs([]string{"migrate:generate", "--template-path", template, "--path", out}).AssertFailed().AssertErrorOutputContains("{{ up }}")
}

func TestItRejectsBadOptions(t *testing.T) {
	client := small(t)
	dir := t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "--date=next tuesday", "--path", dir}).AssertFailed().AssertErrorOutputContains("is not a date")
	client.CommandArgs([]string{"migrate:generate", "--table-filename=[datetime]_[name].php", "--path", dir}).AssertFailed().AssertErrorOutputContains("invalid filename pattern")
	client.CommandArgs([]string{"migrate:generate", "--log-with-batch=first", "--path", dir}).AssertFailed()
	client.CommandArgs([]string{"migrate:generate", "--connection=nowhere", "--path", dir}).AssertFailed().AssertErrorOutputContains("`nowhere` is not configured")
	if got := readDir(t, dir); len(got) != 0 {
		t.Errorf("files written despite the errors: %v", names(got))
	}
}

func TestItReadsAnotherConnection(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{migrationgen.New()},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Connections = map[string]config.Connection{"legacy": {URL: "sqlite::memory:", MaxConnections: 1}}
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	if _, err := db.Unprepared(db.Connection(client.Context(), "legacy"), `create table "orders" ("id" integer primary key autoincrement not null)`); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "-c", "legacy", "--skip-log", "--path", dir}).
		AssertSuccessful().AssertErrorOutputContains("Using connection: legacy")
	if got := names(readDir(t, dir)); len(got) != 2 || !strings.HasSuffix(got[0], "_create_orders_table.go") {
		t.Errorf("files %v", got)
	}

	// The default connection is empty: it has no table to generate, and
	// nothing is written.
	dir = t.TempDir()
	client.CommandArgs([]string{"migrate:generate", "--skip-log", "--path", dir}).
		AssertSuccessful().AssertErrorOutputContains("Generated 0 migrations.")
	if got := names(readDir(t, dir)); len(got) != 0 {
		t.Errorf("files %v", got)
	}
}

func TestItAddsToAnExistingMigrationsList(t *testing.T) {
	client := small(t)
	dir := t.TempDir()
	existing := `package schema

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "2026_01_01_000000_create_posts_table", Run: createPostsTable},
}
`
	for name, contents := range map[string]string{
		"migrations.go": existing,
		"posts.go":      "package schema\n\nfunc createPostsTable() {}\n\nfunc createUsersTable() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	client.CommandArgs([]string{"migrate:generate", "--tables=users", "--skip-log", "--date=2026-12-02", "--path", dir}).AssertSuccessful()

	files := readDir(t, dir)
	assertContains(t, files["migrations.go"],
		`{Name: "2026_01_01_000000_create_posts_table", Run: createPostsTable},`,
		`{Name: "2026_12_02_000000_create_users_table", Run: createUsersTable2},`)
	assertContains(t, files["2026_12_02_000000_create_users_table.go"], "package schema\n", "func createUsersTable2(")
}

func TestTheProgrammaticAPIGeneratesWithoutWriting(t *testing.T) {
	client := small(t)
	opts := core.NewOptions(core.NowUTC())
	generation, err := migrationgen.Generate(client.Context(), db.From(client.Context()), core.DefaultIntrospectOptions(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(generation.Files) != 3 {
		t.Errorf("%d files", len(generation.Files))
	}

	schema, err := migrationgen.Introspect(client.Context(), db.From(client.Context()), core.DefaultIntrospectOptions())
	if err != nil || schema.Driver != migrationgen.SQLite || len(schema.Tables) != 2 || len(schema.Views) != 1 {
		t.Errorf("schema %+v %v", schema, err)
	}

	if migrationgen.From(client.Context()) == nil {
		t.Error("the service is not registered")
	}
}

func TestACatalogQueryErrorMatchesErrQuery(t *testing.T) {
	database := migrationgen.ConnectionDatabase{Conn: db.From(small(t).Context())}
	_, err := database.Select(context.Background(), "select * from no_such_table")
	if err == nil || !strings.Contains(err.Error(), "introspection query failed") {
		t.Errorf("error %v", err)
	}
}
