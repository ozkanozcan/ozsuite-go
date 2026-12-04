package fastexcel_test

import (
	"errors"
	"iter"
	"slices"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

// grid exports a positional grid to xlsx, row 1 being the first slice.
func grid(t *testing.T, name string, rows ...[]any) string {
	t.Helper()
	list := make([]fastexcel.Row, len(rows))
	for i, r := range rows {
		list[i] = fastexcel.ListRow(r...)
	}

	return export(t, fastexcel.New().WithoutHeaders(), name, fastexcel.NewSheet("", list))
}

func TestWithoutHeadersImport(t *testing.T) {
	p := grid(t, "g.xlsx", []any{"a", "b"}, []any{"1", "2"})
	rows := importRows(t, fastexcel.New().WithoutHeaders(), p)
	if len(rows) != 2 || rows[0].Keys != nil {
		t.Fatalf("%v", rows)
	}
	equal(t, rows[1].Values, []any{"1", "2"})
	equal(t, rows[1].Map(), map[string]any{"A": "1", "B": "2"})
}

func TestStartRowHeaderRowAndLimitRows(t *testing.T) {
	var data [][]any
	data = append(data, []any{"id", "name"})
	for i := 1; i <= 9; i++ {
		data = append(data, []any{i, "n" + string(rune('0'+i))})
	}
	p := grid(t, "g.xlsx", data...)

	// StartRow alone takes the header from that row
	rows := importRows(t, fastexcel.New().StartRow(3), p)
	equal(t, rows[0].Keys, []string{"2", "n2"})
	if len(rows) != 7 {
		t.Fatalf("rows = %d", len(rows))
	}

	// HeaderRow keeps the real header while data starts further down
	rows = importRows(t, fastexcel.New().HeaderRow(1).StartRow(6).LimitRows(2), p)
	equal(t, maps(rows), []map[string]any{{"id": "5", "name": "n5"}, {"id": "6", "name": "n6"}})

	// the header row is never data, even when StartRow points above it
	rows = importRows(t, fastexcel.New().HeaderRow(4).StartRow(1).LimitRows(1), p)
	equal(t, maps(rows), []map[string]any{{"3": "4", "n3": "n4"}})

	// clearing HeaderRow goes back to StartRow
	rows = importRows(t, fastexcel.New().HeaderRow(4).HeaderRow(0).LimitRows(1), p)
	equal(t, rows[0].Keys, []string{"id", "name"})

	rows = importRows(t, fastexcel.New().WithoutHeaders().StartRow(9), p)
	if len(rows) != 2 {
		t.Fatalf("without headers from 9: %d", len(rows))
	}
}

func TestLimitAndOnlyColumns(t *testing.T) {
	p := grid(t, "g.xlsx", []any{"a", "b", "c", "d"}, []any{"1", "2", "3", "4"})
	equal(t, maps(importRows(t, fastexcel.New().LimitColumns(2), p)), []map[string]any{{"a": "1", "b": "2"}})
	equal(t, maps(importRows(t, fastexcel.New().LimitColumns("B"), p)), []map[string]any{{"a": "1", "b": "2"}})
	equal(t, maps(importRows(t, fastexcel.New().LimitColumns(40), p)), []map[string]any{{"a": "1", "b": "2", "c": "3", "d": "4"}})
	equal(t, maps(importRows(t, fastexcel.New().OnlyColumns("D", 2), p)), []map[string]any{{"d": "4", "b": "2"}})
	equal(t, importRows(t, fastexcel.New().OnlyColumns("D", 2), p)[0].Keys, []string{"d", "b"})

	// last call wins
	equal(t, maps(importRows(t, fastexcel.New().OnlyColumns("A").LimitColumns(2), p)), []map[string]any{{"a": "1", "b": "2"}})
	equal(t, maps(importRows(t, fastexcel.New().LimitColumns(2).OnlyColumns("C"), p)), []map[string]any{{"c": "3"}})
	// clearing one leaves the other
	equal(t, maps(importRows(t, fastexcel.New().OnlyColumns("C").LimitColumns(nil), p)), []map[string]any{{"c": "3"}})
	equal(t, maps(importRows(t, fastexcel.New().LimitColumns(2).OnlyColumns(), p)), []map[string]any{{"a": "1", "b": "2"}})
}

func TestColumnOptionValidation(t *testing.T) {
	bad := []*fastexcel.FastExcel{
		fastexcel.New().LimitColumns(0),
		fastexcel.New().LimitColumns("1A"),
		fastexcel.New().LimitColumns(""),
		fastexcel.New().LimitColumns(2.5),
		fastexcel.New().OnlyColumns("A", "A"),
		fastexcel.New().OnlyColumns("A", 1),
		fastexcel.New().OnlyColumns(nil),
	}
	for i, x := range bad {
		if err := x.Err(); !errors.Is(err, fastexcel.ErrInvalidColumn) {
			t.Errorf("case %d: %v", i, err)
		}
		if _, err := x.ImportFile("missing.xlsx"); !errors.Is(err, fastexcel.ErrInvalidColumn) {
			t.Errorf("case %d import: %v", i, err)
		}
	}
	for _, x := range []*fastexcel.FastExcel{
		fastexcel.New().Sheet(0), fastexcel.New().StartRow(0), fastexcel.New().HeaderRow(-1),
		fastexcel.New().LimitRows(-1), fastexcel.New().AutoSizeColumns(true, 300, 0), fastexcel.New().AutoSizeColumns(true, 10, 20),
	} {
		if !errors.Is(x.Err(), fastexcel.ErrInvalidOption) {
			t.Errorf("Err = %v", x.Err())
		}
	}
}

func TestColumnIndexAndLetters(t *testing.T) {
	for in, want := range map[any]int{8: 8, "H": 8, "h": 8, "AA": 27, "27": 27, " ab ": 28} {
		got, err := fastexcel.ColumnIndex(in)
		if err != nil || got != want {
			t.Errorf("%v: %d, %v", in, got, err)
		}
	}
	for n, want := range map[int]string{1: "A", 26: "Z", 27: "AA", 52: "AZ", 53: "BA", 702: "ZZ", 703: "AAA", 0: ""} {
		if got := fastexcel.ColumnLetters(n); got != want {
			t.Errorf("%d: %q want %q", n, got, want)
		}
	}
}

func TestHeaderNormalization(t *testing.T) {
	p := grid(t, "g.xlsx", []any{"Name", "", "Name", "Name", "", "last"}, []any{"a", "b", "c", "d", "e", "f"}, []any{"only"})
	rows := importRows(t, fastexcel.New(), p)
	equal(t, rows[0].Keys, []string{"Name", "column_2", "Name_2", "Name_3", "column_5", "last"})
	equal(t, rows[0].Values, []any{"a", "b", "c", "d", "e", "f"})
	// short rows are padded to the header width
	equal(t, rows[1].Values, []any{"only", "", "", "", "", ""})
	// rows longer than the header are cut
	p = grid(t, "h.xlsx", []any{"a"}, []any{"1", "2", "3"})
	rows = importRows(t, fastexcel.New(), p)
	equal(t, maps(rows), []map[string]any{{"a": "1"}})
	// an empty header under OnlyColumns uses the sheet column number
	p = grid(t, "i.xlsx", []any{"a", "", "c"}, []any{"1", "2", "3"})
	rows = importRows(t, fastexcel.New().OnlyColumns("B", "C"), p)
	equal(t, rows[0].Keys, []string{"column_2", "c"})
}

func TestEmptyRowsAreSkippedButCounted(t *testing.T) {
	p := grid(t, "g.xlsx", []any{"a"}, []any{""}, []any{"x"})
	rows := importRows(t, fastexcel.New(), p)
	equal(t, maps(rows), []map[string]any{{"a": "x"}})
	// row 3 is still row 3 after the blank one
	rows = importRows(t, fastexcel.New().HeaderRow(1).StartRow(3), p)
	equal(t, maps(rows), []map[string]any{{"a": "x"}})
}

func TestTransposeImportAndExport(t *testing.T) {
	p := export(t, fastexcel.New(), "t.xlsx", fastexcel.NewSheet("", sample))
	rows := importRows(t, fastexcel.New().Transpose(), p)
	equal(t, rows[0].Values, []any{"col1", "row1 col1", "row2 col1", "row3 col1"})
	equal(t, rows[1].Values, []any{"col2", "row1 col2", "", "row3 col2"})

	// exporting transposed writes the same shape, so reading it plain gives it back
	p = export(t, fastexcel.New().Transpose(), "tt.xlsx", fastexcel.NewSheet("", sample))
	back := importRows(t, fastexcel.New().WithoutHeaders(), p)
	equal(t, back[0].Values, []any{"col1", "row1 col1", "row2 col1", "row3 col1"})
	equal(t, back[1].Values, []any{"col2", "row1 col2", "", "row3 col2"})

	// without headers the names are left out
	p = export(t, fastexcel.New().Transpose().WithoutHeaders(), "tn.xlsx", fastexcel.NewSheet("", sample))
	back = importRows(t, fastexcel.New().WithoutHeaders(), p)
	equal(t, back[0].Values, []any{"row1 col1", "row2 col1", "row3 col1"})

	// lazy transpose is refused
	for _, err := range fastexcel.New().Transpose().ImportSeqFile(p) {
		if !errors.Is(err, fastexcel.ErrNotSupported) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestImportSeqStreamsAndClosesEarly(t *testing.T) {
	var data []fastexcel.Row
	for i := range 50 {
		data = append(data, fastexcel.NewRow("n", i))
	}
	for _, name := range []string{"s.xlsx", "s.csv", "s.ods"} {
		p := export(t, fastexcel.New(), name, fastexcel.NewSheet("", data))
		n := 0
		for row, err := range fastexcel.New().ImportSeqFile(p) {
			if err != nil {
				t.Fatal(err)
			}
			if v, _ := row.Int("n"); int(v) != n {
				t.Fatalf("%s: row %d has %d", name, n, v)
			}
			n++
			if n == 10 {
				break
			}
		}
		if n != 10 {
			t.Fatalf("%s: stopped at %d", name, n)
		}
		rows, err := fastexcel.Collect(fastexcel.New().LimitRows(5).ImportSeqFile(p))
		if err != nil || len(rows) != 5 {
			t.Fatalf("%s: %d %v", name, len(rows), err)
		}
	}
	// a missing file yields the error once
	count := 0
	for _, err := range fastexcel.New().ImportSeqFile(tmp(t, "nope.xlsx")) {
		count++
		if err == nil {
			t.Fatal("want an error")
		}
	}
	if count != 1 {
		t.Fatalf("yielded %d times", count)
	}
}

func TestHideColumnsPrefixed(t *testing.T) {
	data := []fastexcel.Row{
		fastexcel.NewRow("Name", "Ada", "_role", "admin", "Age", 36),
		fastexcel.NewRow("Name", "Alan", "_role", "user", "Age", 41),
	}
	p := export(t, fastexcel.New().HideColumnsPrefixedWith(""), "h.csv", fastexcel.NewSheet("", data))
	rows := importRows(t, fastexcel.New(), p)
	equal(t, rows[0].Keys, []string{"Name", "Age"})
	equal(t, maps(rows), []map[string]any{{"Name": "Ada", "Age": "36"}, {"Name": "Alan", "Age": "41"}})

	// off by default
	p = export(t, fastexcel.New(), "h2.csv", fastexcel.NewSheet("", data))
	equal(t, importRows(t, fastexcel.New(), p)[0].Keys, []string{"Name", "_role", "Age"})

	// custom prefix, positional rows untouched
	p = export(t, fastexcel.New().HideColumnsPrefixedWith("x_"), "h3.csv",
		fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("a", 1, "x_b", 2), fastexcel.ListRow("x_1", "x_2")}))
	got := importRows(t, fastexcel.New().WithoutHeaders(), p)
	equal(t, got[0].Values, []any{"a"})
	equal(t, got[2].Values, []any{"x_1", "x_2"})
}

func TestLimitRowsOnExport(t *testing.T) {
	p := export(t, fastexcel.New().LimitRows(2), "l.csv", fastexcel.NewSheet("", sample))
	if rows := importRows(t, fastexcel.New(), p); len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
}

func TestSourcesAndCallbacks(t *testing.T) {
	gen := func(yield func(user) bool) {
		for i := 1; i <= 3; i++ {
			if !yield(user{ID: i, Name: "u"}) {
				return
			}
		}
	}
	p := export(t, fastexcel.New(), "g.csv", fastexcel.NewSheet("", fastexcel.FromSeq(iter.Seq[user](gen))))
	if rows := importRows(t, fastexcel.New(), p); len(rows) != 3 {
		t.Fatalf("%d", len(rows))
	}

	// callback that maps and skips
	src := fastexcel.MapSlice([]user{{ID: 1, Name: "Ada"}, {ID: 2, Name: ""}, {ID: 3, Name: "Alan"}}, func(u user) (fastexcel.Row, bool) {
		if u.Name == "" {
			return fastexcel.Row{}, false
		}

		return fastexcel.NewRow("Who", u.Name), true
	})
	p = export(t, fastexcel.New(), "m.csv", fastexcel.Sheet{Rows: src})
	equal(t, maps(importRows(t, fastexcel.New(), p)), []map[string]any{{"Who": "Ada"}, {"Who": "Alan"}})

	p = export(t, fastexcel.New(), "m2.csv", fastexcel.Sheet{Rows: fastexcel.MapSeq(iter.Seq[user](gen), func(u user) (fastexcel.Row, bool) {
		return fastexcel.NewRow("id", u.ID), u.ID != 2
	})})
	if rows := importRows(t, fastexcel.New(), p); len(rows) != 2 {
		t.Fatalf("MapSeq %d", len(rows))
	}

	// a database-cursor style source: items then an error
	boom := errors.New("cursor failed")
	cursor := func(yield func(user, error) bool) {
		if !yield(user{ID: 1}, nil) {
			return
		}
		yield(user{}, boom)
	}
	if _, err := fastexcel.New().ExportFile(tmp(t, "c.xlsx"), fastexcel.Sheet{Rows: fastexcel.FromSeq2(iter.Seq2[user, error](cursor))}); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if _, err := fastexcel.New().ExportFile(tmp(t, "c2.csv"), fastexcel.Sheet{Rows: fastexcel.MapSeq2(iter.Seq2[user, error](cursor), func(u user) (fastexcel.Row, bool) { return fastexcel.NewRow("a", 1), true })}); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}

	// Rows accepts several shapes
	for _, data := range []any{
		[]fastexcel.Row{fastexcel.NewRow("a", 1)}, []map[string]any{{"a": 1}}, [][]any{{1}}, []any{map[string]any{"a": 1}},
		[]user{{ID: 1}}, []*user{{ID: 1}}, fastexcel.NewRow("a", 1), user{ID: 1}, nil,
		iter.Seq[fastexcel.Row](slices.Values([]fastexcel.Row{fastexcel.NewRow("a", 1)})),
		iter.Seq[any](slices.Values([]any{map[string]any{"a": 1}})),
	} {
		if _, err := fastexcel.Collect(fastexcel.Rows(data)); err != nil {
			t.Errorf("%T: %v", data, err)
		}
	}
	if _, err := fastexcel.Collect(fastexcel.Rows([]int{1, 2})); !errors.Is(err, fastexcel.ErrUnsupportedData) {
		t.Fatalf("got %v", err)
	}
	if _, err := fastexcel.Collect(fastexcel.Rows(3)); !errors.Is(err, fastexcel.ErrUnsupportedData) {
		t.Fatalf("got %v", err)
	}
}

