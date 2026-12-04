package fastexcel_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

type stringer struct{}

func (stringer) String() string { return "from stringer" }

func TestValueNormalization(t *testing.T) {
	when := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)
	row := fastexcel.NewRow(
		"i8", int8(-3), "i16", int16(4), "i32", int32(5), "u", uint(6), "u16", uint16(7), "u32", uint32(8), "u64", uint64(9),
		"big", uint64(math.MaxUint64), "f32", float32(0.1), "nan", math.NaN(), "inf", math.Inf(1),
		"ptr", &when, "nilptr", (*time.Time)(nil), "dur", 90*time.Second, "bytes", []byte("raw"), "str", stringer{}, "err", errors.New("oops"), "other", struct{ A int }{1},
	)
	for _, name := range []string{"v.csv", "v.xlsx", "v.ods"} {
		got := importRows(t, fastexcel.New(), export(t, fastexcel.New(), name, fastexcel.NewSheet("", []fastexcel.Row{row})))[0]
		want := map[string]string{
			"i8": "-3", "i16": "4", "i32": "5", "u": "6", "u16": "7", "u32": "8", "u64": "9", "big": "18446744073709551615",
			"f32": "0.1", "nan": "", "inf": "", "ptr": "2024-02-03 04:05:06", "nilptr": "", "dur": "1m30s", "bytes": "raw",
			"str": "from stringer", "err": "oops", "other": "{1}",
		}
		for k, v := range want {
			if got.String(k) != v {
				t.Errorf("%s %s = %q, want %q", name, k, got.String(k), v)
			}
		}
	}
}

func TestImportFromReaderVariants(t *testing.T) {
	var buf bytes.Buffer
	x := fastexcel.New()
	if err := x.Export(&buf, fastexcel.FormatXLSX, fastexcel.NewSheet("one", sample), fastexcel.NewSheet("two", sample[:1])); err != nil {
		t.Fatal(err)
	}
	all, err := fastexcel.New().ImportSheets(bytes.NewReader(buf.Bytes()), fastexcel.FormatXLSX)
	if err != nil || len(all) != 2 || all[0].Name != "one" || len(all[1].Rows) != 1 {
		t.Fatalf("%v %+v", err, all)
	}
	// transposed sheets
	all, err = fastexcel.New().Transpose().ImportSheets(bytes.NewReader(buf.Bytes()), fastexcel.FormatXLSX)
	if err != nil || len(all[1].Rows) != 2 {
		t.Fatalf("%v %+v", err, all)
	}

	n := 0
	for _, err := range fastexcel.New().ImportSeq(bytes.NewReader(buf.Bytes()), fastexcel.FormatXLSX) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 3 {
		t.Fatalf("ImportSeq read %d", n)
	}
	for _, err := range fastexcel.New().Transpose().ImportSeq(bytes.NewReader(buf.Bytes()), fastexcel.FormatXLSX) {
		if !errors.Is(err, fastexcel.ErrNotSupported) {
			t.Fatal(err)
		}
	}
	// garbage is an error, not a panic
	for _, f := range []fastexcel.Format{fastexcel.FormatXLSX, fastexcel.FormatODS} {
		if _, err := fastexcel.New().Import(strings.NewReader("not a zip"), f); err == nil {
			t.Fatalf("%v: expected an error", f)
		}
	}
	// sticky option errors surface through every import call
	bad := fastexcel.New().LimitColumns(0)
	if _, err := bad.ImportSheets(&buf, fastexcel.FormatCSV); err == nil {
		t.Fatal("ImportSheets")
	}
	if _, err := bad.ImportSheetsFile("x.csv"); err == nil {
		t.Fatal("ImportSheetsFile")
	}
	if _, err := bad.Import(&buf, fastexcel.FormatCSV); err == nil {
		t.Fatal("Import")
	}
	for _, err := range bad.ImportSeq(&buf, fastexcel.FormatCSV) {
		if err == nil {
			t.Fatal("ImportSeq")
		}
	}
	if _, err := fastexcel.New().ImportFile(tmp(t, "missing.csv")); err == nil {
		t.Fatal("missing file")
	}
}

// odsFile builds an ods whose content.xml is the given body.
func odsFile(t *testing.T, body string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mt, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mt.Write([]byte("application/vnd.oasis.opendocument.spreadsheet"))
	c, _ := zw.Create("content.xml")
	_, _ = c.Write([]byte(`<?xml version="1.0"?><office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:spreadsheet>` + body + `</office:spreadsheet></office:body></office:document-content>`))
	_ = zw.Close()

	return writeFile(t, "hand.ods", buf.String())
}

