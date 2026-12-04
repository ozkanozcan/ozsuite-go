package fastexcel_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

func TestRoundTripAllFormats(t *testing.T) {
	for _, name := range []string{"out.xlsx", "out.csv", "out.ods"} {
		t.Run(name, func(t *testing.T) {
			path := export(t, fastexcel.New(), name, fastexcel.NewSheet("", sample))
			got := importRows(t, fastexcel.New(), path)
			want := []map[string]any{
				{"col1": "row1 col1", "col2": "row1 col2"},
				{"col1": "row2 col1", "col2": ""},
				{"col1": "row3 col1", "col2": "row3 col2"},
			}
			equal(t, maps(got), want)
			equal(t, got[0].Keys, []string{"col1", "col2"})
		})
	}
}

func TestExportStructsAndTags(t *testing.T) {
	users := []user{{ID: 1, Name: "Ada", Email: "ada@x.io", Skip: "no"}, {ID: 2, Name: "Alan", Email: "alan@x.io"}}
	path := export(t, fastexcel.New(), "u.xlsx", fastexcel.NewSheet("Users", users))
	rows := importRows(t, fastexcel.New(), path)
	equal(t, rows[0].Keys, []string{"id", "name", "Email"})
	if n, err := rows[1].Int("id"); err != nil || n != 2 {
		t.Fatalf("id = %d, %v", n, err)
	}
	if rows[1].String("name") != "Alan" {
		t.Fatalf("name = %q", rows[1].String("name"))
	}
	// pointers and a nil pointer
	var nilUser *user
	r, err := fastexcel.ToRow(nilUser)
	if err != nil || r.Len() != 0 {
		t.Fatalf("nil pointer: %v %v", r, err)
	}
	r, _ = fastexcel.ToRow(&users[0])
	equal(t, r.Keys, []string{"id", "name", "Email"})
}

type base struct{ ID int }
type withEmbed struct {
	base
	Label string
	When  time.Time
}

type convertible struct{ n int }

func (c convertible) ExcelRow() fastexcel.Row { return fastexcel.NewRow("n", c.n, "double", c.n*2) }

func TestToRowShapes(t *testing.T) {
	r, _ := fastexcel.ToRow(withEmbed{base: base{7}, Label: "x"})
	equal(t, r.Keys, []string{"ID", "Label", "When"})
	r, _ = fastexcel.ToRow(map[string]int{"b": 2, "a": 1})
	equal(t, r.Keys, []string{"a", "b"})
	equal(t, r.Values, []any{1, 2})
	r, _ = fastexcel.ToRow([]string{"x", "y"})
	equal(t, r.Values, []any{"x", "y"})
	if r.Keys != nil {
		t.Fatal("slice rows are positional")
	}
	r, _ = fastexcel.ToRow(convertible{3})
	equal(t, r.Keys, []string{"n", "double"})
	if _, err := fastexcel.ToRow(42); !errors.Is(err, fastexcel.ErrUnsupportedData) {
		t.Fatalf("got %v", err)
	}
}

func TestDatesAndTypes(t *testing.T) {
	when := time.Date(2018, 7, 2, 0, 0, 0, 0, time.UTC)
	stamp := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	rows := []fastexcel.Row{fastexcel.NewRow("d", when, "dt", stamp, "n", 12, "f", 1.5, "b", true, "z", nil, "u", uint8(3))}
	path := export(t, fastexcel.New(), "t.xlsx", fastexcel.NewSheet("", rows))
	got := importRows(t, fastexcel.New(), path)[0]
	if got.String("d") != "2018-07-02" || got.String("dt") != "2020-01-02 03:04:05" {
		t.Fatalf("dates: %q %q", got.String("d"), got.String("dt"))
	}
	if n, _ := got.Int("n"); n != 12 {
		t.Fatal("int")
	}
	if f, _ := got.Float("f"); f != 1.5 {
		t.Fatal("float")
	}
	if !got.Bool("b") || got.String("z") != "" {
		t.Fatal("bool or nil")
	}

	// the same through csv and ods
	for _, name := range []string{"t.csv", "t.ods"} {
		g := importRows(t, fastexcel.New(), export(t, fastexcel.New(), name, fastexcel.NewSheet("", rows)))[0]
		if g.String("dt") != "2020-01-02 03:04:05" {
			t.Fatalf("%s dt = %q", name, g.String("dt"))
		}
		if n, _ := g.Int("n"); n != 12 {
			t.Fatalf("%s n", name)
		}
	}
}