func TestStringValuesAndColumnFormats(t *testing.T) {
	data := []fastexcel.Row{fastexcel.NewRow("phone", 5551234567, "zip", "01234", "price", "19.90", "id", int64(7))}

	p := export(t, fastexcel.New().StringValues(true), "s.xlsx", fastexcel.NewSheet("", data))
	file := openExcelize(t, p)
	if typ := cellType(t, file, "Sheet1", "A2"); typ != "string" {
		t.Fatalf("phone type = %s", typ)
	}
	if typ := cellType(t, file, "Sheet1", "D2"); typ != "string" {
		t.Fatalf("id type = %s", typ)
	}

	// the rule per column wins; "number" casts numeric text back
	p = export(t, fastexcel.New().StringValues(true).ColumnFormat(map[string]fastexcel.ValueFormat{"price": fastexcel.AsNumber, "id": fastexcel.AsNumber}), "f.xlsx", fastexcel.NewSheet("", data))
	file = openExcelize(t, p)
	if typ := cellType(t, file, "Sheet1", "C2"); typ != "number" {
		t.Fatalf("price type = %s", typ)
	}
	if typ := cellType(t, file, "Sheet1", "A2"); typ != "string" {
		t.Fatalf("phone type = %s", typ)
	}

	// default: a number stays a number
	p = export(t, fastexcel.New(), "d.xlsx", fastexcel.NewSheet("", data))
	if typ := cellType(t, openExcelize(t, p), "Sheet1", "A2"); typ != "number" {
		t.Fatalf("default phone type = %s", typ)
	}
}

