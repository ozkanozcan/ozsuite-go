package barcode

import (
	"fmt"
	"image"
	"strings"

	lib "github.com/boombuler/barcode"
	"github.com/boombuler/barcode/aztec"
	"github.com/boombuler/barcode/codabar"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/code93"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/pdf417"
	"github.com/boombuler/barcode/qr"
	"github.com/boombuler/barcode/twooffive"
)

// Encoded is a validated and encoded barcode: the module matrix and the text
// a person can read. Get one with [Generator.Encode]. It is immutable.
type Encoded struct {
	typ    Type
	text   string
	cols   int
	rows   [][]bool
	aspect int // height of one row in modules, for stacked codes
	spans  []span
}

// span is the vertical extent of one bar in twelfths of the bar height,
// counted from the top. Encoded values with spans draw each bar at its own
// height (the postal codes); without them every bar is full height.
type span struct{ top, bottom uint8 }

// Bar heights of the four-state and two-track codes.
var (
	spanFull      = span{0, 12}
	spanAscender  = span{0, 8}
	spanDescender = span{4, 12}
	spanTracker   = span{4, 8}
	spanShort     = span{7, 12}
	spanUpper     = span{0, 6}
	spanLower     = span{6, 12}
)

// Type returns the barcode type.
func (e *Encoded) Type() Type { return e.typ }

// Text returns the human readable text of a 1D barcode, including a check
// digit that was computed, and "" for 2D types.
func (e *Encoded) Text() string { return e.text }

// Width returns the number of modules in a row, without quiet zone.
func (e *Encoded) Width() int { return e.cols }

// Height returns the number of module rows: 1 for 1D types.
func (e *Encoded) Height() int { return len(e.rows) }

// Dark reports whether the module at column x and row y is a bar (1D) or a
// dark module (2D). Out of range positions report false.
func (e *Encoded) Dark(x, y int) bool {
	if y < 0 || y >= len(e.rows) || x < 0 || x >= e.cols {
		return false
	}

	return e.rows[y][x]
}

// Encode validates data and encodes it without drawing anything.
//
// It returns a [*DataError] (matching [ErrInvalidData]) for data the type
// rejects, and wraps [ErrUnsupportedType] for an unknown type.
func (g Generator) Encode(data string) (*Encoded, error) {
	t := g.typ
	if !t.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedType, string(t))
	}
	if data == "" {
		return nil, lengthError(t, "the data is empty")
	}

	switch t {
	case Code128, Code128A, Code128B, Code128C:
		return encodeCode128(t, data)
	case Code39, Code39Checksum, Code39Ext, Code39ExtChecksum:
		return encodeCode39(t, data)
	case Code93, Code93Ext:
		return encodeCode93(t, data)
	case EAN13, UPCA:
		return encodeEAN13(t, data)
	case EAN8:
		return encodeEAN8(data)
	case ITF, ITFChecksum:
		return encodeITF(t, data)
	case Standard2of5, Standard2of5Checksum:
		return encodeStandard2of5(t, data)
	case Codabar:
		return encodeCodabar(data)
	case EAN2, EAN5:
		return encodeSupplement(t, data)
	case UPCE:
		return encodeUPCE(data)
	case MSI, MSIChecksum:
		return encodeMSI(t, data)
	case Code11:
		return encodeCode11(data)
	case Pharmacode:
		return encodePharmacode(data)
	case GS1128:
		return encodeGS1128(data)
	case Postnet, Planet:
		return encodePostal(t, data)
	case RMS4CC, KIX:
		return encodeRoyalMail(t, data)
	case IMB:
		return encodeIMB(data)
	case Pharmacode2Track:
		return encodePharmacode2Track(data)
	case QR:
		return g.encodeQR(data)
	case DataMatrix:
		return encode2D(t, 1, func() (lib.Barcode, error) { return datamatrix.Encode(data) })
	case PDF417:
		return g.encodePDF417(data)
	default: // Aztec
		return encode2D(t, 1, func() (lib.Barcode, error) {
			return aztec.Encode([]byte(data), aztec.DEFAULT_EC_PERCENT, aztec.DEFAULT_LAYERS)
		})
	}
}

// Validate reports whether data can be encoded, without drawing it. The error
// is the one Encode returns.
func (g Generator) Validate(data string) error {
	_, err := g.Encode(data)

	return err
}

// Validate reports whether data can be encoded as barcode type t, with the
// default options. It is shorthand for New(t).Validate(data).
func Validate(t Type, data string) error { return New(t).Validate(data) }

func oneD(t Type, bc lib.Barcode, text string) *Encoded {
	width := bc.Bounds().Dx()
	row := make([]bool, width)
	for x := range width {
		row[x] = dark(bc, x, 0)
	}

	return &Encoded{typ: t, text: text, cols: width, rows: [][]bool{row}, aspect: 1}
}

// linear builds a 1D code from its modules, true for a bar.
func linear(t Type, modules []bool, text string) *Encoded {
	return &Encoded{typ: t, text: text, cols: len(modules), rows: [][]bool{modules}, aspect: 1}
}

