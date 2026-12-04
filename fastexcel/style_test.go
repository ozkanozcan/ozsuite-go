package fastexcel_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

func styleOf(t *testing.T, path, axis string) (bold bool, fill string, numFmt string, wrap bool) {
	t.Helper()
	f := openExcelize(t, path)
	id, err := f.GetCellStyle("Sheet1", axis)
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.GetStyle(id)
	if err != nil {
		t.Fatal(err)
	}
	if st.Font != nil {
		bold = st.Font.Bold
	}
	if len(st.Fill.Color) > 0 {
		fill = strings.TrimPrefix(st.Fill.Color[0], "#")
	}
	if st.CustomNumFmt != nil {
		numFmt = *st.CustomNumFmt
	}
	if st.Alignment != nil {
		wrap = st.Alignment.WrapText
	}

	return
}

func TestStyles(t *testing.T) {
	data := []fastexcel.Row{
		fastexcel.NewRow("a", 1, "b", 2.5, "c", fastexcel.StyledCell("x", fastexcel.Style{Italic: true, BackgroundColor: "#0f0"})),
	}
	x := fastexcel.New().
		HeaderStyle(fastexcel.Style{Bold: true, BackgroundColor: "FFCC00"}).
		HeaderColumnStyles(fastexcel.Style{}, fastexcel.Style{FontColor: "#FF0000"}).
		RowsStyle(fastexcel.Style{Wrap: true}).
		ColumnStyles(fastexcel.Style{NumberFormat: "0.00"})
	p := export(t, x, "s.xlsx", fastexcel.NewSheet("", data))

	bold, fill, _, _ := styleOf(t, p, "A1")
	if !bold || fill != "FFCC00" {
		t.Fatalf("header A1: bold=%v fill=%q", bold, fill)
	}
	if bold, _, _, _ := styleOf(t, p, "B1"); !bold {
		t.Fatal("B1 keeps the header style under its own column style")
	}
	if _, _, nf, wrap := styleOf(t, p, "A2"); nf != "0.00" || !wrap {
		t.Fatalf("A2: numFmt=%q wrap=%v", nf, wrap)
	}
	if _, fill, _, wrap := styleOf(t, p, "C2"); fill != "00FF00" || !wrap {
		t.Fatalf("C2: fill=%q wrap=%v", fill, wrap)
	}
	// the values still read back
	rows := importRows(t, fastexcel.New(), p)
	if rows[0].String("c") != "x" {
		t.Fatalf("%v", rows)
	}
}

func TestDateStyleDefaultsAndOverride(t *testing.T) {
	d := time.Date(1980, 9, 18, 0, 0, 0, 0, time.UTC)
	p := export(t, fastexcel.New().ColumnStyles(fastexcel.Style{NumberFormat: "mm/dd/yyyy"}), "d.xlsx",
		fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("col1", d)}))
	rows := importRows(t, fastexcel.New(), p)
	if got := rows[0].String("col1"); got != "09/18/1980" {
		t.Fatalf("got %q", got)
	}
}

func TestInvalidStylesFailTheExport(t *testing.T) {
	rows := []fastexcel.Row{fastexcel.NewRow("a", 1)}
	for _, s := range []fastexcel.Style{{FontColor: "red"}, {BackgroundColor: "#12"}, {HAlign: "middle"}, {VAlign: "mid"}, {Border: true, BorderColor: "zz"}} {
		_, err := fastexcel.New().RowsStyle(s).ExportFile(tmp(t, "bad.xlsx"), fastexcel.NewSheet("", rows))
		if !errors.Is(err, fastexcel.ErrInvalidOption) {
			t.Errorf("%+v: %v", s, err)
		}
	}
	good := fastexcel.Style{Bold: true, Italic: true, Underline: true, Strike: true, FontName: "Arial", FontSize: 14, FontColor: "#abc",
		HAlign: "center", VAlign: "top", Border: true, BorderColor: "#333333"}
	if good.IsZero() || !(fastexcel.Style{}).IsZero() {
		t.Fatal("IsZero")
	}
	if _, err := fastexcel.New().RowsStyle(good).ExportFile(tmp(t, "good.xlsx"), fastexcel.NewSheet("", rows)); err != nil {
		t.Fatal(err)
	}
}

func TestAutoSizeColumns(t *testing.T) {
	data := []fastexcel.Row{
		fastexcel.NewRow("short", "a", "long", strings.Repeat("x", 30), "huge", strings.Repeat("y", 300), "multi", "ab\nabcdefghij"),
		fastexcel.NewRow("short", "bb", "long", "z", "huge", "q", "multi", "x"),
	}
	p := export(t, fastexcel.New().AutoSizeColumns(true, 0, 0), "w.xlsx", fastexcel.NewSheet("", data))
	f := openExcelize(t, p)
	width := func(col string) float64 {
		w, err := f.GetColWidth("Sheet1", col)
		if err != nil {
			t.Fatal(err)
		}

		return w
	}
	// header "short" (5 chars, not bold) + 2 padding
	if w := width("A"); w != 7 {
		t.Errorf("A = %v", w)
	}
	if w := width("B"); w != 32 {
		t.Errorf("B = %v", w)
	}
	if w := width("C"); w != 60 {
		t.Errorf("C capped = %v", w)
	}
	if w := width("D"); w != 12 {
		t.Errorf("D longest line = %v", w)
	}
	// min width and a bold header widen the column
	p = export(t, fastexcel.New().AutoSizeColumns(true, 100, 20).HeaderStyle(fastexcel.Style{Bold: true}), "w2.xlsx", fastexcel.NewSheet("", data))
	f = openExcelize(t, p)
	if w := width("A"); w != 20 {
		t.Errorf("A min = %v", w)
	}
	// same output rows
	if rows := importRows(t, fastexcel.New(), p); len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	// off by default: Excel's own default width
	p = export(t, fastexcel.New(), "w3.xlsx", fastexcel.NewSheet("", data))
	f = openExcelize(t, p)
	if w := width("B"); w == 32 {
		t.Errorf("default width was changed: %v", w)
	}
}

