package barcode

import (
	"fmt"
	"strconv"
	"strings"
)

// Color is an RGBA color. Parse one from hex with [ParseColor].
type Color struct {
	// R is the red channel.
	R uint8
	// G is the green channel.
	G uint8
	// B is the blue channel.
	B uint8
	// A is the alpha channel, 255 is opaque.
	A uint8
}

// Black returns opaque black, the default foreground.
func Black() Color { return Color{0, 0, 0, 255} }

// White returns opaque white, the default background.
func White() Color { return Color{255, 255, 255, 255} }

// Transparent returns a fully transparent color. As the background it leaves
// the background out of SVG and HTML output.
func Transparent() Color { return Color{255, 255, 255, 0} }

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }

// ParseColor parses #rgb, #rrggbb or #rrggbbaa (the # is optional). It wraps
// [ErrInvalidColor] on failure.
func ParseColor(s string) (Color, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(s), "#")
	for _, r := range digits {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return Color{}, fmt.Errorf("%w: %q, use #rgb, #rrggbb or #rrggbbaa", ErrInvalidColor, s)
		}
	}

	pair := func(i int) uint8 {
		v, _ := strconv.ParseUint(digits[i*2:i*2+2], 16, 8)
		return uint8(v)
	}
	single := func(i int) uint8 {
		v, _ := strconv.ParseUint(digits[i:i+1], 16, 8)
		return uint8(v) * 17
	}

	switch len(digits) {
	case 3:
		return RGB(single(0), single(1), single(2)), nil
	case 6:
		return RGB(pair(0), pair(1), pair(2)), nil
	case 8:
		return Color{pair(0), pair(1), pair(2), pair(3)}, nil
	}

	return Color{}, fmt.Errorf("%w: %q, use #rgb, #rrggbb or #rrggbbaa", ErrInvalidColor, s)
}

// MustColor is like [ParseColor] but panics on an invalid color. Use it for
// constants in code.
func MustColor(s string) Color {
	c, err := ParseColor(s)
	if err != nil {
		panic(err)
	}

	return c
}

// String returns #rrggbb for an opaque color and #rrggbbaa otherwise.
func (c Color) String() string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}

	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// hex returns #rrggbb without the alpha channel.
func (c Color) hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// css returns the color as a CSS value: #rrggbb or rgba(r,g,b,a).
func (c Color) css() string {
	if c.A == 255 {
		return c.hex()
	}

	return fmt.Sprintf("rgba(%d,%d,%d,%s)", c.R, c.G, c.B, opacity(c.A))
}

// opacity formats an alpha byte as a decimal between 0 and 1.
func opacity(a uint8) string {
	return strconv.FormatFloat(float64(a)/255, 'f', 3, 64)
}
