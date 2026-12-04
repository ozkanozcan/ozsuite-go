package fastexcel_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

func tmp(t *testing.T, name string) string {
	t.Helper()

	return filepath.Join(t.TempDir(), name)
}

func export(t *testing.T, x *fastexcel.FastExcel, name string, sheets ...fastexcel.Sheet) string {
	t.Helper()
	path, err := x.ExportFile(tmp(t, name), sheets...)
	if err != nil {
		t.Fatalf("export %s: %v", name, err)
	}

	return path
}

func importRows(t *testing.T, x *fastexcel.FastExcel, path string) []fastexcel.Row {
	t.Helper()
	rows, err := x.ImportFile(path)
	if err != nil {
		t.Fatalf("import %s: %v", path, err)
	}

	return rows
}

// maps converts rows to []map[string]any for compact comparisons.
func maps(rows []fastexcel.Row) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		out[i] = r.Map()
	}

	return out
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := tmp(t, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return p
}

type user struct {
	ID    int    `excel:"id"`
	Name  string `json:"name"`
	Email string
	Skip  string `excel:"-"`
	note  string
}

var sample = []map[string]any{
	{"col1": "row1 col1", "col2": "row1 col2"},
	{"col1": "row2 col1", "col2": ""},
	{"col1": "row3 col1", "col2": "row3 col2"},
}
