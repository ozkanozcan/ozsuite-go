package seedgen

import (
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubs are the parts of go.laravel.com that generated seeders use, as they
// are declared in the framework (v0.1.0), plus an events package of the
// application. Type checking against them proves the generated code compiles.
var stubs = map[string]string{
	"go.laravel.com/db": `package db
import ("context"; "database/sql")
type Values map[string]any
type Query struct{}
func Table(name string) *Query { return nil }
func (q *Query) Delete(ctx context.Context) (int64, error) { return 0, nil }
func (q *Query) Insert(ctx context.Context, rows ...Values) error { return nil }
func Connection(ctx context.Context, name string) context.Context { return ctx }
type Dialect int
const Postgres Dialect = 1
type DB struct{}
func (d *DB) Dialect() Dialect { return 0 }
func From(ctx context.Context) *DB { return nil }
func Exec(ctx context.Context, query string, args ...any) (sql.Result, error) { return nil, nil }
`,
	"go.laravel.com/event":   `package event; import "context"; func Dispatch(ctx context.Context, event any) error { return nil }`,
	"go.laravel.com/schema":  `package schema; import "context"; func WithoutForeignKeyConstraints(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }`,
	"example.com/app/events": `package events; type SeedingStarted struct{}; type SeedingDone struct{}`,
}

type fakeImporter struct {
	t      *testing.T
	fset   *token.FileSet
	std    types.Importer
	loaded map[string]*types.Package
}

func (f *fakeImporter) Import(path string) (*types.Package, error) {
	if pkg, ok := f.loaded[path]; ok {
		return pkg, nil
	}
	src, ok := stubs[path]
	if !ok {
		return f.std.Import(path)
	}
	file, err := parser.ParseFile(f.fset, path+".go", src, 0)
	if err != nil {
		return nil, err
	}
	pkg, err := (&types.Config{Importer: f}).Check(path, f.fset, []*ast.File{file}, nil)
	if err != nil {
		return nil, err
	}
	f.loaded[path] = pkg
	return pkg, nil
}

// typeCheck fails the test when source does not compile against the stubs.
func typeCheck(t *testing.T, sources ...string) {
	t.Helper()
	fset := token.NewFileSet()
	imp := &fakeImporter{t: t, fset: fset, std: importer.ForCompiler(fset, "source", nil), loaded: map[string]*types.Package{}}
	var files []*ast.File
	for i, src := range sources {
		file, err := parser.ParseFile(fset, "seeder"+string(rune('a'+i))+".go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, src)
		}
		files = append(files, file)
	}
	conf := types.Config{Importer: imp, Error: func(err error) { t.Errorf("type error: %v", err) }}
	if _, err := conf.Check("seeders", fset, files, nil); err != nil {
		t.Fatalf("the generated code does not compile: %v\n%s", err, strings.Join(sources, "\n----\n"))
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with UPDATE_GOLDEN=1 to create it)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the generated source (UPDATE_GOLDEN=1 refreshes it):\n%s", path, got)
	}
}

func usersTable() Table {
	return Table{
		Name:    "users",
		Columns: []string{"id", "email", "name", "bio", "active", "score", "created_at"},
		Rows: [][]any{
			{int64(1), "admin@example.com", "Admin User", nil, true, 9.5, time.Date(2024, time.February, 29, 15, 30, 0, 0, time.UTC)},
			{int64(2), "o'brien@example.com", "Özkan \"Quote\" \\ \n", "line1\nline2", false, int64(3), time.Date(2024, time.March, 1, 9, 0, 0, 0, time.FixedZone("+03:00", 3*3600))},
		},
	}
}

func mustGenerate(t *testing.T, tbl Table, opts Options) Seeder {
	t.Helper()
	s, err := Generate(tbl, opts)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return s
}

func TestGenerateDefault(t *testing.T) {
	s := mustGenerate(t, usersTable(), Options{})
	if s.Name != "users_table_seeder" || s.Func != "usersTableSeeder" || s.File != "users_table_seeder.go" {
		t.Errorf("seeder = %+v", s)
	}
	if got := s.Entry(); got != `{Name: "users_table_seeder", Run: usersTableSeeder},` {
		t.Errorf("Entry = %s", got)
	}
	golden(t, "users", s.Source)
	typeCheck(t, s.Source)
}