func TestODSReaderHandlesRepeatsAndTypes(t *testing.T) {
	body := `<table:table table:name="S1">
<table:table-row><table:table-cell office:value-type="string"><text:p>a</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2" office:value-type="string"><text:p>b</text:p></table:table-cell><table:table-cell table:number-columns-repeated="1000"/></table:table-row>
<table:table-row table:number-rows-repeated="2"><table:table-cell office:value-type="float" office:value="1.5"><text:p>1,50</text:p></table:table-cell><table:table-cell/><table:table-cell office:value-type="boolean" office:boolean-value="true"><text:p>TRUE</text:p></table:table-cell><table:table-cell office:value-type="date" office:date-value="2020-05-06"/></table:table-row>
<table:table-row table:number-rows-repeated="1048000"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>
<table:table-row><table:table-cell office:value-type="string"><text:p>x<text:s text:c="2"/>y<text:tab/>z</text:p><text:p>second</text:p></table:table-cell><table:covered-table-cell/><table:table-cell office:value-type="percentage" office:value="0.25"/><table:table-cell office:value-type="time" office:time-value="PT01H02M03S"/></table:table-row>
</table:table>
<table:table table:name="S2"><table:table-row><table:table-cell office:value-type="string"><text:p>other sheet</text:p></table:table-cell></table:table-row></table:table>`
	p := odsFile(t, body)
	rows := importRows(t, fastexcel.New().WithoutHeaders(), p)
	if len(rows) != 4 {
		t.Fatalf("%d rows: %v", len(rows), rows)
	}
	equal(t, rows[0].Values, []any{"a", "b", "b"})
	equal(t, rows[1].Values, []any{"1.5", "", "TRUE", "2020-05-06"})
	equal(t, rows[2].Values, rows[1].Values)
	equal(t, rows[3].Values, []any{"x  y\tz\nsecond", "", "0.25", "PT01H02M03S"})

	// the 1,048,000 empty repeated rows still count: row 7 is the last one
	rows = importRows(t, fastexcel.New().WithoutHeaders().HeaderRow(0).StartRow(4), p)
	if len(rows) != 1 {
		t.Fatalf("after skipped rows: %d", len(rows))
	}
	rows = importRows(t, fastexcel.New().WithoutHeaders().SheetName("S2"), p)
	equal(t, rows[0].Values, []any{"other sheet"})
}

func TestODSReaderErrors(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	_, _ = zw.Create("other.txt")
	_ = zw.Close()
	p := writeFile(t, "empty.ods", buf.String())
	if _, err := fastexcel.New().ImportFile(p); err == nil || !strings.Contains(err.Error(), "content.xml") {
		t.Fatalf("got %v", err)
	}
	broken := odsFile(t, `<table:table table:name="S"><table:table-row><table:table-cell>`)
	if _, err := fastexcel.New().ImportFile(broken); err == nil {
		t.Fatal("expected an XML error")
	}
}

func TestXLSXRowGapsKeepRowNumbers(t *testing.T) {
	list := []fastexcel.Row{fastexcel.ListRow("h"), fastexcel.ListRow(), fastexcel.ListRow(), fastexcel.ListRow("late")}
	p := export(t, fastexcel.New().WithoutHeaders(), "gap.xlsx", fastexcel.NewSheet("", list))
	rows := importRows(t, fastexcel.New().HeaderRow(1).StartRow(4), p)
	equal(t, maps(rows), []map[string]any{{"h": "late"}})
}

func TestUnicodeAndBigStrings(t *testing.T) {
	long := strings.Repeat("ğüşiöç ", 3000)
	rows := []fastexcel.Row{fastexcel.NewRow("tr", "Çağrı Şükrü İğne", "long", long, "emoji", "ok 🎉")}
	for _, name := range []string{"u.xlsx", "u.csv", "u.ods"} {
		got := importRows(t, fastexcel.New(), export(t, fastexcel.New(), name, fastexcel.NewSheet("", rows)))[0]
		if got.String("tr") != "Çağrı Şükrü İğne" || got.String("emoji") != "ok 🎉" || got.String("long") != long {
			t.Errorf("%s: unicode round trip failed", name)
		}
	}
}

func TestExportFileReturnsAbsolutePath(t *testing.T) {
	p, err := fastexcel.New().ExportFile(tmp(t, "abs.csv"), fastexcel.NewSheet("", sample))
	if err != nil || !strings.HasPrefix(p, "/") && !strings.Contains(p, ":") {
		t.Fatalf("%q %v", p, err)
	}
	if _, err := fastexcel.New().ExportFile(fmt.Sprintf("%s/no/such/dir/a.csv", t.TempDir()), fastexcel.NewSheet("", sample)); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}
