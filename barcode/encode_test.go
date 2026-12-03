package barcode_test

import (
	"errors"
	"strings"
	"testing"

	lib "github.com/boombuler/barcode"
	"github.com/boombuler/barcode/pdf417"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

func TestEncodeEveryType(t *testing.T) {
	for typ, data := range samples() {
		e := mustEncode(t, barcode.New(typ), data)
		if e.Type() != typ || e.Width() == 0 || e.Height() == 0 {
			t.Errorf("%s: type %q, %d x %d", typ, e.Type(), e.Width(), e.Height())
		}
		if typ.Is2D() {
			if e.Text() != "" || e.Height() < 8 {
				t.Errorf("%s: text %q, %d rows", typ, e.Text(), e.Height())
			}
		} else if e.Height() != 1 || e.Text() == "" && typ != barcode.IMB {
			t.Errorf("%s: 1D code needs one row and a text, got %d rows, %q", typ, e.Height(), e.Text())
		}
		if e.Dark(-1, 0) || e.Dark(0, -1) || e.Dark(e.Width(), 0) || e.Dark(0, e.Height()) {
			t.Errorf("%s: Dark must be false out of range", typ)
		}
	}
}

func TestOneDimensionalCodesStartAndEndWithABar(t *testing.T) {
	for typ, data := range samples() {
		if typ.Is2D() {
			continue
		}
		m := modules(mustEncode(t, barcode.New(typ), data))
		if !strings.HasPrefix(m, "1") || !strings.HasSuffix(m, "1") && typ != barcode.Code93 && typ != barcode.Code93Ext {
			t.Errorf("%s: pattern %s does not start and end with a bar", typ, m)
		}
	}
}

func TestEAN13(t *testing.T) {
	e := mustEncode(t, barcode.New(barcode.EAN13), "4006381333931")
	m := modules(e)

	if len(m) != 95 || m[:3] != "101" || m[45:50] != "01010" || m[92:] != "101" {
		t.Fatalf("EAN-13 structure is wrong: %s", m)
	}
	if e.Text() != "4006381333931" {
		t.Errorf("text = %q", e.Text())
	}

	// Without the check digit the same code comes out, with the digit computed.
	short := mustEncode(t, barcode.New(barcode.EAN13), "400638133393")
	if modules(short) != m || short.Text() != "4006381333931" {
		t.Errorf("a missing check digit must be computed: %q", short.Text())
	}
}

func TestEAN8(t *testing.T) {
	e := mustEncode(t, barcode.New(barcode.EAN8), "9638507")
	if m := modules(e); len(m) != 67 || m[:3] != "101" || m[31:36] != "01010" || m[64:] != "101" {
		t.Errorf("EAN-8 structure is wrong: %s", m)
	}
	if e.Text() != "96385074" {
		t.Errorf("text = %q, want the computed check digit 4", e.Text())
	}
	if modules(mustEncode(t, barcode.New(barcode.EAN8), "96385074")) != modules(e) {
		t.Error("with and without the check digit must match")
	}
}

func TestUPCAIsEAN13WithLeadingZero(t *testing.T) {
	upc := mustEncode(t, barcode.New(barcode.UPCA), "03600029145")
	ean := mustEncode(t, barcode.New(barcode.EAN13), "0036000291452")

	if modules(upc) != modules(ean) {
		t.Error("UPC-A bars must equal EAN-13 with a leading zero")
	}
	if upc.Text() != "036000291452" {
		t.Errorf("text = %q, want the 12 digit UPC with check digit 2", upc.Text())
	}
	if modules(mustEncode(t, barcode.New(barcode.UPCA), "036000291452")) != modules(upc) {
		t.Error("with and without the check digit must match")
	}
}

func TestCheckDigits(t *testing.T) {
	// GS1 check digits of well known codes.
	for in, want := range map[string]string{
		"400638133393": "4006381333931",
		"036000291452": "036000291452",
		"590123412345": "5901234123457",
	} {
		base := barcode.EAN13
		if len(in) == 12 && in[0] == '0' {
			base = barcode.UPCA
			in = in[:11]
		}
		if got := mustEncode(t, barcode.New(base), in).Text(); got != want {
			t.Errorf("%s %q: text %q, want %q", base, in, got, want)
		}
	}

	if got := mustEncode(t, barcode.New(barcode.ITFChecksum), "1234567").Text(); got != "12345670" {
		t.Errorf("I25+ text = %q, want 12345670", got)
	}
	if got := mustEncode(t, barcode.New(barcode.Standard2of5Checksum), "1234567").Text(); got != "12345670" {
		t.Errorf("S25+ text = %q, want 12345670", got)
	}
	// I25+ equals I25 of the data with the check digit.
	if modules(mustEncode(t, barcode.New(barcode.ITFChecksum), "1234567")) != modules(mustEncode(t, barcode.New(barcode.ITF), "12345670")) {
		t.Error("I25+ must encode the data plus its check digit")
	}
}

func TestCode128(t *testing.T) {
	// 11 modules per symbol: start, one per character (digit pairs in set C
	// take one), check, stop (13 modules).
	e := mustEncode(t, barcode.New(barcode.Code128), "1234")
	if want := 11*(1+2+1) + 13; e.Width() != want { // start C, two pairs, check, stop
		t.Errorf("width = %d, want %d", e.Width(), want)
	}
	if e.Text() != "1234" {
		t.Errorf("text = %q", e.Text())
	}

	e = mustEncode(t, barcode.New(barcode.Code128), "a\tb")
	if e.Text() != "ab" {
		t.Errorf("control characters must not appear in the text, got %q", e.Text())
	}

	// 80 characters fit, 81 do not.
	mustEncode(t, barcode.New(barcode.Code128), strings.Repeat("A", 80))
	err := barcode.New(barcode.Code128).Validate(strings.Repeat("A", 81))
	if !errors.Is(err, barcode.ErrInvalidLength) {
		t.Errorf("81 characters: %v, want ErrInvalidLength", err)
	}
}

func TestCode39(t *testing.T) {
	e := mustEncode(t, barcode.New(barcode.Code39), "ab-1")
	if e.Text() != "AB-1" {
		t.Errorf("lowercase must be uppercased, got %q", e.Text())
	}
	// 12 modules per character, 1 gap between: (4+2) characters * 12 + 5 gaps.
	if want := 6*12 + 5; e.Width() != want {
		t.Errorf("width = %d, want %d", e.Width(), want)
	}
	// The check character adds one more.
	if got := mustEncode(t, barcode.New(barcode.Code39Checksum), "ab-1").Width(); got != e.Width()+13 {
		t.Errorf("C39+ width = %d, want %d", got, e.Width()+13)
	}
	// Extended keeps case and encodes characters like "a" as a pair.
	ext := mustEncode(t, barcode.New(barcode.Code39Ext), "ab")
	if ext.Text() != "ab" || ext.Width() != 6*12+5 {
		t.Errorf("C39E: text %q width %d", ext.Text(), ext.Width())
	}
}

func TestCode93(t *testing.T) {
	// 9 modules per symbol: start, data, 2 checks, stop, plus the final bar.
	e := mustEncode(t, barcode.New(barcode.Code93), "ab")
	if want := 9*(1+2+2+1) + 1; e.Width() != want || e.Text() != "AB" {
		t.Errorf("width = %d (want %d), text %q", e.Width(), want, e.Text())
	}
}

func TestCodabar(t *testing.T) {
	plain := mustEncode(t, barcode.New(barcode.Codabar), "40156")
	if plain.Text() != "A40156A" {
		t.Errorf("start and stop characters default to A, got %q", plain.Text())
	}
	guarded := mustEncode(t, barcode.New(barcode.Codabar), "b40156c")
	if guarded.Text() != "B40156C" {
		t.Errorf("text = %q", guarded.Text())
	}
	if modules(mustEncode(t, barcode.New(barcode.Codabar), "A40156A")) != modules(plain) {
		t.Error("explicit A guards must match the default")
	}
}

func TestInterleaved2of5(t *testing.T) {
	// 4 start modules, 9 per digit (two wide and three narrow elements), 5 stop.
	e := mustEncode(t, barcode.New(barcode.ITF), "1234")
	if want := 4 + 4*9 + 5; e.Width() != want {
		t.Errorf("width = %d, want %d", e.Width(), want)
	}
}

func TestInvalidData(t *testing.T) {
	tests := []struct {
		name string
		typ  barcode.Type
		data string
		is   error
		pos  int
	}{
		{"empty", barcode.Code128, "", barcode.ErrInvalidLength, -1},
		{"empty qr", barcode.QR, "", barcode.ErrInvalidLength, -1},
		{"c128 non ascii", barcode.Code128, "abcé", barcode.ErrInvalidCharacter, 3},
		{"c128a lowercase", barcode.Code128A, "ABc", barcode.ErrInvalidCharacter, 2},
		{"c128b control", barcode.Code128B, "ab\n", barcode.ErrInvalidCharacter, 2},
		{"c128c letter", barcode.Code128C, "12ab", barcode.ErrInvalidCharacter, 2},
		{"c128c odd", barcode.Code128C, "123", barcode.ErrInvalidLength, -1},
		{"c39 symbol", barcode.Code39, "AB_C", barcode.ErrInvalidCharacter, 2},
		{"c39 star", barcode.Code39, "A*B", barcode.ErrInvalidCharacter, 1},
		{"c39+ symbol", barcode.Code39Checksum, "a@", barcode.ErrInvalidCharacter, 1},
		{"c39e non ascii", barcode.Code39Ext, "ü", barcode.ErrInvalidCharacter, 0},
		{"c93 lowercase symbol", barcode.Code93, "A#", barcode.ErrInvalidCharacter, 1},
		{"c93e non ascii", barcode.Code93Ext, "ñ", barcode.ErrInvalidCharacter, 0},
		{"ean13 letter", barcode.EAN13, "40063813339x", barcode.ErrInvalidCharacter, 11},
		{"ean13 short", barcode.EAN13, "12345", barcode.ErrInvalidLength, -1},
		{"ean13 long", barcode.EAN13, "12345678901234", barcode.ErrInvalidLength, -1},
		{"ean13 checksum", barcode.EAN13, "4006381333932", barcode.ErrChecksum, -1},
		{"ean8 checksum", barcode.EAN8, "96385075", barcode.ErrChecksum, -1},
		{"ean8 length", barcode.EAN8, "123456", barcode.ErrInvalidLength, -1},
		{"upca checksum", barcode.UPCA, "036000291453", barcode.ErrChecksum, -1},
		{"upca length", barcode.UPCA, "0360002914", barcode.ErrInvalidLength, -1},
		{"i25 odd", barcode.ITF, "123", barcode.ErrInvalidLength, -1},
		{"i25 letter", barcode.ITF, "12a4", barcode.ErrInvalidCharacter, 2},
		{"i25+ even", barcode.ITFChecksum, "1234", barcode.ErrInvalidLength, -1},
		{"s25 letter", barcode.Standard2of5, "1a", barcode.ErrInvalidCharacter, 1},
		{"s25+ letter", barcode.Standard2of5Checksum, "x", barcode.ErrInvalidCharacter, 0},
		{"codabar letter", barcode.Codabar, "12E4", barcode.ErrInvalidCharacter, 2},
		{"codabar guard inside", barcode.Codabar, "A1A1A", barcode.ErrInvalidCharacter, 2},
		{"codabar lone guard", barcode.Codabar, "A", barcode.ErrInvalidCharacter, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := barcode.New(tc.typ).Encode(tc.data)
			if !errors.Is(err, barcode.ErrInvalidData) || !errors.Is(err, tc.is) {
				t.Fatalf("error = %v, want ErrInvalidData and %v", err, tc.is)
			}

			var de *barcode.DataError
			if !errors.As(err, &de) {
				t.Fatalf("%T is not a *DataError", err)
			}
			if de.Type != tc.typ || de.Position != tc.pos || de.Reason == "" || !de.Permanent() {
				t.Errorf("DataError = %+v", de)
			}
			if !strings.Contains(err.Error(), string(tc.typ)) {
				t.Errorf("message %q does not name the type", err)
			}

			if verr := barcode.Validate(tc.typ, tc.data); verr == nil || verr.Error() != err.Error() {
				t.Errorf("Validate = %v, want the same error", verr)
			}
		})
	}
}

