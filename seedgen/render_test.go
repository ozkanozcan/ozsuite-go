package seedgen

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func render(t *testing.T, v any, blobs BlobFormat) (string, *renderer) {
	t.Helper()
	r := &renderer{blobs: blobs, funcName: "usersTableSeeder"}
	got, err := r.expr(v)
	if err != nil {
		t.Fatalf("expr(%#v): %v", v, err)
	}
	return got, r
}

func TestQuoteKeepsUnicodeAndEscapesInvisibleMarks(t *testing.T) {
	tests := map[string]string{
		"plain":                 `"plain"`,
		"a\"b\\c":               `"a\"b\\c"`,
		"line1\nline2\r\t\x00":  `"line1\nline2\r\t\x00"`,
		"Özkan çğış 日本語 😀":      `"Özkan çğış 日本語 😀"`,
		"a\u202eb\u200dc\u2066": `"a\u202eb\u200dc\u2066"`,
		"{{table}} `x`":         "\"{{table}} `x`\"",
	}
	for in, want := range tests {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestIntegersAreExactOnEveryPlatform(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{7, "7"},
		{int8(-7), "-7"},
		{int64(maxInt32), "2147483647"},
		{int64(maxInt32 + 1), "int64(2147483648)"},
		{int64(math.MaxInt64), "int64(9223372036854775807)"},
		{int64(math.MinInt64), "int64(-9223372036854775808)"},
		{uint8(200), "200"},
		{uint64(math.MaxInt64), "int64(9223372036854775807)"},
		{uint64(math.MaxUint64), "uint64(18446744073709551615)"},
	}
	for _, tt := range tests {
		if got, _ := render(t, tt.in, BlobHex); got != tt.want {
			t.Errorf("expr(%#v) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestFloatsReadBackAsFloats(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{1, "1.0"}, {0.1, "0.1"}, {-2.5e-7, "-2.5e-07"}, {1e21, "1e+21"}, {123456.789, "123456.789"},
	}
	for _, tt := range tests {
		if got, _ := render(t, tt.in, BlobHex); got != tt.want {
			t.Errorf("expr(%v) = %s, want %s", tt.in, got, tt.want)
		}
	}
	if got, r := render(t, math.NaN(), BlobHex); got != "math.NaN()" || !r.math {
		t.Errorf("NaN = %s", got)
	}
	if got, _ := render(t, math.Inf(-1), BlobHex); got != "math.Inf(-1)" {
		t.Errorf("-Inf = %s", got)
	}
	if got, _ := render(t, math.Copysign(0, -1), BlobHex); got != "math.Copysign(0, -1)" {
		t.Errorf("-0 = %s", got)
	}
	if got, _ := render(t, float32(0.1), BlobHex); got != "0.1" {
		t.Errorf("float32 = %s", got)
	}
}

func TestBytesHaveThreeSpellings(t *testing.T) {
	data := []byte{0x00, 0xff, '"', '\\', 'a', '\n'}
	if got, r := render(t, data, BlobHex); got != `usersTableSeederHex("00ff225c610a")` || !r.hex || r.base64 {
		t.Errorf("hex = %s", got)
	}
	if got, r := render(t, data, BlobBase64); got != `usersTableSeederBase64("AP8iXGEK")` || !r.base64 {
		t.Errorf("base64 = %s", got)
	}
	if got, _ := render(t, data, BlobEscaped); got != `[]byte("\x00\xff\"\\a\n")` {
		t.Errorf("escaped = %s", got)
	}
	if got, r := render(t, []byte{}, BlobHex); got != "[]byte{}" || r.hex {
		t.Errorf("empty = %s", got)
	}
	if got, _ := render(t, []byte(nil), BlobHex); got != "nil" {
		t.Errorf("nil bytes = %s", got)
	}
}

func TestTimesKeepTheInstantAndZone(t *testing.T) {
	utc := time.Date(2024, time.February, 29, 15, 30, 5, 123, time.UTC)
	if got, r := render(t, utc, BlobHex); got != "time.Date(2024, time.February, 29, 15, 30, 5, 123, time.UTC)" || !r.time {
		t.Errorf("utc = %s", got)
	}
	zoned := time.Date(2024, time.March, 1, 9, 0, 0, 0, time.FixedZone("x", 3*3600))
	if got, _ := render(t, zoned, BlobHex); got != `time.Date(2024, time.March, 1, 9, 0, 0, 0, time.FixedZone("+03:00", 10800))` {
		t.Errorf("zoned = %s", got)
	}
	if got, _ := render(t, time.Time{}, BlobHex); got != "time.Time{}" {
		t.Errorf("zero = %s", got)
	}
	if got, _ := render(t, &utc, BlobHex); !strings.HasPrefix(got, "time.Date(2024") {
		t.Errorf("pointer = %s", got)
	}
}

func TestValuersPointersAndNamedTypes(t *testing.T) {
	type status string
	type count int16
	var null *string
	text := "x"
	tests := []struct {
		in   any
		want string
	}{
		{nil, "nil"},
		{true, "true"},
		{null, "nil"},
		{&text, `"x"`},
		{status("on"), `"on"`},
		{count(3), "3"},
		{sql.NullString{String: "hi", Valid: true}, `"hi"`},
		{sql.NullString{}, "nil"},
		{sql.NullInt64{Int64: 9, Valid: true}, "9"},
		{json.RawMessage(`{"a":1}`), `"{\"a\":1}"`},
		{json.Number("1.5"), `"1.5"`},
	}
	for _, tt := range tests {
		if got, _ := render(t, tt.in, BlobHex); got != tt.want {
			t.Errorf("expr(%#v) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestUnsupportedValues(t *testing.T) {
	r := &renderer{blobs: BlobHex, funcName: "f"}
	for _, v := range []any{map[string]int{}, struct{}{}, []int{1}, make(chan int)} {
		if _, err := r.expr(v); !errors.Is(err, ErrUnsupportedValue) {
			t.Errorf("expr(%T) error = %v", v, err)
		}
	}
}

func TestParseBlobFormat(t *testing.T) {
	for in, want := range map[string]BlobFormat{"": BlobHex, "HEX": BlobHex, " base64 ": BlobBase64, "escaped": BlobEscaped, "bytes": BlobEscaped} {
		if got, err := ParseBlobFormat(in); err != nil || got != want {
			t.Errorf("ParseBlobFormat(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseBlobFormat("rot13"); !errors.Is(err, ErrBlobFormat) {
		t.Errorf("error = %v", err)
	}
}
