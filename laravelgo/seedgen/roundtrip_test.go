package seedgen_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// roundTripTest runs inside the generated module. It builds an application
// whose only seeders are the generated ones, runs them on an empty SQLite
// database and writes what the tables hold to the file in ROUNDTRIP_OUT.
const roundTripTest = `package seeders

import (
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestRoundTrip(t *testing.T) {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "2026_01_01_000000_create_tables", Run: createTables}},
		Seeders:    All,
		Env:        config.NewEnv(vars),
	}, laraveltest.RefreshDatabase, laraveltest.Env(vars))

	client.Seed()
	got, err := dumpTables(client.Context(), "users", "posts", "files")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("ROUNDTRIP_OUT"), []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
}
`

func TestGeneratedSeedersCompileAndRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module with the Laravel Go framework")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not available")
	}

	// 1. Generate the seeders from the source database into a new module.
	app := newApp(t, true, nil)
	moduleDir := app.base
	// Every option that changes the code is on, so that it is compiled too.
	events := strings.TrimSuffix(strings.Repeat("%s,", len(roundTripTables)), ",")
	app.Command("iseed " + strings.Join(roundTripTables, ",") +
		" --skip-fk-checks --reset-sequences --chunksize=2 --blob-format=base64" +
		" --prerun=" + fmt.Sprintf(events, "SeedStarted", "SeedStarted", "SeedStarted") +
		" --postrun=" + fmt.Sprintf(events, "SeedDone", "SeedDone", "SeedDone")).AssertSuccessful()

	// 2. Make the directory a module that has the framework and the helpers.
	adapterMod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	var modLines []string
	for _, line := range strings.Split(string(adapterMod), "\n") {
		switch {
		case strings.HasPrefix(line, "module "):
			line = "module roundtrip"
		case strings.Contains(line, "ozkanozcan/ozsuite-go/seedgen"):
			continue
		}
		modLines = append(modLines, line)
	}
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	dump, err := os.ReadFile("dump_test.go")
	if err != nil {
		t.Fatal(err)
	}
	seedersDir := filepath.Join(moduleDir, "database", "seeders")
	files := map[string]string{
		filepath.Join(moduleDir, "go.mod"):             strings.Join(modLines, "\n"),
		filepath.Join(moduleDir, "go.sum"):             string(sum),
		filepath.Join(seedersDir, "dump_test.go"):      strings.Replace(string(dump), "package seedgen_test", "package seeders", 1),
		filepath.Join(seedersDir, "roundtrip_test.go"): roundTripTest,
		filepath.Join(seedersDir, "events.go"):         "package seeders\n\ntype SeedStarted struct{}\n\ntype SeedDone struct{}\n",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 3. Compile, vet and run the generated module, offline.
	out := filepath.Join(t.TempDir(), "actual.txt")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	for _, args := range [][]string{{"vet", "./..."}, {"test", "-count=1", "./..."}} {
		cmd := exec.CommandContext(ctx, goTool, args...)
		cmd.Dir = moduleDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off", "ROUNDTRIP_OUT="+out)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s in the generated module: %v\n%s\n\nseeders.go:\n%s", strings.Join(args, " "), err, output, app.read(t, "database", "seeders", "seeders.go"))
		}
	}

	// 4. The seeded database holds what the source database held.
	want, err := dumpTables(app.Context(), roundTripTables...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("the seeded tables differ from the source tables\n--- source\n%s\n--- seeded\n%s", want, got)
	}
	if strings.Count(want, "\n") < 12 {
		t.Errorf("the comparison is too small to mean anything:\n%s", want)
	}
}