func TestMultiSheet(t *testing.T) {
	sheets := []fastexcel.Sheet{
		fastexcel.NewSheet("People", []map[string]any{{"name": "Ada"}}),
		fastexcel.NewSheet("Cities", []map[string]any{{"city": "Paris"}, {"city": "Rome"}}),
		fastexcel.NewSheet("", []map[string]any{{"x": 1}}),
	}
	for _, name := range []string{"m.xlsx", "m.ods"} {
		t.Run(name, func(t *testing.T) {
			path := export(t, fastexcel.New(), name, sheets...)
			all, err := fastexcel.New().ImportSheetsFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 3 || all[0].Name != "People" || all[1].Name != "Cities" || all[2].Name != "Sheet3" {
				t.Fatalf("sheets: %+v", all)
			}
			equal(t, maps(all[1].Rows), []map[string]any{{"city": "Paris"}, {"city": "Rome"}})

			second := importRows(t, fastexcel.New().Sheet(2), path)
			if len(second) != 2 {
				t.Fatalf("sheet 2: %v", second)
			}
			byName := importRows(t, fastexcel.New().SheetName("People"), path)
			equal(t, maps(byName), []map[string]any{{"name": "Ada"}})

			_, err = fastexcel.New().SheetName("Nope").ImportFile(path)
			if !errors.Is(err, fastexcel.ErrSheetNotFound) {
				t.Fatalf("got %v", err)
			}
			_, err = fastexcel.New().Sheet(9).ImportFile(path)
			if !errors.Is(err, fastexcel.ErrSheetNotFound) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestCSVRejectsMultipleSheets(t *testing.T) {
	_, err := fastexcel.New().ExportFile(tmp(t, "m.csv"), fastexcel.NewSheet("a", sample), fastexcel.NewSheet("b", sample))
	if !errors.Is(err, fastexcel.ErrMultipleSheets) {
		t.Fatalf("got %v", err)
	}
}

func TestEmptySheetsAreValid(t *testing.T) {
	for _, name := range []string{"e.xlsx", "e.ods", "e.csv"} {
		path := export(t, fastexcel.New(), name, fastexcel.NewSheet("", []map[string]any{}))
		if rows := importRows(t, fastexcel.New(), path); len(rows) != 0 {
			t.Fatalf("%s: %v", name, rows)
		}
	}
	// no sheets at all, and a workbook with an empty second sheet
	path := export(t, fastexcel.New(), "none.xlsx")
	if rows := importRows(t, fastexcel.New(), path); len(rows) != 0 {
		t.Fatal("no sheets")
	}
	path = export(t, fastexcel.New(), "two.xlsx", fastexcel.NewSheet("a", sample), fastexcel.NewSheet("b", nil))
	all, err := fastexcel.New().ImportSheetsFile(path)
	if err != nil || len(all) != 2 || len(all[1].Rows) != 0 {
		t.Fatalf("%v %+v", err, all)
	}
}

func TestExportToWriterAndImportFromReader(t *testing.T) {
	for _, format := range []fastexcel.Format{fastexcel.FormatXLSX, fastexcel.FormatCSV, fastexcel.FormatODS} {
		var buf bytes.Buffer
		if err := fastexcel.New().Export(&buf, format, fastexcel.NewSheet("", sample)); err != nil {
			t.Fatalf("%v: %v", format, err)
		}
		data := buf.Bytes()
		rows, err := fastexcel.New().Import(bytes.NewReader(data), format)
		if err != nil || len(rows) != 3 {
			t.Fatalf("%v: %v %v", format, rows, err)
		}
		// sniffing without a declared format
		rows, err = fastexcel.New().Import(bytes.NewReader(data), fastexcel.FormatUnknown)
		if err != nil || len(rows) != 3 {
			t.Fatalf("sniff %v: %v %v", format, rows, err)
		}
	}
	if err := fastexcel.New().Export(&bytes.Buffer{}, fastexcel.FormatUnknown); !errors.Is(err, fastexcel.ErrUnknownFormat) {
		t.Fatalf("got %v", err)
	}
}

func TestSniffingFilesWithoutExtension(t *testing.T) {
	for _, name := range []string{"x.xlsx", "x.ods", "x.csv"} {
		src := export(t, fastexcel.New(), name, fastexcel.NewSheet("", sample))
		data, err := readAll(src)
		if err != nil {
			t.Fatal(err)
		}
		bare := writeFile(t, "phpA1B2C3", string(data))
		if rows := importRows(t, fastexcel.New(), bare); len(rows) != 3 {
			t.Fatalf("%s sniffed to %d rows", name, len(rows))
		}
	}
}

func TestFormatHelpers(t *testing.T) {
	cases := map[string]fastexcel.Format{"a.CSV": fastexcel.FormatCSV, "a.ods": fastexcel.FormatODS, "a.xlsx": fastexcel.FormatXLSX, "a.txt": fastexcel.FormatUnknown}
	for name, want := range cases {
		if got := fastexcel.FormatFromName(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if fastexcel.FormatXLSX.String() != "xlsx" || !strings.Contains(fastexcel.FormatCSV.ContentType(), "text/csv") ||
		fastexcel.FormatUnknown.ContentType() != "application/octet-stream" || fastexcel.FormatODS.String() != "ods" {
		t.Error("format strings")
	}
	// an unknown suffix exports as xlsx, like the PHP package
	p := export(t, fastexcel.New(), "report.dat", fastexcel.NewSheet("", sample))
	if rows, err := fastexcel.New().Import(mustOpen(t, p), fastexcel.FormatXLSX); err != nil || len(rows) != 3 {
		t.Fatalf("%v %v", rows, err)
	}
}
