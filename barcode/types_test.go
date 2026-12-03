package barcode_test

import (
	"errors"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

func TestParseType(t *testing.T) {
	tests := map[string]barcode.Type{
		"C128": barcode.Code128, "code128": barcode.Code128, " Code-128 ": barcode.Code128,
		"c128a": barcode.Code128A, "C128B": barcode.Code128B, "c128c": barcode.Code128C,
		"C39": barcode.Code39, "C39+": barcode.Code39Checksum, "c39e": barcode.Code39Ext, "C39E+": barcode.Code39ExtChecksum,
		"c93": barcode.Code93, "C93E": barcode.Code93Ext,
		"EAN13": barcode.EAN13, "ean-13": barcode.EAN13, "ean": barcode.EAN13, "EAN8": barcode.EAN8,
		"UPCA": barcode.UPCA, "upc_a": barcode.UPCA,
		"I25": barcode.ITF, "itf": barcode.ITF, "I25+": barcode.ITFChecksum,
		"S25": barcode.Standard2of5, "S25+": barcode.Standard2of5Checksum,
		"CODABAR": barcode.Codabar, "nw7": barcode.Codabar,
		"QRCODE": barcode.QR, "qr": barcode.QR, "DATAMATRIX": barcode.DataMatrix, "dm": barcode.DataMatrix,
		"PDF417": barcode.PDF417, "aztec": barcode.Aztec,
		"EAN2": barcode.EAN2, "ean-5": barcode.EAN5, "UPCE": barcode.UPCE, "upc_e": barcode.UPCE,
		"MSI": barcode.MSI, "MSI+": barcode.MSIChecksum, "msi_checksum": barcode.MSIChecksum,
		"CODE11": barcode.Code11, "c11": barcode.Code11,
		"PHARMA": barcode.Pharmacode, "pharmacode": barcode.Pharmacode,
		"PHARMA2T": barcode.Pharmacode2Track, "pharmacode-2-track": barcode.Pharmacode2Track,
		"GS1-128": barcode.GS1128, "gs1128": barcode.GS1128, "ean128": barcode.GS1128, "ucc128": barcode.GS1128,
		"POSTNET": barcode.Postnet, "PLANET": barcode.Planet, "RMS4CC": barcode.RMS4CC, "KIX": barcode.KIX, "IMB": barcode.IMB,
	}
	for in, want := range tests {
		got, err := barcode.ParseType(in)
		if err != nil || got != want {
			t.Errorf("ParseType(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestParseTypeUnsupported(t *testing.T) {
	for _, in := range []string{"nonsense", "", "ean9", "code 49"} {
		got, err := barcode.ParseType(in)
		if !errors.Is(err, barcode.ErrUnsupportedType) || got != "" {
			t.Errorf("ParseType(%q) = %q, %v; want ErrUnsupportedType", in, got, err)
		}
	}
}

func TestTypes(t *testing.T) {
	all := barcode.Types()
	if len(all) != 36 {
		t.Fatalf("Types() has %d entries, want 36", len(all))
	}

	seen := map[barcode.Type]bool{}
	for _, typ := range all {
		if !typ.Valid() || seen[typ] {
			t.Errorf("%q is invalid or duplicated", typ)
		}
		seen[typ] = true

		parsed, err := barcode.ParseType(typ.String())
		if err != nil || parsed != typ {
			t.Errorf("ParseType(%q) = %q, %v; the canonical name must round-trip", typ, parsed, err)
		}
		if _, ok := samples()[typ]; !ok {
			t.Errorf("no sample for %q", typ)
		}
	}

	all[0] = "changed"
	if barcode.Types()[0] != barcode.Code128 {
		t.Error("Types() returned shared state")
	}

	for _, typ := range []barcode.Type{barcode.QR, barcode.DataMatrix, barcode.PDF417, barcode.Aztec} {
		if !typ.Is2D() {
			t.Errorf("%q should be 2D", typ)
		}
	}
	if barcode.EAN13.Is2D() || barcode.Type("nope").Valid() {
		t.Error("EAN13 is 1D and \"nope\" is not valid")
	}
}

func TestParseECLevel(t *testing.T) {
	for in, want := range map[string]barcode.ECLevel{"l": barcode.LevelL, "M": barcode.LevelM, " q ": barcode.LevelQ, "h": barcode.LevelH} {
		if got, err := barcode.ParseECLevel(in); err != nil || got != want {
			t.Errorf("ParseECLevel(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := barcode.ParseECLevel("X"); !errors.Is(err, barcode.ErrInvalidOption) {
		t.Errorf("ParseECLevel(X) = %v, want ErrInvalidOption", err)
	}
}

func TestParseColor(t *testing.T) {
	tests := map[string]barcode.Color{
		"#000":      {0, 0, 0, 255},
		"#fff":      {255, 255, 255, 255},
		"#1a2":      {0x11, 0xaa, 0x22, 255},
		"#111827":   {0x11, 0x18, 0x27, 255},
		"111827":    {0x11, 0x18, 0x27, 255},
		" #FFFFFF ": {255, 255, 255, 255},
		"#ffffff00": {255, 255, 255, 0},
		"#11182780": {0x11, 0x18, 0x27, 0x80},
	}
	for in, want := range tests {
		if got, err := barcode.ParseColor(in); err != nil || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	for _, in := range []string{"", "#", "#12", "#12345", "#1234567", "#gggggg", "red", "#12345678a"} {
		if _, err := barcode.ParseColor(in); !errors.Is(err, barcode.ErrInvalidColor) {
			t.Errorf("ParseColor(%q) = %v, want ErrInvalidColor", in, err)
		}
	}

	if s := barcode.MustColor("#abc").String(); s != "#aabbcc" {
		t.Errorf("String() = %q", s)
	}
	if s := barcode.MustColor("#aabbcc80").String(); s != "#aabbcc80" {
		t.Errorf("String() = %q", s)
	}
	if barcode.Black().String() != "#000000" || barcode.White().String() != "#ffffff" || barcode.Transparent().A != 0 {
		t.Error("named colors are wrong")
	}
	if barcode.RGB(1, 2, 3) != (barcode.Color{1, 2, 3, 255}) {
		t.Error("RGB is not opaque")
	}

	defer func() {
		if recover() == nil {
			t.Error("MustColor did not panic on a bad color")
		}
	}()
	barcode.MustColor("nope")
}