func TestChecksumErrorMessage(t *testing.T) {
	err := barcode.Validate(barcode.EAN13, "4006381333932")
	if want := "barcode: EAN13: check digit is 2, expected 1"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestLibraryErrorIsWrapped(t *testing.T) {
	// More data than any QR code holds: the library refuses, the error wraps
	// both ErrInvalidData and the library's own error.
	err := barcode.Validate(barcode.QR, strings.Repeat("x", 10000))

	var de *barcode.DataError
	if !errors.Is(err, barcode.ErrInvalidData) || !errors.As(err, &de) || de.Err == nil {
		t.Fatalf("error = %v (%+v), want ErrInvalidData wrapping the library error", err, de)
	}
	if !errors.Is(err, de.Err) {
		t.Error("errors.Is must reach the library error")
	}

	for _, typ := range []barcode.Type{barcode.DataMatrix, barcode.PDF417, barcode.Aztec} {
		huge := strings.Repeat("y", 100000)
		if err := barcode.Validate(typ, huge); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("%s with 100000 characters: %v, want ErrInvalidData", typ, err)
		}
	}
}

func TestUnsupportedType(t *testing.T) {
	for _, g := range []barcode.Generator{barcode.New("NOPE"), barcode.New(""), {}} {
		if _, err := g.Encode("12345670"); !errors.Is(err, barcode.ErrUnsupportedType) {
			t.Errorf("Encode with type %q: %v, want ErrUnsupportedType", g.BarcodeType(), err)
		}
		if _, err := g.SVG("1"); !errors.Is(err, barcode.ErrUnsupportedType) {
			t.Errorf("SVG with type %q: %v", g.BarcodeType(), err)
		}
	}
	if err := barcode.New("x").Type(barcode.EAN13).Validate("4006381333931"); err != nil {
		t.Errorf("Type() must replace the type: %v", err)
	}
}

