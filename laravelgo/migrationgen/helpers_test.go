package migrationgen_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen"
)

// seedSchema is a SQLite schema written as the framework writes SQLite
// tables, so that recreating it from the generated migrations gives the same
// catalog.
var seedSchema = []string{
	`create table "users" ("id" integer primary key autoincrement not null, "name" varchar not null, "email" varchar not null, "email_verified_at" datetime, "password" varchar not null, "is_admin" tinyint(1) not null default '0', "balance" numeric not null default '0', "settings" text, "code" varchar default (lower('ABC')), "created_at" datetime, "updated_at" datetime)`,
	`create unique index "users_email_unique" on "users" ("email")`,
	`create table "posts" ("id" integer primary key autoincrement not null, "user_id" integer not null, "title" varchar not null, "slug" varchar not null, "status" varchar check ("status" in ('draft', 'published')) not null default 'draft', "body" text, "views" integer not null default '0', "views_doubled" integer generated always as ("views" * 2) virtual, "rating" float, "score" float not null default '1.5', "published_at" datetime default CURRENT_TIMESTAMP, "deleted_at" datetime, "created_at" datetime, "updated_at" datetime, foreign key("user_id") references "users"("id") on delete cascade)`,
	`create unique index "posts_slug_unique" on "posts" ("slug")`,
	`create index "posts_user_id_published_at_index" on "posts" ("user_id", "published_at")`,
	`create index "posts_title_lookup" on "posts" ("title")`,
	`create index "posts_lower_title" on "posts" (lower("title"))`,
	`create table "tags" ("name" varchar not null, "color" varchar not null default '#ffffff', primary key ("name"))`,
	`create table "post_tag" ("post_id" integer not null, "tag_name" varchar not null, primary key ("post_id", "tag_name"), foreign key("post_id") references "posts"("id") on delete cascade on update cascade, foreign key("tag_name") references "tags"("name"))`,
	`create view "published_posts" as select "id", "title" from "posts" where "status" = 'published'`,
}

// newApp starts an application on a fresh in-memory SQLite database.
func newApp(t *testing.T, migrations []db.Migration, configure ...func(*migrationgen.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{migrationgen.New(configure...)},
		Migrations: migrations,
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
}

// seeded is an application whose database holds seedSchema.
func seeded(t *testing.T) *laraveltest.Client {
	t.Helper()

	client := newApp(t, nil)
	exec(t, client, seedSchema...)

	return client
}

func exec(t *testing.T, client *laraveltest.Client, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		if _, err := db.Unprepared(client.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// generate runs migrate:generate into a new directory and returns the files
// it wrote, by name.
func generate(t *testing.T, client *laraveltest.Client, extra ...string) map[string]string {
	t.Helper()

	dir := t.TempDir()
	args := append([]string{"migrate:generate", "--path", dir, "--date", "2026-12-02 10:00:00", "--skip-log"}, extra...)
	client.CommandArgs(args).AssertSuccessful()

	return readDir(t, dir)
}

func readDir(t *testing.T, dir string) map[string]string {
	t.Helper()

	files := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return files
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(data)
	}

	return files
}

// assertSnapshot compares generated files with a snapshot directory. With
// UPDATE_SNAPSHOTS set it rewrites the directory first.
func assertSnapshot(t *testing.T, generated map[string]string, snapshot string, update bool) {
	t.Helper()

	if update && os.Getenv("UPDATE_SNAPSHOTS") != "" {
		_ = os.RemoveAll(snapshot)
		if err := os.MkdirAll(snapshot, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, contents := range generated {
			if err := os.WriteFile(filepath.Join(snapshot, name), []byte(contents), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	expected := readDir(t, snapshot)
	if len(expected) == 0 {
		t.Fatalf("%s is empty", snapshot)
	}
	if got, want := names(generated), names(expected); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("files differ from %s:\n got %v\nwant %v", snapshot, got, want)
	}
	for name, contents := range generated {
		if contents != expected[name] {
			t.Errorf("%s differs from %s:\n%s", name, snapshot, contents)
		}
	}
}

func names(files map[string]string) []string {
	out := make([]string, 0, len(files))
	for name := range files {
		out = append(out, name)
	}
	sort.Strings(out)

	return out
}
