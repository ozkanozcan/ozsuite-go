package barcode_test

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

// Number sets A and B of UPC/EAN, from ISO/IEC 15420.
var (
	digitsA = [10]string{"0001101", "0011001", "0010011", "0111101", "0100011", "0110001", "0101111", "0111011", "0110111", "0001011"}
	digitsB = [10]string{"0100111", "0110011", "0011011", "0100001", "0011101", "0111001", "0000101", "0010001", "0001001", "0010111"}
)

func pat(parts ...string) string { return strings.Join(parts, "") }

func modulesOf(t *testing.T, typ barcode.Type, data string) string {
	t.Helper()

	return modules(mustEncode(t, barcode.New(typ), data))
}

func textOf(t *testing.T, typ barcode.Type, data string) string {
	t.Helper()

	return mustEncode(t, barcode.New(typ), data).Text()
}

func TestEANSupplements(t *testing.T) {
	// EAN-2 parity follows the value modulo 4.
	for data, want := range map[string]string{
		"05": pat("1011", digitsA[0], "01", digitsB[5]),
		"12": pat("1011", digitsA[1], "01", digitsA[2]),
		"23": pat("1011", digitsB[2], "01", digitsB[3]),
		"30": pat("1011", digitsB[3], "01", digitsA[0]),
	} {
		if got := modulesOf(t, barcode.EAN2, data); got != want {
			t.Errorf("EAN2 %s = %s, want %s", data, got, want)
		}
	}

	// 52495: 3 * (5 + 4 + 5) + 9 * (2 + 9) = 141, check value 1, parity BABAA.
	want := pat("1011", digitsB[5], "01", digitsA[2], "01", digitsB[4], "01", digitsA[9], "01", digitsA[5])
	if got := modulesOf(t, barcode.EAN5, "52495"); got != want || len(got) != 47 {
		t.Errorf("EAN5 52495 = %s (%d modules)", got, len(got))
	}
	// 90000: check value 7, parity ABABA.
	want = pat("1011", digitsA[9], "01", digitsB[0], "01", digitsA[0], "01", digitsB[0], "01", digitsA[0])
	if got := modulesOf(t, barcode.EAN5, "90000"); got != want {
		t.Errorf("EAN5 90000 = %s, want %s", got, want)
	}

	for _, c := range []struct {
		typ  barcode.Type
		data string
	}{{barcode.EAN2, "123"}, {barcode.EAN5, "1234"}, {barcode.EAN5, ""}} {
		if err := barcode.Validate(c.typ, c.data); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("%s %q: %v", c.typ, c.data, err)
		}
	}
	var de *barcode.DataError
	err := barcode.Validate(barcode.EAN2, "1x")
	if !errors.Is(err, barcode.ErrInvalidCharacter) || !errors.As(err, &de) || de.Position != 1 {
		t.Errorf("EAN2 1x: %v", err)
	}
}

func TestUPCE(t *testing.T) {
	// 04252614 is the UPC-E of the UPC-A 042100005264.
	for _, data := range []string{"042100005264", "04210000526", "0425261", "04252614"} {
		if got := textOf(t, barcode.UPCE, data); got != "04252614" {
			t.Errorf("UPCE %s text = %s", data, got)
		}
	}
	// 0 123456 expands to 012345000065, check digit 5.
	if textOf(t, barcode.UPCE, "0123456") != "01234565" || textOf(t, barcode.UPCE, "123456") != "01234565" {
		t.Error("UPCE 0123456 must have the check digit 5")
	}

	// Number system 0, check digit 4: parity B A B B A A.
	want := pat("101", digitsB[4], digitsA[2], digitsB[5], digitsB[2], digitsA[6], digitsA[1], "010101")
	if got := modulesOf(t, barcode.UPCE, "0425261"); got != want || len(got) != 51 {
		t.Errorf("UPCE 0425261 = %s", got)
	}

	// Number system 1 flips the parity of the system 0 symbol with the same check digit.
	e := mustEncode(t, barcode.New(barcode.UPCE), "1425261")
	check := int(e.Text()[7] - '0')
	parity := [10]string{"BBBAAA", "BBABAA", "BBAABA", "BBAAAB", "BABBAA", "BAABBA", "BAAABB", "BABABA", "BABAAB", "BAABAB"}[check]
	var flipped strings.Builder
	for i, d := range []int{4, 2, 5, 2, 6, 1} {
		if parity[i] == 'A' {
			flipped.WriteString(digitsB[d])
		} else {
			flipped.WriteString(digitsA[d])
		}
	}
	if got := modules(e); got != pat("101", flipped.String(), "010101") {
		t.Errorf("UPCE 1425261 = %s", got)
	}

	err := barcode.Validate(barcode.UPCE, "04252615")
	if !errors.Is(err, barcode.ErrChecksum) {
		t.Errorf("wrong check digit: %v", err)
	}
	for _, data := range []string{"012345678905", "2425261", "12345", "04252a1"} {
		if err := barcode.Validate(barcode.UPCE, data); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("UPCE %q: %v, want ErrInvalidData", data, err)
		}
	}
}

