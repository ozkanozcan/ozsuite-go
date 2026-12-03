package migrationgen_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

func TestAddToRegistryStartsANewFile(t *testing.T) {
	out, err := m.AddToRegistry(nil, "migrations", []m.RegistryEntry{{Name: "2026_12_02_000000_create_users_table", Function: "createUsersTable"}})
	if err != nil {
		t.Fatal(err)
	}
	want := `// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_02_000000_create_users_table", Run: createUsersTable},
}
`
	if string(out) != want {
		t.Errorf("got:\n%s", out)
	}
}

func TestAddToRegistryAppendsAndIsIdempotent(t *testing.T) {
	existing := []byte(`package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "2026_01_01_000000_create_posts_table", Run: createPostsTable},
	{Name: "2026_01_02_000000_hand_written", Run: handWritten, NoTransaction: true},
}
`)
	entries := []m.RegistryEntry{
		{Name: "2026_12_02_000000_create_users_table", Function: "createUsersTable"},
		{Name: "2026_01_02_000000_hand_written", Function: "other"},
	}
	out, err := m.AddToRegistry(existing, "migrations", entries)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, `Run: handWritten, NoTransaction: true},`) || strings.Count(text, "hand_written") != 1 {
		t.Errorf("the existing entries changed:\n%s", text)
	}
	if !strings.Contains(text, `{Name: "2026_12_02_000000_create_users_table", Run: createUsersTable},`) {
		t.Errorf("not appended:\n%s", text)
	}
	again, err := m.AddToRegistry(out, "migrations", entries)
	if err != nil || string(again) != text {
		t.Errorf("not idempotent: %v\n%s", err, again)
	}
}

func TestAddToRegistryHandlesAListOnOneLineAndErrors(t *testing.T) {
	out, err := m.AddToRegistry([]byte("package migrations\n\nimport \"go.laravel.com/db\"\n\nvar All = []db.Migration{}\n"), "migrations",
		[]m.RegistryEntry{{Name: "a", Function: "a"}})
	if err != nil || !strings.Contains(string(out), `{Name: "a", Run: a},`) {
		t.Errorf("%v\n%s", err, out)
	}
	if _, err := m.AddToRegistry([]byte("package migrations\n"), "migrations", nil); !errors.Is(err, m.ErrRegistry) {
		t.Errorf("no All list: %v", err)
	}
	if _, err := m.AddToRegistry([]byte("not go"), "migrations", nil); !errors.Is(err, m.ErrRegistry) {
		t.Errorf("not Go: %v", err)
	}
}

func writeFile(t *testing.T, dir, name, text string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInspectPackageReadsNamesAndSkipsReplacedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "migrations.go", "package mig\n\nvar All = 1\n")
	writeFile(t, dir, "a.go", "package mig\n\nfunc createUsersTable() {}\n\ntype helper struct{}\n\nconst limit = 1\n\nfunc (helper) method() {}\n")
	writeFile(t, dir, "b.go", "package mig\n\nfunc replaced() {}\n")
	writeFile(t, dir, "a_test.go", "package mig\n\nfunc fromTest() {}\n")
	writeFile(t, dir, "broken.go", "this is not go")
	writeFile(t, dir, "notes.txt", "func ignored() {}")

	info, err := m.InspectPackage(dir, []string{"b.go"})
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "mig" {
		t.Errorf("package %q", info.Name)
	}
	want := []string{"All", "createUsersTable", "helper", "limit"}
	if !reflect.DeepEqual(info.Names, want) {
		t.Errorf("names %v want %v", info.Names, want)
	}

	if info, err := m.InspectPackage(filepath.Join(dir, "missing"), nil); err != nil || info.Name != m.DefaultPackage || info.Names != nil {
		t.Errorf("missing directory: %+v %v", info, err)
	}
}

func TestGenerateInAvoidsNamesTheDirectoryDeclares(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "migrations.go", "package schema\n\nimport \"go.laravel.com/db\"\n\nvar All = []db.Migration{}\n")
	writeFile(t, dir, "helpers.go", "package schema\n\nfunc createTeamsTable() {}\n")

	g, err := m.NewGenerator(options()).GenerateIn(schemaFixture(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if g.Package != "schema" || g.Files[0].Function != "createTeamsTable2" || !strings.HasPrefix(g.Files[0].Contents, "package schema\n") {
		t.Errorf("package %q, function %q", g.Package, g.Files[0].Function)
	}

	// Writing twice replaces the files and lists them once. The second run's
	// functions keep their names, because the files they replace are skipped.
	if _, err := m.WriteFiles(dir, g); err != nil {
		t.Fatal(err)
	}
	again, err := m.NewGenerator(options()).GenerateIn(schemaFixture(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Files[0].Function != "createTeamsTable2" {
		t.Errorf("function %q", again.Files[0].Function)
	}
	if _, err := m.WriteFiles(dir, again); err != nil {
		t.Fatal(err)
	}
	registry, err := os.ReadFile(filepath.Join(dir, "migrations.go"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(registry), "create_teams_table"); n != 1 {
		t.Errorf("%d entries for the teams table:\n%s", n, registry)
	}
}

func TestWriteFilesCreatesTheDirectoryAndTheList(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database", "migrations")
	g := mustGenerate(t, options(), schemaFixture())
	written, err := m.WriteFiles(dir, g)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != len(g.Files) {
		t.Errorf("%d written for %d files", len(written), len(g.Files))
	}
	registry, err := os.ReadFile(filepath.Join(dir, m.RegistryFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range g.Entries() {
		if !strings.Contains(string(registry), `Name: "`+entry.Name+`", Run: `+entry.Function) {
			t.Errorf("%s is not listed:\n%s", entry.Name, registry)
		}
	}
	data, err := os.ReadFile(written[0])
	if err != nil || string(data) != g.Files[0].Contents {
		t.Errorf("the first file: %v", err)
	}
}

func TestWriteFilesWritesNothingWithoutFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "migrations")
	written, err := m.WriteFiles(dir, &m.Generation{})
	if err != nil || len(written) != 0 {
		t.Errorf("%v %v", written, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the directory exists: %v", err)
	}
}
