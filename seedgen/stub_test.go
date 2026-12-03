package seedgen

import (
	"errors"
	"testing"
)

func TestFillReplacesOnlyPlaceholders(t *testing.T) {
	values := map[string]string{"table": "users", "function": "f"}
	got, err := fill("{{table}} {{ function }} {{}} {{Not}} m := map[string]struct{}{{}} {{1}}", values)
	if err != nil {
		t.Fatal(err)
	}
	want := "users f {{}} {{Not}} m := map[string]struct{}{{}} {{1}}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFillDoesNotExpandInsideValues(t *testing.T) {
	got, err := fill("{{table}}|{{function}}", map[string]string{"table": "{{function}}", "function": "f"})
	if err != nil || got != "{{function}}|f" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestFillRejectsUnknownPlaceholders(t *testing.T) {
	if _, err := fill("{{tabel}}", map[string]string{"table": "t"}); !errors.Is(err, ErrUnknownPlaceholder) {
		t.Errorf("error = %v", err)
	}
	if got, err := fill("open {{table", nil); err != nil || got != "open {{table" {
		t.Errorf("unterminated: %q, %v", got, err)
	}
}

func TestEveryPlaceholderIsKnown(t *testing.T) {
	// Generate fills each name in Placeholders; a stub using all of them works.
	stub := "package {{package}}\n{{imports}}\n"
	for _, name := range Placeholders {
		if name != "package" && name != "imports" {
			stub += "/*\n{{" + name + "}}\n*/\n"
		}
	}
	if _, err := Generate(Table{Name: "t", Columns: []string{"id"}}, Options{Stub: stub}); err != nil {
		t.Fatal(err)
	}
}