func TestQROptions(t *testing.T) {
	data := strings.Repeat("level test ", 5)
	low := mustEncode(t, barcode.New(barcode.QR).ErrorCorrection(barcode.LevelL), data)
	high := mustEncode(t, barcode.New(barcode.QR).ErrorCorrection(barcode.LevelH), data)
	def := mustEncode(t, barcode.New(barcode.QR), data)

	if high.Width() <= low.Width() {
		t.Errorf("level H (%d) must be bigger than level L (%d) for the same data", high.Width(), low.Width())
	}
	if def.Width() != mustEncode(t, barcode.New(barcode.QR).ErrorCorrection(barcode.LevelM), data).Width() {
		t.Error("the default level must be M")
	}
	if e := mustEncode(t, barcode.New(barcode.QR), "1"); e.Width() != e.Height() || e.Width() != 21 {
		t.Errorf("a tiny QR code is 21 x 21, got %d x %d", e.Width(), e.Height())
	}
	// Finder pattern: the top left corner is a 7 module dark ring.
	if q := mustEncode(t, barcode.New(barcode.QR), "1"); !q.Dark(0, 0) || !q.Dark(6, 0) || !q.Dark(0, 6) || q.Dark(1, 1) || !q.Dark(2, 2) {
		t.Error("the QR finder pattern is missing")
	}

	if _, err := barcode.New(barcode.QR).ErrorCorrection("X").Encode("1"); !errors.Is(err, barcode.ErrInvalidOption) {
		t.Errorf("unknown level: %v, want ErrInvalidOption", err)
	}
}