// fourState builds a code of bars of different heights: one bar per module,
// one empty module between neighbours.
func fourState(t Type, bars []span, text string) *Encoded {
	modules := make([]bool, 0, 2*len(bars))
	spans := make([]span, 0, 2*len(bars))
	for i, bar := range bars {
		if i > 0 {
			modules = append(modules, false)
			spans = append(spans, spanFull)
		}
		modules = append(modules, true)
		spans = append(spans, bar)
	}

	e := linear(t, modules, text)
	e.spans = spans

	return e
}

// encode2D reads the module matrix of a 2D library barcode. step is the number
// of image rows the library draws for one module row.
func encode2D(t Type, step int, build func() (lib.Barcode, error)) (*Encoded, error) {
	bc, err := build()
	if err != nil {
		return nil, libraryError(t, err)
	}

	bounds := bc.Bounds()
	rows := make([][]bool, 0, bounds.Dy()/step)
	for y := 0; y < bounds.Dy(); y += step {
		row := make([]bool, bounds.Dx())
		for x := range row {
			row[x] = dark(bc, x, y)
		}
		rows = append(rows, row)
	}

	return &Encoded{typ: t, cols: bounds.Dx(), rows: rows, aspect: 1}, nil
}

// dark reports whether the pixel is closer to black than to white.
func dark(img image.Image, x, y int) bool {
	b := img.Bounds()
	r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()

	return r+g+bl < 3*0x8000
}

func (g Generator) encodeQR(data string) (*Encoded, error) {
	level := qr.M
	switch g.level {
	case "", LevelM:
	case LevelL:
		level = qr.L
	case LevelQ:
		level = qr.Q
	case LevelH:
		level = qr.H
	default:
		return nil, fmt.Errorf("%w: unknown error correction level %q, use L, M, Q or H", ErrInvalidOption, string(g.level))
	}

	return encode2D(QR, 1, func() (lib.Barcode, error) { return qr.Encode(data, level, qr.Auto) })
}

// pdf417ImageRows is the number of image rows the library draws for each
// PDF417 row. A test pins it to the library version in go.mod.
const pdf417ImageRows = 2

// pdf417RowModules is the height of one PDF417 row in modules. The standard
// asks for at least 3.
const pdf417RowModules = 3

func (g Generator) encodePDF417(data string) (*Encoded, error) {
	security := defaultSecurity
	if g.securitySet {
		security = g.security
	}
	if security < 0 || security > 8 {
		return nil, fmt.Errorf("%w: PDF417 security level %d, use 0 to 8", ErrInvalidOption, security)
	}

	e, err := encode2D(PDF417, pdf417ImageRows, func() (lib.Barcode, error) {
		return pdf417.Encode(data, byte(security))
	})
	if err != nil {
		return nil, err
	}
	e.aspect = pdf417RowModules

	return e, nil
}

// asciiCheck rejects characters above the limit.
func asciiCheck(t Type, runes []rune, limit rune) error {
	for i, r := range runes {
		if r > limit {
			return charError(t, r, i)
		}
	}

	return nil
}

func encodeCode128(t Type, data string) (*Encoded, error) {
	runes := []rune(data)
	if err := asciiCheck(t, runes, 0x7f); err != nil {
		return nil, err
	}
	if len(runes) > 80 {
		return nil, lengthError(t, fmt.Sprintf("the data has %d characters, at most 80 fit", len(runes)))
	}

	// The library chooses the character sets itself. A forced set is
	// validated, so the data is one that set can encode.
	for i, r := range runes {
		var ok bool
		switch t {
		case Code128A:
			ok = r < 0x60
		case Code128B:
			ok = r >= 0x20
		case Code128C:
			ok = r >= '0' && r <= '9'
		default:
			ok = true
		}
		if !ok {
			return nil, charError(t, r, i)
		}
	}
	if t == Code128C && len(runes)%2 == 1 {
		return nil, lengthError(t, "set C needs an even number of digits")
	}

	bc, err := code128.Encode(data)
	if err != nil {
		return nil, libraryError(t, err)
	}

	var text strings.Builder
	for _, r := range runes {
		if r >= 0x20 && r != 0x7f {
			text.WriteRune(r)
		}
	}

	return oneD(t, bc, text.String()), nil
}

const code39Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%"

// upperASCII uppercases ASCII letters only.
func upperASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}

		return r
	}, s)
}

func code39Set(t Type, data string) (string, error) {
	upper := upperASCII(data)
	for i, r := range []rune(upper) {
		if !strings.ContainsRune(code39Chars, r) {
			return "", charError(t, r, i)
		}
	}

	return upper, nil
}

func encodeCode39(t Type, data string) (*Encoded, error) {
	extended := t == Code39Ext || t == Code39ExtChecksum
	checksum := t == Code39Checksum || t == Code39ExtChecksum
	text := data

	if extended {
		if err := asciiCheck(t, []rune(data), 0x7f); err != nil {
			return nil, err
		}
	} else {
		var err error
		if text, err = code39Set(t, data); err != nil {
			return nil, err
		}
	}

	bc, err := code39.Encode(text, checksum, extended)
	if err != nil {
		return nil, libraryError(t, err)
	}

	return oneD(t, bc, text), nil
}

