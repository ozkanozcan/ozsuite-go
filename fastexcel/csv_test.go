package fastexcel_test

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/fastexcel"
)

func TestCSVDefaultOutputHasBOMAndQuotes(t *testing.T) {
	var buf bytes.Buffer
	rows := []fastexcel.Row{fastexcel.NewRow("name", "Ada, Countess", "note", "say \"hi\"", "multi", "a\nb", "empty", "")}
	if err := fastexcel.New().Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", rows)); err != nil {
		t.Fatal(err)
	}
	want := "\xEF\xBB\xBFname,note,multi,empty\n\"Ada, Countess\",\"say \"\"hi\"\"\",\"a\nb\",\n"
	if buf.String() != want {
		t.Fatalf("got %q\nwant %q", buf.String(), want)
	}
	back, err := fastexcel.New().Import(&buf, fastexcel.FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, maps(back), []map[string]any{{"name": "Ada, Countess", "note": "say \"hi\"", "multi": "a\nb", "empty": ""}})
}

func TestConfigureCSV(t *testing.T) {
	var buf bytes.Buffer
	x := fastexcel.New().ConfigureCSV(';', '\'', "UTF-8", false)
	rows := []fastexcel.Row{fastexcel.NewRow("a", "x;y", "b", "it's")}
	if err := x.Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", rows)); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "a;b\n'x;y';'it''s'\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	back, err := x.Import(&buf, fastexcel.FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, maps(back), []map[string]any{{"a": "x;y", "b": "it's"}})
}

func TestCSVEncodingTurkish(t *testing.T) {
	x := fastexcel.New().ConfigureCSV(';', '"', "windows-1254", false)
	var buf bytes.Buffer
	if err := x.Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("şehir", "İstanbul Çankaya")})); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("İ")) {
		t.Fatal("output must not be UTF-8")
	}
	back, err := x.Import(bytes.NewReader(buf.Bytes()), fastexcel.FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, maps(back), []map[string]any{{"şehir": "İstanbul Çankaya"}})
}

func TestCSVReaderCases(t *testing.T) {
	cases := map[string]struct {
		in   string
		want [][]string
	}{
		"crlf":             {"a,b\r\n1,2\r\n", [][]string{{"a", "b"}, {"1", "2"}}},
		"cr only":          {"a,b\r1,2\r", [][]string{{"a", "b"}, {"1", "2"}}},
		"no final newline": {"a,b\n1,2", [][]string{{"a", "b"}, {"1", "2"}}},
		"bom":              {"\xEF\xBB\xBFa,b\n1,2\n", [][]string{{"a", "b"}, {"1", "2"}}},
		"quoted newline":   {"a,b\n\"x\ny\",2\n", [][]string{{"a", "b"}, {"x\ny", "2"}}},
		"escaped quote":    {"a\n\"he said \"\"no\"\"\"\n", [][]string{{"a"}, {"he said \"no\""}}},
		"trailing comma":   {"a,b,\n1,2,\n", [][]string{{"a", "b", ""}, {"1", "2", ""}}},
		"quote mid field":  {"a\nx\"y\n", [][]string{{"a"}, {"x\"y"}}},
		"empty quoted":     {"a,b\n\"\",x\n", [][]string{{"a", "b"}, {"", "x"}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rows, err := fastexcel.New().WithoutHeaders().Import(strings.NewReader(c.in), fastexcel.FormatCSV)
			if err != nil {
				t.Fatal(err)
			}
			got := make([][]string, len(rows))
			for i, r := range rows {
				for _, v := range r.Values {
					got[i] = append(got[i], v.(string))
				}
			}
			equal(t, got, c.want)
		})
	}
}

func TestCSVBlankLinesAreSkipped(t *testing.T) {
	rows, err := fastexcel.New().Import(strings.NewReader("a,b\n\n1,2\n\n"), fastexcel.FormatCSV)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
}

func TestCSVOptionsValidation(t *testing.T) {
	for _, x := range []*fastexcel.FastExcel{
		fastexcel.New().ConfigureCSV(',', ',', "UTF-8", true),
		fastexcel.New().ConfigureCSV('\n', '"', "UTF-8", true),
		fastexcel.New().ConfigureCSV(';', '"', "no-such-charset", true),
	} {
		if err := x.Err(); !errors.Is(err, fastexcel.ErrInvalidOption) {
			t.Fatalf("Err = %v", err)
		}
		if _, err := x.ExportFile(tmp(t, "a.csv")); !errors.Is(err, fastexcel.ErrInvalidOption) {
			t.Fatalf("ExportFile = %v", err)
		}
	}
	d := fastexcel.DefaultCSV()
	if d.Delimiter != ',' || d.Enclosure != '"' || d.Encoding != "UTF-8" || !d.BOM {
		t.Fatalf("%+v", d)
	}
}

func TestCSVSetCSVDefaultsZeroFields(t *testing.T) {
	var buf bytes.Buffer
	x := fastexcel.New().SetCSV(fastexcel.CSVConfig{BOM: false})
	_ = x.Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("a", "1,2")}))
	if buf.String() != "a\n\"1,2\"\n" {
		t.Fatalf("%q", buf.String())
	}
}

func TestExportFileFailureRemovesTheFile(t *testing.T) {
	path := tmp(t, "broken.csv")
	bad := fastexcel.Sheet{Rows: func(yield func(fastexcel.Row, error) bool) {
		yield(fastexcel.NewRow("a", 1), nil)
		yield(fastexcel.Row{}, errors.New("source died"))
	}}
	if _, err := fastexcel.New().ExportFile(path, bad); err == nil || err.Error() != "source died" {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the partial file must be removed")
	}
}