func TestMSI(t *testing.T) {
	// Start 110, digit 1 is 0001, stop 1001.
	if got := modulesOf(t, barcode.MSI, "1"); got != "110"+"100100100110"+"1001" {
		t.Errorf("MSI 1 = %s", got)
	}
	if got := modulesOf(t, barcode.MSI, "9"); got != "110"+"110100100110"+"1001" {
		t.Errorf("MSI 9 = %s", got)
	}
	if got := len(modulesOf(t, barcode.MSI, "1234567")); got != 3+7*12+4 {
		t.Errorf("MSI 1234567 has %d modules", got)
	}

	// IBM weights 2..7 from the right: 1234567 -> 106 mod 11 = 7 -> check 4.
	if textOf(t, barcode.MSIChecksum, "1234567") != "12345674" {
		t.Error("MSI+ 1234567 must be 12345674")
	}
	if modulesOf(t, barcode.MSIChecksum, "1234567") != modulesOf(t, barcode.MSI, "12345674") {
		t.Error("MSI+ must equal MSI with the digit appended")
	}
	// A check value of 10 is written as two digits: 6 -> 12 mod 11 = 1 -> 10.
	if textOf(t, barcode.MSIChecksum, "6") != "610" {
		t.Error("MSI+ 6 must be 610")
	}
	// The weights wrap after 7.
	if textOf(t, barcode.MSIChecksum, "12345678") != "123456785" {
		t.Error("MSI+ 12345678 must be 123456785")
	}
	if err := barcode.Validate(barcode.MSI, "12a"); !errors.Is(err, barcode.ErrInvalidCharacter) {
		t.Errorf("MSI 12a: %v", err)
	}
}

func TestCode11(t *testing.T) {
	// C = (5 + 8 + 30 + 12 + 10 + 6) mod 11 = 5, no K below 10 characters.
	if textOf(t, barcode.Code11, "123-45") != "123-455" {
		t.Errorf("Code11 123-45 = %s", textOf(t, barcode.Code11, "123-45"))
	}
	// 1234567890: C = 210 mod 11 = 1, K = 229 mod 11 = 9.
	if textOf(t, barcode.Code11, "1234567890") != "123456789019" {
		t.Errorf("Code11 1234567890 = %s", textOf(t, barcode.Code11, "1234567890"))
	}
	if textOf(t, barcode.Code11, "-") != "--" {
		t.Errorf("Code11 - = %s", textOf(t, barcode.Code11, "-"))
	}

	// "0": start, 0, check 0, stop; every character is followed by a narrow space.
	widths := []int{1, 1, 2, 2, 1, 1}
	for range 2 {
		widths = append(widths, 1, 1, 1, 1, 2, 1)
	}
	widths = append(widths, 1, 1, 2, 2, 1)
	var want strings.Builder
	for i, w := range widths {
		want.WriteString(strings.Repeat(map[bool]string{true: "1", false: "0"}[i%2 == 0], w))
	}
	if got := modulesOf(t, barcode.Code11, "0"); got != want.String() {
		t.Errorf("Code11 0 = %s, want %s", got, want.String())
	}

	if err := barcode.Validate(barcode.Code11, "12A"); !errors.Is(err, barcode.ErrInvalidCharacter) {
		t.Errorf("Code11 12A: %v", err)
	}
}