func TestPDF417Options(t *testing.T) {
	low := mustEncode(t, barcode.New(barcode.PDF417).Security(0), strings.Repeat("a", 60))
	high := mustEncode(t, barcode.New(barcode.PDF417).Security(8), strings.Repeat("a", 60))
	if high.Width()*high.Height() <= low.Width()*low.Height() {
		t.Error("a higher security level must make the code bigger")
	}
	for _, level := range []int{-1, 9, 300} {
		if _, err := barcode.New(barcode.PDF417).Security(level).Encode("x"); !errors.Is(err, barcode.ErrInvalidOption) {
			t.Errorf("Security(%d): %v, want ErrInvalidOption", level, err)
		}
	}
}

// TestPDF417RowsMatchTheLibrary pins the assumption that the library draws each
// PDF417 row twice, so that a library upgrade that changes it fails here.
func TestPDF417RowsMatchTheLibrary(t *testing.T) {
	var bc lib.Barcode
	bc, err := pdf417.Encode("row check", 4)
	if err != nil {
		t.Fatal(err)
	}
	b := bc.Bounds()
	if b.Dy()%2 != 0 {
		t.Fatalf("the library draws %d rows", b.Dy())
	}
	for y := 0; y < b.Dy(); y += 2 {
		for x := 0; x < b.Dx(); x++ {
			r1, _, _, _ := bc.At(x, y).RGBA()
			r2, _, _, _ := bc.At(x, y+1).RGBA()
			if r1 != r2 {
				t.Fatalf("rows %d and %d differ at column %d", y, y+1, x)
			}
		}
	}

	e := mustEncode(t, barcode.New(barcode.PDF417), "row check")
	if e.Height() != b.Dy()/2 || e.Width() != b.Dx() {
		t.Errorf("encoded %d x %d, library %d x %d", e.Width(), e.Height(), b.Dx(), b.Dy())
	}
}