func TestGenerateEveryOption(t *testing.T) {
	tbl := Table{
		Name:    "blog_posts",
		Columns: []string{"id", "title", "cover", "thumb", "ratio"},
		Rows: [][]any{
			{int64(1), "One", []byte{0, 1, 0xfe, 0xff}, []byte{9}, math.Inf(1)},
			{int64(2), "Two", []byte{}, nil, math.NaN()},
			{int64(3), "Three", nil, nil, 0.5},
		},
	}
	s := mustGenerate(t, tbl, Options{
		Package: "seeders", Prefix: "Demo", Suffix: "Backup", Connection: "reporting", ChunkSize: 2,
		Prerun: "example.com/app/events.SeedingStarted", Postrun: "example.com/app/events.SeedingDone",
		SkipFKChecks: true, ResetSequences: true, BlobFormat: BlobBase64,
	})
	if s.Name != "demo_blog_posts_table_backup_seeder" || s.Func != "demoBlogPostsTableBackupSeeder" {
		t.Errorf("seeder = %+v", s)
	}
	golden(t, "options", s.Source)
	typeCheck(t, s.Source)
}

func TestGenerateAllBlobFormatsCompile(t *testing.T) {
	tbl := Table{Name: "files", Columns: []string{"id", "data"}, Rows: [][]any{{1, []byte("abc\x00")}, {2, []byte("x")}}}
	var sources []string
	for _, format := range []BlobFormat{BlobHex, BlobBase64, BlobEscaped} {
		s := mustGenerate(t, tbl, Options{BlobFormat: format, Suffix: string(format)})
		sources = append(sources, s.Source)
	}
	typeCheck(t, sources...) // together, as one package: helper names must not clash
}

func TestSeedersInOnePackageDoNotClash(t *testing.T) {
	a := mustGenerate(t, Table{Name: "a", Columns: []string{"x"}, Rows: [][]any{{[]byte{1}}}}, Options{})
	b := mustGenerate(t, Table{Name: "b", Columns: []string{"x"}, Rows: [][]any{{[]byte{2}}}}, Options{Prerun: "SeedingStarted"})
	typeCheck(t, a.Source, b.Source, "package seeders\ntype SeedingStarted struct{}\n")
}

func TestGenerateEmptyTable(t *testing.T) {
	s := mustGenerate(t, Table{Name: "empty", Columns: []string{"id"}}, Options{})
	if strings.Contains(s.Source, "Insert") || !strings.Contains(s.Source, `db.Table("empty").Delete(ctx)`) {
		t.Errorf("source = %s", s.Source)
	}
	golden(t, "empty", s.Source)
	typeCheck(t, s.Source)
}

func TestRowsAreChunked(t *testing.T) {
	tbl := Table{Name: "n", Columns: []string{"id"}}
	for i := 0; i < 5; i++ {
		tbl.Rows = append(tbl.Rows, []any{i})
	}
	if got := strings.Count(mustGenerate(t, tbl, Options{ChunkSize: 2}).Source, ".Insert(ctx,"); got != 3 {
		t.Errorf("chunks = %d, want 3", got)
	}
	if got := strings.Count(mustGenerate(t, tbl, Options{}).Source, ".Insert(ctx,"); got != 1 {
		t.Errorf("default chunks = %d, want 1", got)
	}

	// 40 columns: at most 30000/40 = 750 rows per insert, whatever the size asks.
	wide := Table{Name: "wide"}
	for c := 0; c < 40; c++ {
		wide.Columns = append(wide.Columns, "c"+string(rune('a'+c%26))+string(rune('a'+c/26)))
	}
	for r := 0; r < 800; r++ {
		wide.Rows = append(wide.Rows, make([]any, 40))
	}
	if got := strings.Count(mustGenerate(t, wide, Options{ChunkSize: 100000}).Source, ".Insert(ctx,"); got != 2 {
		t.Errorf("wide chunks = %d, want 2", got)
	}
}

