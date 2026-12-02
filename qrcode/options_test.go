package qrcode_test

import (
	"errors"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/qrcode"
)

func TestParseColor(t *testing.T) {
	tests := []struct {
		in   string
		want qrcode.Color
	}{
		{"#000", qrcode.Black},
		{"#fff", qrcode.White},
		{"0af", qrcode.RGB(0, 170, 255)},
		{" #1D4ED8 ", qrcode.RGB(0x1d, 0x4e, 0xd8)},
		{"#ffffff00", qrcode.Transparent},
		{"#11223380", qrcode.RGBA(0x11, 0x22, 0x33, 0x80)},
	}

	for _, tt := range tests {
		got, err := qrcode.ParseColor(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}

	for _, in := range []string{"", "#", "#12", "#12345", "#1234567", "#ggg", "red", "#12345678a"} {
		if _, err := qrcode.ParseColor(in); !errors.Is(err, qrcode.ErrInvalidColor) {
			t.Errorf("ParseColor(%q): got %v, want ErrInvalidColor", in, err)
		}
	}
}

func TestColorComponentsAndString(t *testing.T) {
	c := qrcode.RGBA(1, 2, 3, 4)
	if c.R() != 1 || c.G() != 2 || c.B() != 3 || c.A() != 4 {
		t.Errorf("components = %d %d %d %d", c.R(), c.G(), c.B(), c.A())
	}

	if qrcode.Black.String() != "#000000" || c.String() != "#01020304" || qrcode.Transparent.String() != "#ffffff00" {
		t.Errorf("String: %s %s %s", qrcode.Black, c, qrcode.Transparent)
	}

	back, err := qrcode.ParseColor(c.String())
	if err != nil || back != c {
		t.Errorf("String should parse back, got %v (%v)", back, err)
	}
}

func TestParseOptions(t *testing.T) {
	levels := map[string]qrcode.ErrorCorrection{
		"L": qrcode.Low, "m": qrcode.Medium, " Q ": qrcode.Quartile, "h": qrcode.High,
		"low": qrcode.Low, "Medium": qrcode.Medium, "QUARTILE": qrcode.Quartile, "high": qrcode.High,
	}
	for in, want := range levels {
		if got, err := qrcode.ParseErrorCorrection(in); err != nil || got != want {
			t.Errorf("ParseErrorCorrection(%q) = %v, %v", in, got, err)
		}
	}

	styles := map[string]qrcode.Style{"square": qrcode.StyleSquare, "Dot": qrcode.StyleDot}
	for in, want := range styles {
		if got, err := qrcode.ParseStyle(in); err != nil || got != want {
			t.Errorf("ParseStyle(%q) = %v, %v", in, got, err)
		}
	}

	encodings := map[string]qrcode.Encoding{
		"UTF-8": qrcode.EncodingUTF8, "utf8": qrcode.EncodingUTF8,
		"ISO-8859-1": qrcode.EncodingISO88591, "latin1": qrcode.EncodingISO88591, "iso_8859_1": qrcode.EncodingISO88591,
		"ascii": qrcode.EncodingASCII, "US-ASCII": qrcode.EncodingASCII,
	}
	for in, want := range encodings {
		if got, err := qrcode.ParseEncoding(in); err != nil || got != want {
			t.Errorf("ParseEncoding(%q) = %v, %v", in, got, err)
		}
	}

	formats := map[string]qrcode.Format{"svg": qrcode.FormatSVG, "PNG": qrcode.FormatPNG}
	for in, want := range formats {
		if got, err := qrcode.ParseFormat(in); err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %v, %v", in, got, err)
		}
	}

	for name, parse := range map[string]func(string) error{
		"level":    func(s string) error { _, err := qrcode.ParseErrorCorrection(s); return err },
		"style":    func(s string) error { _, err := qrcode.ParseStyle(s); return err },
		"encoding": func(s string) error { _, err := qrcode.ParseEncoding(s); return err },
		"format":   func(s string) error { _, err := qrcode.ParseFormat(s); return err },
	} {
		if err := parse("nope"); !errors.Is(err, qrcode.ErrInvalidOption) {
			t.Errorf("%s: got %v, want ErrInvalidOption", name, err)
		}
	}
}

func TestOptionStringsRoundTrip(t *testing.T) {
	for _, l := range []qrcode.ErrorCorrection{qrcode.Low, qrcode.Medium, qrcode.Quartile, qrcode.High} {
		if got, _ := qrcode.ParseErrorCorrection(l.String()); got != l {
			t.Errorf("level %v does not round trip", l)
		}
	}
	for _, s := range []qrcode.Style{qrcode.StyleSquare, qrcode.StyleDot} {
		if got, _ := qrcode.ParseStyle(s.String()); got != s {
			t.Errorf("style %v does not round trip", s)
		}
	}
	for _, e := range []qrcode.Encoding{qrcode.EncodingUTF8, qrcode.EncodingISO88591, qrcode.EncodingASCII} {
		if got, _ := qrcode.ParseEncoding(e.String()); got != e {
			t.Errorf("encoding %v does not round trip", e)
		}
	}
	for _, f := range []qrcode.Format{qrcode.FormatSVG, qrcode.FormatPNG} {
		if got, _ := qrcode.ParseFormat(f.String()); got != f {
			t.Errorf("format %v does not round trip", f)
		}
	}

	if qrcode.ErrorCorrection(9).String() == "" || qrcode.Style(9).String() == "" ||
		qrcode.Encoding(9).String() == "" || qrcode.Format(9).String() == "" {
		t.Error("unknown values should still print something")
	}
}