func TestPharmacode(t *testing.T) {
	for data, want := range map[string]string{"3": "1001", "4": "100111", "7": "1001001", "5": "111001"} {
		if got := modulesOf(t, barcode.Pharmacode, data); got != want {
			t.Errorf("PHARMA %s = %s, want %s", data, got, want)
		}
	}
	// 131070 is sixteen wide bars.
	if got := len(modulesOf(t, barcode.Pharmacode, "131070")); got != 16*3+15*2 {
		t.Errorf("PHARMA 131070 has %d modules", got)
	}
	for _, data := range []string{"0", "2", "131071", "x", "1234567890"} {
		if err := barcode.Validate(barcode.Pharmacode, data); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("PHARMA %q: %v", data, err)
		}
	}

	// Two-track: bijective base three, 4 = two lower bars.
	if got := len(modulesOf(t, barcode.Pharmacode2Track, "4")); got != 3 {
		t.Errorf("PHARMA2T 4 has %d modules", got)
	}
	if got := len(modulesOf(t, barcode.Pharmacode2Track, "64570080")); got != 31 {
		t.Errorf("PHARMA2T 64570080 has %d modules", got)
	}
	for _, data := range []string{"3", "64570081", "x"} {
		if err := barcode.Validate(barcode.Pharmacode2Track, data); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("PHARMA2T %q: %v", data, err)
		}
	}
}

func TestPostal(t *testing.T) {
	// 55555 has digit sum 25 and check digit 5; frame + 6 digits * 5 bars + frame = 32 bars.
	zip := mustEncode(t, barcode.New(barcode.Postnet), "55555")
	if zip.Text() != "555555" || zip.Width() != 63 {
		t.Errorf("POSTNET 55555: text %s, %d modules", zip.Text(), zip.Width())
	}
	if textOf(t, barcode.Postnet, "123456789") != "1234567895" || textOf(t, barcode.Planet, "12345678901") != "123456789014" {
		t.Error("POSTNET and PLANET must append the check digit")
	}
	// PLANET is the inverse of POSTNET: same bars, other heights.
	a, b := mustEncode(t, barcode.New(barcode.Postnet), "5"), mustEncode(t, barcode.New(barcode.Planet), "5")
	if modules(a) != modules(b) {
		t.Error("POSTNET and PLANET bars must sit at the same positions")
	}
	svgA, _ := barcode.New(barcode.Postnet).SVG("5")
	svgB, _ := barcode.New(barcode.Planet).SVG("5")
	if svgA == svgB {
		t.Error("PLANET must draw the inverse heights")
	}

	for _, c := range []struct {
		typ  barcode.Type
		data string
	}{
		{barcode.Postnet, "12a45"}, {barcode.RMS4CC, "AB-1"}, {barcode.KIX, "12-3"}, {barcode.IMB, "1234"},
		{barcode.IMB, "05234567094987654321"}, {barcode.IMB, "01234567094987654321-123"},
		{barcode.IMB, "0123456709498765432x"}, {barcode.IMB, "01234567094987654321-12x45"},
	} {
		if err := barcode.Validate(c.typ, c.data); !errors.Is(err, barcode.ErrInvalidData) {
			t.Errorf("%s %q: %v", c.typ, c.data, err)
		}
	}
}

func TestPostalBarHeightsInSVG(t *testing.T) {
	// 5: frame, 5 (short tall short tall short), check 5, frame = 12 bars.
	svg, err := barcode.New(barcode.Postnet).Height(24).ModuleWidth(1).QuietZone(0).SVG("5")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(svg, "M"); got != 12 {
		t.Errorf("%d bars, want 12:\n%s", got, svg)
	}
	// Tall bars span the full height, short bars the lower 7 twelfths: 24 * 7 / 12 = 14.
	for _, want := range []string{"M0,0h1v24h-1z", "M2,14h1v10h-1z"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %s:\n%s", want, svg)
		}
	}

	svg, err = barcode.New(barcode.IMB).Height(36).ModuleWidth(1).QuietZone(0).SVG("01234567094987654321-01234567891")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(svg, "M") != 65 || strings.Contains(svg, "<text") {
		t.Errorf("IMB must draw 65 bars and no text:\n%s", svg)
	}
}

var barPath = regexp.MustCompile(`M(\d+),(\d+)h(\d+)v(\d+)h-\d+z`)