func encodeCode93(t Type, data string) (*Encoded, error) {
	extended := t == Code93Ext
	text := data

	if extended {
		if err := asciiCheck(t, []rune(data), 0x7f); err != nil {
			return nil, err
		}
	} else {
		var err error
		if text, err = code39Set(t, data); err != nil {
			return nil, err
		}
	}

	bc, err := code93.Encode(text, true, extended)
	if err != nil {
		return nil, libraryError(t, err)
	}

	return oneD(t, bc, text), nil
}

// gs1CheckDigit computes the GS1 check digit: weights 3, 1, 3, ... from the
// rightmost data digit.
func gs1CheckDigit(digits string) byte {
	sum := 0
	for i := len(digits) - 1; i >= 0; i-- {
		weight := 1
		if (len(digits)-1-i)%2 == 0 {
			weight = 3
		}
		sum += int(digits[i]-'0') * weight
	}

	return byte((10 - sum%10) % 10)
}

// digitsOnly checks that data holds only ASCII digits.
func digitsOnly(t Type, data string) error {
	for i, r := range []rune(data) {
		if r < '0' || r > '9' {
			return charError(t, r, i)
		}
	}

	return nil
}

// withCheckDigit validates data as base digits or base+1 digits including the
// check digit, and returns the digits with the check digit.
func withCheckDigit(t Type, data string, base int) (string, error) {
	if err := digitsOnly(t, data); err != nil {
		return "", err
	}

	switch len(data) {
	case base:
		return data + string('0'+gs1CheckDigit(data)), nil
	case base + 1:
		expected := gs1CheckDigit(data[:base])
		if actual := data[base] - '0'; actual != expected {
			return "", checksumError(t, expected, actual)
		}

		return data, nil
	}

	return "", lengthError(t, fmt.Sprintf("the data has %d digits, expected %d, or %d with the check digit", len(data), base, base+1))
}

func encodeEAN13(t Type, data string) (*Encoded, error) {
	base := 12
	if t == UPCA {
		base = 11
	}

	digits, err := withCheckDigit(t, data, base)
	if err != nil {
		return nil, err
	}

	// UPC-A is EAN-13 with a leading zero: the bars are identical.
	input := digits
	if t == UPCA {
		input = "0" + digits
	}

	bc, err := ean.Encode(input)
	if err != nil {
		return nil, libraryError(t, err)
	}

	return oneD(t, bc, digits), nil
}

func encodeEAN8(data string) (*Encoded, error) {
	digits, err := withCheckDigit(EAN8, data, 7)
	if err != nil {
		return nil, err
	}

	bc, err := ean.Encode(digits)
	if err != nil {
		return nil, libraryError(EAN8, err)
	}

	return oneD(EAN8, bc, digits), nil
}

func encodeITF(t Type, data string) (*Encoded, error) {
	if err := digitsOnly(t, data); err != nil {
		return nil, err
	}

	digits := data
	if t == ITFChecksum {
		if len(digits)%2 == 0 {
			return nil, lengthError(t, "an odd number of digits is needed, a check digit is appended")
		}
		digits += string('0' + gs1CheckDigit(digits))
	} else if len(digits)%2 == 1 {
		return nil, lengthError(t, "an even number of digits is needed")
	}

	bc, err := twooffive.Encode(digits, true)
	if err != nil {
		return nil, libraryError(t, err)
	}

	return oneD(t, bc, digits), nil
}

func encodeStandard2of5(t Type, data string) (*Encoded, error) {
	if err := digitsOnly(t, data); err != nil {
		return nil, err
	}

	digits := data
	if t == Standard2of5Checksum {
		digits += string('0' + gs1CheckDigit(digits))
	}

	bc, err := twooffive.Encode(digits, false)
	if err != nil {
		return nil, libraryError(t, err)
	}

	return oneD(t, bc, digits), nil
}

func encodeCodabar(data string) (*Encoded, error) {
	upper := upperASCII(data)
	isGuard := func(r rune) bool { return r >= 'A' && r <= 'D' }

	runes := []rune(upper)
	text := upper
	offset := 0
	if len(runes) < 2 || !isGuard(runes[0]) || !isGuard(runes[len(runes)-1]) {
		text = "A" + upper + "A"
		offset = 1
	}

	all := []rune(text)
	for i, r := range all {
		inner := i > 0 && i < len(all)-1
		ok := isGuard(r)
		if inner {
			ok = (r >= '0' && r <= '9') || strings.ContainsRune("-$:/.+", r)
		}
		if !ok {
			return nil, charError(Codabar, r, max(i-offset, 0))
		}
	}

	bc, err := codabar.Encode(text)
	if err != nil {
		return nil, libraryError(Codabar, err)
	}

	return oneD(Codabar, bc, text), nil
}