func TestRightToLeft(t *testing.T) {
	p := export(t, fastexcel.New().RightToLeft(true), "r.xlsx", fastexcel.NewSheet("a", sample), fastexcel.NewSheet("b", sample))
	f := openExcelize(t, p)
	for _, name := range []string{"a", "b"} {
		v, err := f.GetSheetView(name, 0)
		if err != nil || v.RightToLeft == nil || !*v.RightToLeft {
			t.Fatalf("%s: %v %v", name, v, err)
		}
	}
}

func TestSheetNameErrors(t *testing.T) {
	cases := map[string]string{"too long": strings.Repeat("a", 32), "bad char": "a/b", "bracket": "[x]"}
	for name, sheet := range cases {
		_, err := fastexcel.New().ExportFile(tmp(t, "n.xlsx"), fastexcel.NewSheet(sheet, sample))
		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	_, err := fastexcel.New().ExportFile(tmp(t, "d.xlsx"), fastexcel.NewSheet("A", sample), fastexcel.NewSheet("a", sample))
	if !errors.Is(err, fastexcel.ErrInvalidOption) {
		t.Fatalf("duplicate: %v", err)
	}
	// ods escapes names
	p := export(t, fastexcel.New(), "n.ods", fastexcel.NewSheet(`A & "B" <c>`, sample))
	all, err := fastexcel.New().ImportSheetsFile(p)
	if err != nil || all[0].Name != `A & "B" <c>` {
		t.Fatalf("%v %+v", err, all)
	}
}

func TestODSSpecialValues(t *testing.T) {
	data := []fastexcel.Row{fastexcel.NewRow("t", "line1\nline2\r\nline3", "x", "  <&>\"' \x01ok", "b", true, "e", "")}
	p := export(t, fastexcel.New(), "s.ods", fastexcel.NewSheet("", data))
	got := importRows(t, fastexcel.New(), p)[0]
	if got.String("t") != "line1\nline2\nline3" {
		t.Fatalf("t = %q", got.String("t"))
	}
	if got.String("x") != "  <&>\"' ok" {
		t.Fatalf("x = %q", got.String("x"))
	}
	if got.String("b") != "TRUE" {
		t.Fatalf("b = %q", got.String("b"))
	}
}

func TestLargeXLSXStreams(t *testing.T) {
	const n = 30000
	src := func(yield func(fastexcel.Row, error) bool) {
		for i := range n {
			if !yield(fastexcel.NewRow("id", i, "name", fmt.Sprintf("user %d", i)), nil) {
				return
			}
		}
	}
	p := export(t, fastexcel.New(), "big.xlsx", fastexcel.Sheet{Rows: src})
	count := 0
	for row, err := range fastexcel.New().ImportSeqFile(p) {
		if err != nil {
			t.Fatal(err)
		}
		if count == n-1 {
			if id, _ := row.Int("id"); id != n-1 {
				t.Fatalf("last id = %d", id)
			}
		}
		count++
	}
	if count != n {
		t.Fatalf("read %d rows", count)
	}
}

func TestRowHelpers(t *testing.T) {
	r := fastexcel.NewRow("a", "1", "b", 2, "c", 2.5, "d", "yes", 5, "n", "odd")
	if r.String("a") != "1" || r.String("missing") != "" || r.At(9) != nil || r.At(-1) != nil || r.Len() != 6 {
		t.Fatal("basic accessors")
	}
	if n, err := r.Int("a"); err != nil || n != 1 {
		t.Fatal("Int string")
	}
	if n, _ := r.Int("b"); n != 2 {
		t.Fatal("Int int")
	}
	if f, err := r.Float("c"); err != nil || f != 2.5 {
		t.Fatal("Float")
	}
	if _, err := r.Int("missing"); err == nil {
		t.Fatal("Int missing")
	}
	if _, err := r.Float("missing"); err == nil {
		t.Fatal("Float missing")
	}
	if _, err := r.Int("d"); err == nil {
		t.Fatal("Int of text")
	}
	if !r.Bool("d") || r.Bool("a") && false {
		t.Fatal("Bool")
	}
	equal(t, r.Keys[4], "5")
	odd := fastexcel.NewRow("only")
	equal(t, odd.Values, []any{nil})
	if fastexcel.ListRow(1, 2).Map()["B"] != 2 {
		t.Fatal("positional Map")
	}
	if c := fastexcel.StyledCell("v", fastexcel.Style{Bold: true}); c.Style == nil || !c.Style.Bold {
		t.Fatal("StyledCell")
	}
}

func TestCloneIsIndependent(t *testing.T) {
	base := fastexcel.New().OnlyColumns("A").ColumnStyles(fastexcel.Style{Bold: true}).ColumnFormat(map[string]fastexcel.ValueFormat{"a": fastexcel.AsString})
	c := base.Clone().OnlyColumns("B", "C").WithoutHeaders()
	p := grid(t, "c.xlsx", []any{"h1", "h2", "h3"}, []any{"1", "2", "3"})
	equal(t, maps(importRows(t, base, p)), []map[string]any{{"h1": "1"}})
	equal(t, maps(importRows(t, c, p)), []map[string]any{{"A": "h2", "B": "h3"}, {"A": "2", "B": "3"}})
}