// barLetters reads the bars of a four-state SVG drawn with the given bar
// height: T tracker, A ascender, D descender, F full.
func barLetters(t *testing.T, svg string, height int) string {
	t.Helper()

	var out strings.Builder
	for _, m := range barPath.FindAllStringSubmatch(svg, -1) {
		top, h := m[2], m[4]
		switch {
		case top == "4" && h == "4":
			out.WriteByte('T')
		case top == "0" && h == "8":
			out.WriteByte('A')
		case top == "4" && h == "8":
			out.WriteByte('D')
		case top == "0" && h == fmt.Sprint(height):
			out.WriteByte('F')
		default:
			t.Fatalf("unknown bar %q", m[0])
		}
	}

	return out.String()
}

func TestRoyalMail(t *testing.T) {
	// Royal Mail table: 0 TTFF, 1 TDAF, I ATDF, U AADD, Z FFTT. The bar heights are seen
	// through a one-character KIX code: bars are (tracker 4..8, ascender 0..8, descender 4..12, full 0..12).
	for char, want := range map[string]string{"0": "TTFF", "1": "TDAF", "I": "ATDF", "U": "AADD", "Z": "FFTT"} {
		svg, err := barcode.New(barcode.KIX).Height(12).ModuleWidth(1).QuietZone(0).SVG(char)
		if err != nil {
			t.Fatal(err)
		}
		got := barLetters(t, svg, 12)
		if got != want {
			t.Errorf("KIX %s = %s, want %s", char, got, want)
		}
	}

	// BX1 1LT with delivery point suffix 1A has the check character I.
	if got := textOf(t, barcode.RMS4CC, "bx11lt1a"); got != "BX11LT1AI" {
		t.Errorf("RMS4CC text = %s", got)
	}
	// 9 characters * 4 bars + start + stop = 38 bars, 75 modules; KIX 8 * 4 = 32 bars, 63 modules.
	if mustEncode(t, barcode.New(barcode.RMS4CC), "BX11LT1A").Width() != 75 || mustEncode(t, barcode.New(barcode.KIX), "1231FZ13").Width() != 63 {
		t.Error("wrong number of Royal Mail bars")
	}
}

// TestIntelligentMailExample uses the worked example of USPS-B-3200: barcode
// identifier 01, service type 234, mailer ID 567094, serial 987654321 and
// routing code 01234567891.
func TestIntelligentMailExample(t *testing.T) {
	const want = "AADTFFDFTDADTAADAATFDTDDAAADDTDTTDAFADADDDTFFFDDTTTADFAAADFTDAADA"

	svg, err := barcode.New(barcode.IMB).Height(12).ModuleWidth(1).QuietZone(0).SVG("01234567094987654321-01234567891")
	if err != nil {
		t.Fatal(err)
	}
	got := barLetters(t, svg, 12)
	if got != want {
		t.Errorf("IMB bars = %s, want %s", got, want)
	}

	// Without a routing code there are still 65 bars and 129 modules.
	if e := mustEncode(t, barcode.New(barcode.IMB), "01234567094987654321"); e.Width() != 129 {
		t.Errorf("IMB without routing code has %d modules", e.Width())
	}
}

func TestGS1128(t *testing.T) {
	e := mustEncode(t, barcode.New(barcode.GS1128), "(01)09501101530003(17)140704(10)AB-123")
	if e.Text() != "(01)09501101530003(17)140704(10)AB-123" {
		t.Errorf("text = %s", e.Text())
	}

	// The symbol starts with FNC1: the same bars as Code 128 content with FNC1 first.
	plain := mustEncode(t, barcode.New(barcode.Code128), "01095011015300031714070410AB-123")
	if modules(e) == modules(plain) {
		t.Error("GS1-128 must start with FNC1 and differ from plain Code 128")
	}
	// Variable length elements are closed with FNC1 unless last.
	closed := modulesOf(t, barcode.GS1128, "(10)ABC(21)123456")
	last := modulesOf(t, barcode.GS1128, "(21)123456(10)ABC")
	if closed == last {
		t.Error("element order must change the symbol")
	}

	var de *barcode.DataError
	for _, c := range []struct {
		data string
		kind error
	}{
		{"0109501101530003", barcode.ErrInvalidCharacter},
		{"(01)09501101530004", barcode.ErrChecksum},
		{"(01)0950110153000", barcode.ErrInvalidLength},
		{"(01)0950110153000x", barcode.ErrInvalidCharacter},
		{"(17)141304", barcode.ErrInvalidData},
		{"(1)12", barcode.ErrInvalidData},
		{"(10)", barcode.ErrInvalidData},
		{"(10", barcode.ErrInvalidData},
		{"", barcode.ErrInvalidLength},
	} {
		err := barcode.Validate(barcode.GS1128, c.data)
		if !errors.Is(err, c.kind) || !errors.As(err, &de) {
			t.Errorf("GS1-128 %q: %v, want %v", c.data, err, c.kind)
		}
	}
}