func TestFormulasAndEscaping(t *testing.T) {
	data := []fastexcel.Row{fastexcel.NewRow("a", 1, "b", 2, "sum", "=A2+B2", "cell", fastexcel.FormulaCell("=SUM(A2:B2)"), "text", "=1+1")}
	p := export(t, fastexcel.New(), "f.xlsx", fastexcel.NewSheet("", data))
	file := openExcelize(t, p)
	if f, _ := file.GetCellFormula("Sheet1", "C2"); f != "A2+B2" {
		t.Fatalf("C2 formula = %q", f)
	}
	if f, _ := file.GetCellFormula("Sheet1", "D2"); f != "SUM(A2:B2)" {
		t.Fatalf("D2 formula = %q", f)
	}

	// escaped: strings starting with = stay text, an explicit FormulaCell stays a formula
	p = export(t, fastexcel.New().EscapeFormulas(true), "e.xlsx", fastexcel.NewSheet("", data))
	file = openExcelize(t, p)
	if f, _ := file.GetCellFormula("Sheet1", "C2"); f != "" {
		t.Fatalf("escaped C2 formula = %q", f)
	}
	if v, _ := file.GetCellValue("Sheet1", "C2"); v != "=A2+B2" {
		t.Fatalf("escaped C2 value = %q", v)
	}
	if f, _ := file.GetCellFormula("Sheet1", "D2"); f != "SUM(A2:B2)" {
		t.Fatalf("D2 formula = %q", f)
	}

	// csv writes the formula text; a lone "=" is plain text
	p = export(t, fastexcel.New(), "f.csv", fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("x", fastexcel.FormulaCell("A1*2"), "y", "=")}))
	equal(t, maps(importRows(t, fastexcel.New(), p)), []map[string]any{{"x": "=A1*2", "y": "="}})
}
