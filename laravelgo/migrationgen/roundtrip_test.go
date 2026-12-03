package migrationgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	core "github.com/ozkanozcan/ozsuite-go/migrationgen"

	sqlitemigrations "github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen/snapshots/sqlite"
	squashedmigrations "github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen/snapshots/squashed"
)

const (
	snapshot       = "snapshots/sqlite"
	squashSnapshot = "snapshots/squashed"
)

func TestItGeneratesTheSnapshotFromAnExistingDatabase(t *testing.T) {
	assertSnapshot(t, generate(t, seeded(t)), snapshot, true)
}

func TestItSquashesEverythingIntoOneGuardedMigration(t *testing.T) {
	assertSnapshot(t, generate(t, seeded(t), "--squash", "--with-has-table"), squashSnapshot, true)
}

// The generated migrations are compiled into this test (they are the
// snapshots packages), run on a fresh database, and the database generates
// the same migrations again.
func TestTheGeneratedMigrationsRecreateTheSameSchema(t *testing.T) {
	client := newApp(t, sqlitemigrations.All)
	client.Command("migrate").AssertSuccessful()

	assertSnapshot(t, generate(t, client), snapshot, false)
}

func TestTheSquashedMigrationRecreatesTheSameSchema(t *testing.T) {
	client := newApp(t, squashedmigrations.All)
	client.Command("migrate").AssertSuccessful()

	assertSnapshot(t, generate(t, client), snapshot, false)
}

func TestTheGeneratedFilesAreRegisteredInTheMigrationsList(t *testing.T) {
	files := generate(t, seeded(t))
	registry := files["migrations.go"]
	for name := range files {
		if name == "migrations.go" {
			continue
		}
		if !strings.Contains(registry, `Name: "`+strings.TrimSuffix(name, ".go")+`"`) {
			t.Errorf("migrations.go does not list %s:\n%s", name, registry)
		}
	}
	if len(sqlitemigrations.All) != len(files)-1 {
		t.Errorf("the snapshot lists %d migrations for %d files", len(sqlitemigrations.All), len(files)-1)
	}
}

// The MySQL and PostgreSQL migrations of the core module's catalog-row tests
// are compiled here, in snapshots/mysql and snapshots/postgres, so the
// compiler checks that the generated code builds against the framework (and
// the statements tests run them on a recording connection). This test checks
// that the compiled copies are the ones the core module generates, and that
// each one is listed in migrations.go. Set UPDATE_SNAPSHOTS to copy them
// again.
func TestTheCompiledCatalogSnapshotsAreTheCoreModulesGoldenFiles(t *testing.T) {
	function := regexp.MustCompile(`func (\w+)\(ctx context\.Context\) error`)
	for _, name := range []string{"mysql", "postgres"} {
		golden := filepath.Join("..", "..", "migrationgen", "testdata", name)
		entries, err := os.ReadDir(golden)
		if err != nil {
			t.Skipf("the core module's testdata is not next to this module: %v", err)
		}
		var listed []core.RegistryEntry
		for _, entry := range entries {
			want, err := os.ReadFile(filepath.Join(golden, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join("snapshots", name, entry.Name())
			if os.Getenv("UPDATE_SNAPSHOTS") != "" {
				if err := os.WriteFile(target, want, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(target)
			if err != nil {
				t.Errorf("%s: %v", target, err)
				continue
			}
			if string(got) != string(want) {
				t.Errorf("%s differs from the core module's %s", target, entry.Name())
			}
			listed = append(listed, core.RegistryEntry{
				Name:     strings.TrimSuffix(entry.Name(), ".go"),
				Function: function.FindStringSubmatch(string(want))[1],
			})
		}

		registry := filepath.Join("snapshots", name, "migrations.go")
		if os.Getenv("UPDATE_SNAPSHOTS") != "" {
			source, err := core.AddToRegistry(nil, "migrations", listed)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(registry, source, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		source, err := os.ReadFile(registry)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range listed {
			if !strings.Contains(string(source), `Name: "`+entry.Name+`", Run: `+entry.Function+`}`) {
				t.Errorf("snapshots/%s/migrations.go does not list %s", name, entry.Name)
			}
		}
		if compiled, err := os.ReadDir(filepath.Join("snapshots", name)); err != nil || len(compiled) != len(entries)+1 {
			t.Errorf("snapshots/%s has %d files for %d golden files (and migrations.go): %v", name, len(compiled), len(entries), err)
		}
	}
}
