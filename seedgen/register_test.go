package seedgen

import (
	"errors"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func seeder(name, fn string) Seeder { return Seeder{Name: name, Func: fn} }

func mustParse(t *testing.T, src []byte) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "seeders.go", src, parser.ParseComments); err != nil {
		t.Fatalf("result is not Go: %v\n%s", err, src)
	}
}

func TestNewSeedersFileHoldsTheMarkers(t *testing.T) {
	src := NewSeedersFile("")
	mustParse(t, []byte(src))
	out, err := AddSeeder([]byte(src), seeder("users_table_seeder", "usersTableSeeder"))
	if err != nil {
		t.Fatal(err)
	}
	want := "var All = []laravel.Seeder{\n\t// iseed_start\n\t{Name: \"users_table_seeder\", Run: usersTableSeeder},\n\t// iseed_end\n}"
	if !strings.Contains(string(out), want) {
		t.Errorf("out:\n%s", out)
	}
}

func TestAddSeederInsideTheSectionKeepsTheRest(t *testing.T) {
	src := `package seeders

import laravel "go.laravel.com"

var All = []laravel.Seeder{
	{Name: "roles", Run: roles},
	// iseed_start
	{Name: "a_table_seeder", Run: aTableSeeder},
	// iseed_end
	{Name: "posts", Run: posts},
}
`
	out, err := AddSeeder([]byte(src), seeder("b_table_seeder", "bTableSeeder"))
	if err != nil {
		t.Fatal(err)
	}
	mustParse(t, out)
	want := `	{Name: "roles", Run: roles},
	// iseed_start
	{Name: "a_table_seeder", Run: aTableSeeder},
	{Name: "b_table_seeder", Run: bTableSeeder},
	// iseed_end
	{Name: "posts", Run: posts},
`
	if !strings.Contains(string(out), want) {
		t.Errorf("out:\n%s", out)
	}
}

func TestAddSeederWithoutMarkersAppends(t *testing.T) {
	for name, list := range map[string]string{
		"empty":       "[]laravel.Seeder{}",
		"one line":    `[]laravel.Seeder{{Name: "x", Run: x}}`,
		"multi line":  "[]laravel.Seeder{\n\t{Name: \"x\", Run: x},\n}",
		"no trailing": "[]laravel.Seeder{\n\t{Name: \"x\", Run: x}}",
	} {
		src := "package seeders\n\nimport laravel \"go.laravel.com\"\n\nvar All = " + list + "\n"
		out, err := AddSeeder([]byte(src), seeder("a_table_seeder", "aTableSeeder"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		mustParse(t, out)
		text := string(out)
		if !strings.Contains(text, `{Name: "a_table_seeder", Run: aTableSeeder},`) {
			t.Errorf("%s: out:\n%s", name, text)
		}
		if name != "empty" && strings.Index(text, `"x"`) > strings.Index(text, "a_table_seeder") {
			t.Errorf("%s: the new entry is not last:\n%s", name, text)
		}
	}
}

func TestAddSeederIsIdempotent(t *testing.T) {
	first, err := AddSeeder([]byte(NewSeedersFile("seeders")), seeder("u_table_seeder", "uTableSeeder"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := AddSeeder(first, seeder("u_table_seeder", "uTableSeeder"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("second run changed the file:\n%s", second)
	}
}

func TestAddSeederErrors(t *testing.T) {
	if _, err := AddSeeder([]byte("package seeders\nvar Other = 1\n"), seeder("a", "a")); !errors.Is(err, ErrNoSeederList) {
		t.Errorf("no list: %v", err)
	}
	if _, err := AddSeeder([]byte("package seeders\nvar All = "), seeder("a", "a")); !errors.Is(err, ErrInvalidSource) {
		t.Errorf("not Go: %v", err)
	}
}

func TestMarkersOutsideTheListAreIgnored(t *testing.T) {
	src := "package seeders\n\n// iseed_start\n// iseed_end\n\nvar All = []string{}\n"
	out, err := AddSeeder([]byte(src), seeder("a_table_seeder", "aTableSeeder"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "var All = []string{\n\t{Name: \"a_table_seeder\", Run: aTableSeeder},\n}") {
		t.Errorf("out:\n%s", out)
	}
}

func TestCleanSection(t *testing.T) {
	src := `package seeders

var All = []laravel.Seeder{
	{Name: "keep", Run: keep},
	// iseed_start
	{Name: "a", Run: a},
	{Name: "b", Run: b},
	// iseed_end
	{Name: "also", Run: also},
}
`
	out, err := CleanSection([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := `	{Name: "keep", Run: keep},
	// iseed_start
	// iseed_end
	{Name: "also", Run: also},
`
	if !strings.Contains(string(out), want) {
		t.Errorf("out:\n%s", out)
	}
	again, _ := CleanSection(out)
	if string(again) != string(out) {
		t.Errorf("cleaning twice changed the file:\n%s", again)
	}

	plain := "package seeders\n\nvar All = []laravel.Seeder{\n\t{Name: \"x\", Run: x},\n}\n"
	if kept, err := CleanSection([]byte(plain)); err != nil || string(kept) != plain {
		t.Errorf("a list without markers changed: %v\n%s", err, kept)
	}
}