func TestResetSequencesNeedsAnIDColumn(t *testing.T) {
	s := mustGenerate(t, Table{Name: "tags", Columns: []string{"name"}}, Options{ResetSequences: true})
	if strings.Contains(s.Source, "setval") {
		t.Error("a table without id got a sequence reset")
	}
	if _, err := Generate(Table{Name: "odd-name", Columns: []string{"id"}}, Options{ResetSequences: true}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("odd table name: %v", err)
	}
	// Without the option the same table is fine.
	typeCheck(t, mustGenerate(t, Table{Name: "odd-name", Columns: []string{"id"}}, Options{}).Source)
}

func TestSamePackageForBothEventsReusesTheImport(t *testing.T) {
	s := mustGenerate(t, Table{Name: "t", Columns: []string{"id"}}, Options{
		Prerun: "example.com/app/events.SeedingStarted", Postrun: "example.com/app/events.SeedingDone",
	})
	if strings.Count(s.Source, `"example.com/app/events"`) != 1 {
		t.Errorf("events imported twice:\n%s", s.Source)
	}
	typeCheck(t, s.Source)
}

func TestHostileNamesStayInsideStringLiterals(t *testing.T) {
	tbl := Table{Name: "t\"; panic(1); //", Columns: []string{"x\"}, evil: 1, \"y"}, Rows: [][]any{{"\"); os.Exit(1); (\""}}}
	s := mustGenerate(t, tbl, Options{Connection: "c\"); panic(2); //"})
	typeCheck(t, s.Source)
	if strings.Contains(s.Source, "\n\tpanic") {
		t.Errorf("injected code:\n%s", s.Source)
	}
}

func TestGenerateErrors(t *testing.T) {
	ok := Table{Name: "users", Columns: []string{"id"}, Rows: [][]any{{1}}}
	tests := map[string]struct {
		table Table
		opts  Options
		want  error
	}{
		"empty table name": {Table{Name: "", Columns: []string{"id"}}, Options{}, ErrInvalidName},
		"short row":        {Table{Name: "t", Columns: []string{"a", "b"}, Rows: [][]any{{1}}}, Options{}, ErrRowWidth},
		"unsupported":      {Table{Name: "t", Columns: []string{"a"}, Rows: [][]any{{struct{}{}}}}, Options{}, ErrUnsupportedValue},
		"bad package":      {ok, Options{Package: "My-Pkg"}, ErrInvalidName},
		"bad event":        {ok, Options{Prerun: "not an event"}, ErrInvalidName},
		"bad event path":   {ok, Options{Postrun: ".Type"}, ErrInvalidName},
		"bad blob format":  {ok, Options{BlobFormat: "rot13"}, ErrBlobFormat},
		"bad stub":         {ok, Options{Stub: "package {{package}}\n{{typo}}"}, ErrUnknownPlaceholder},
		"stub not go":      {ok, Options{Stub: "this is not go {{table}}"}, ErrInvalidSource},
	}
	for name, tt := range tests {
		if _, err := Generate(tt.table, tt.opts); !errors.Is(err, tt.want) {
			t.Errorf("%s: error = %v, want %v", name, err, tt.want)
		}
	}
}

func TestCustomStub(t *testing.T) {
	stub := `package {{package}}

{{imports}}

// {{class}} seeds {{table}}{{connection}}.
func {{function}}(ctx context.Context) error {
	// m := map[string]struct{}{{}}
{{prerun_event}}{{insert_statements}}	return nil
}
`
	s := mustGenerate(t, usersTable(), Options{Stub: stub, Connection: "x"})
	if !strings.Contains(s.Source, "// usersTableSeeder seeds usersctx = db.Connection(ctx, \"x\").") {
		t.Errorf("stub not filled:\n%s", s.Source)
	}
	if strings.Contains(s.Source, "Delete") || !strings.Contains(s.Source, "map[string]struct{}{{}}") {
		t.Errorf("stub:\n%s", s.Source)
	}
}
