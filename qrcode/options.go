package qrcode

import (
	"fmt"
	"strconv"
	"strings"
)

// Color is an RGBA color packed as 0xRRGGBBAA. Being an integer, it is a
// constant-friendly value type. Create one with RGB, RGBA or ParseColor.
type Color uint32

// Common colors.
const (
	// Black is opaque black, the default foreground.
	Black Color = 0x000000ff
	// White is opaque white, the default background.
	White Color = 0xffffffff
	// Transparent is fully transparent, for a code without a background.
	Transparent Color = 0xffffff00
)

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return RGBA(r, g, b, 255) }

// RGBA returns a color with alpha, where 255 is opaque.
func RGBA(r, g, b, a uint8) Color {
	return Color(uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | uint32(a))
}

// R returns the red component.
func (c Color) R() uint8 { return uint8(c >> 24) }

// G returns the green component.
func (c Color) G() uint8 { return uint8(c >> 16) }

// B returns the blue component.
func (c Color) B() uint8 { return uint8(c >> 8) }

// A returns the alpha component, 255 for opaque.
func (c Color) A() uint8 { return uint8(c) }

// String returns #rrggbb for an opaque color and #rrggbbaa otherwise.
func (c Color) String() string {
	if c.A() == 255 {
		return c.rgbHex()
	}

	return fmt.Sprintf("%s%02x", c.rgbHex(), c.A())
}

func (c Color) rgbHex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R(), c.G(), c.B())
}

// ParseColor parses #rgb, #rrggbb or #rrggbbaa (the # is optional). Failures
// match ErrInvalidColor.
func ParseColor(value string) (Color, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(value), "#")

	for _, r := range digits {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return 0, fmt.Errorf("%w: %q, use #rgb, #rrggbb or #rrggbbaa", ErrInvalidColor, value)
		}
	}

	pair := func(i int) uint8 {
		n, _ := strconv.ParseUint(digits[i*2:i*2+2], 16, 8)

		return uint8(n)
	}

	switch len(digits) {
	case 3:
		single := func(i int) uint8 {
			n, _ := strconv.ParseUint(digits[i:i+1], 16, 8)

			return uint8(n) * 17
		}

		return RGB(single(0), single(1), single(2)), nil
	case 6:
		return RGB(pair(0), pair(1), pair(2)), nil
	case 8:
		return RGBA(pair(0), pair(1), pair(2), pair(3)), nil
	default:
		return 0, fmt.Errorf("%w: %q, use #rgb, #rrggbb or #rrggbbaa", ErrInvalidColor, value)
	}
}

// ErrorCorrection is how much damage a code survives, the errorCorrection
// option of the PHP package.
type ErrorCorrection int

// Error correction levels.
const (
	// Low recovers about 7% of the code.
	Low ErrorCorrection = iota + 1
	// Medium recovers about 15%. It is the default.
	Medium
	// Quartile recovers about 25%.
	Quartile
	// High recovers about 30%. It is used automatically when a logo is merged.
	High
)

// String returns the one-letter name, L, M, Q or H.
func (e ErrorCorrection) String() string {
	switch e {
	case Low:
		return "L"
	case Medium:
		return "M"
	case Quartile:
		return "Q"
	case High:
		return "H"
	default:
		return "ErrorCorrection(" + strconv.Itoa(int(e)) + ")"
	}
}

func (e ErrorCorrection) valid() bool { return e >= Low && e <= High }

// ParseErrorCorrection parses L, M, Q or H (also low, medium, quartile and
// high), ignoring case. Failures match ErrInvalidOption.
func ParseErrorCorrection(value string) (ErrorCorrection, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "l", "low":
		return Low, nil
	case "m", "medium":
		return Medium, nil
	case "q", "quartile":
		return Quartile, nil
	case "h", "high":
		return High, nil
	default:
		return 0, optionError("error correction level", value)
	}
}

// Style is the shape of the modules, the style option of the PHP package.
type Style int

// Module styles.
const (
	// StyleSquare draws square modules. It is the default.
	StyleSquare Style = iota + 1
	// StyleDot draws round modules. The three corner finder patterns stay
	// square so scanners still find them.
	StyleDot
)

// String returns square or dot.
func (s Style) String() string {
	switch s {
	case StyleSquare:
		return "square"
	case StyleDot:
		return "dot"
	default:
		return "Style(" + strconv.Itoa(int(s)) + ")"
	}
}

// ParseStyle parses square or dot, ignoring case. Failures match
// ErrInvalidOption.
func ParseStyle(value string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "square":
		return StyleSquare, nil
	case "dot":
		return StyleDot, nil
	default:
		return 0, optionError("style", value)
	}
}

// Encoding is how text turns into bytes before encoding, the encoding option
// of the PHP package.
type Encoding int

// Text encodings.
const (
	// EncodingUTF8 is the default.
	EncodingUTF8 Encoding = iota + 1
	// EncodingISO88591 (Latin-1) is one byte per character up to U+00FF.
	EncodingISO88591
	// EncodingASCII is 7-bit ASCII.
	EncodingASCII
)

// String returns UTF-8, ISO-8859-1 or ASCII.
func (e Encoding) String() string {
	switch e {
	case EncodingUTF8:
		return "UTF-8"
	case EncodingISO88591:
		return "ISO-8859-1"
	case EncodingASCII:
		return "ASCII"
	default:
		return "Encoding(" + strconv.Itoa(int(e)) + ")"
	}
}

// ParseEncoding parses UTF-8, ISO-8859-1 (also latin1) or ASCII, ignoring
// case. Failures match ErrInvalidOption.
func ParseEncoding(value string) (Encoding, error) {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "_", "-") {
	case "utf-8", "utf8":
		return EncodingUTF8, nil
	case "iso-8859-1", "latin1", "latin-1":
		return EncodingISO88591, nil
	case "ascii", "us-ascii":
		return EncodingASCII, nil
	default:
		return 0, optionError("encoding", value)
	}
}

// encode converts text to the bytes that go into the code.
func (e Encoding) encode(text string) ([]byte, error) {
	if e == EncodingUTF8 {
		return []byte(text), nil
	}

	limit := rune(0xff)
	if e == EncodingASCII {
		limit = 0x7f
	}

	out := make([]byte, 0, len(text))
	for _, r := range text {
		if r > limit {
			return nil, fmt.Errorf("%w: %q is not in %s", ErrUnsupportedCharacter, r, e)
		}

		out = append(out, byte(r))
	}

	return out, nil
}

// Format is the output format, the format option of the PHP package.
type Format int

// Output formats.
const (
	// FormatSVG is the default.
	FormatSVG Format = iota + 1
	// FormatPNG is a raster image.
	FormatPNG
)

// String returns svg or png.
func (f Format) String() string {
	switch f {
	case FormatSVG:
		return "svg"
	case FormatPNG:
		return "png"
	default:
		return "Format(" + strconv.Itoa(int(f)) + ")"
	}
}

// ContentType returns the media type, image/svg+xml or image/png.
func (f Format) ContentType() string {
	if f == FormatPNG {
		return "image/png"
	}

	return "image/svg+xml"
}

// ParseFormat parses svg or png, ignoring case. Failures match
// ErrInvalidOption.
func ParseFormat(value string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "svg":
		return FormatSVG, nil
	case "png":
		return FormatPNG, nil
	default:
		return 0, optionError("format", value)
	}
}