func TestBarHeightsInPNG(t *testing.T) {
	for typ, data := range samples() {
		if !barHeights(typ) {
			continue
		}
		g := barcode.New(typ).ModuleWidth(2).Height(24).QuietZone(1)
		e := mustEncode(t, g, data)
		img := decodePNG(t, mustPNG(t, g, data))

		if img.Bounds().Dx() != (e.Width()+2)*2 || img.Bounds().Dy() != 24 {
			t.Fatalf("%s: image %v", typ, img.Bounds())
		}
		for x := 0; x < e.Width(); x++ {
			dark := 0
			for y := 0; y < 24; y++ {
				if r, _, _, _ := img.At(2+x*2, y).RGBA(); r == 0 {
					dark++
				}
			}
			if e.Dark(x, 0) != (dark > 0) {
				t.Fatalf("%s: column %d dark=%v but has %d dark pixels", typ, x, e.Dark(x, 0), dark)
			}
		}
	}

	// A short POSTNET bar leaves the upper part empty; a tall one fills the column.
	g := barcode.New(barcode.Postnet).ModuleWidth(1).Height(24).QuietZone(0)
	img := decodePNG(t, mustPNG(t, g, "5"))
	if r, _, _, _ := img.At(0, 0).RGBA(); r != 0 {
		t.Error("the frame bar must start at the top")
	}
	if r, _, _, _ := img.At(2, 0).RGBA(); r == 0 {
		t.Error("a short bar must leave the top empty")
	}
	if r, _, _, _ := img.At(2, 23).RGBA(); r != 0 {
		t.Error("a short bar must reach the bottom")
	}
}

func mustPNG(t *testing.T, g barcode.Generator, data string) []byte {
	t.Helper()

	b, err := g.PNG(data)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func TestPNGBase64(t *testing.T) {
	g := barcode.New(barcode.Postnet)
	b64, err := g.PNGBase64("55555")
	if err != nil {
		t.Fatal(err)
	}
	uri, err := g.PNGDataURI("55555")
	if err != nil || uri != "data:image/png;base64,"+b64 || strings.HasPrefix(b64, "data:") {
		t.Errorf("PNGBase64 must be the raw base64 of the PNG: %v", err)
	}
	if _, err := g.PNGBase64("x"); !errors.Is(err, barcode.ErrInvalidData) {
		t.Errorf("PNGBase64 with bad data: %v", err)
	}
}

func TestEveryMilonTypeIsSupported(t *testing.T) {
	// The type list of milon/barcode (DNS1D and DNS2D).
	for _, name := range []string{
		"C39", "C39+", "C39E", "C39E+", "C93", "S25", "S25+", "I25", "I25+", "C128", "C128A", "C128B", "C128C",
		"EAN2", "EAN5", "EAN8", "EAN13", "UPCA", "UPCE", "MSI", "MSI+", "POSTNET", "PLANET", "RMS4CC", "KIX", "IMB",
		"CODABAR", "CODE11", "PHARMA", "PHARMA2T", "GS1-128", "QRCODE", "PDF417", "DATAMATRIX",
	} {
		typ, err := barcode.ParseType(name)
		if err != nil || typ.String() != name || !slices.Contains(barcode.Types(), typ) {
			t.Errorf("%s: %q, %v", name, typ, err)
		}
		if _, ok := samples()[typ]; !ok {
			t.Errorf("no sample for %s", name)
		}
	}
}

func Example_postalCode() {
	svg, _ := barcode.New(barcode.Postnet).Height(24).ModuleWidth(1).QuietZone(0).ShowText(false).SVGInline("5")
	fmt.Println(strings.Count(svg, "M"), "bars")
	// Output: 12 bars
}
