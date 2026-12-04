package avatar

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
)

// Color is an RGBA color with straight (non-premultiplied) alpha.
type Color struct{ R, G, B, A uint8 }

// Common colors.
var (
	White       = Color{255, 255, 255, 255}
	Black       = Color{0, 0, 0, 255}
	Transparent = Color{}
)

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }

// RGBA returns a color with alpha.
func RGBA(r, g, b, a uint8) Color { return Color{r, g, b, a} }

// String formats the color as #rrggbb, or #rrggbbaa when it is not opaque.
func (c Color) String() string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}

	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// ParseColor reads #rgb, #rgba, #rrggbb, #rrggbbaa, rgb(r,g,b), rgba(r,g,b,a)
// and the names white, black, transparent, red, green, blue, yellow, orange,
// purple and gray.
func ParseColor(value string) (Color, error) {
	text := strings.ToLower(strings.TrimSpace(value))
	invalid := fmt.Errorf("%w %q", ErrInvalidColor, value)

	if hex, ok := strings.CutPrefix(text, "#"); ok {
		c, ok := parseHex(hex)
		if !ok {
			return Color{}, invalid
		}

		return c, nil
	}

	for _, prefix := range []string{"rgba(", "rgb("} {
		if inner, ok := strings.CutPrefix(text, prefix); ok {
			inner, ok = strings.CutSuffix(inner, ")")
			if !ok {
				return Color{}, invalid
			}

			c, ok := parseFunctional(inner)
			if !ok {
				return Color{}, invalid
			}

			return c, nil
		}
	}

	if c, ok := namedColors[text]; ok {
		return c, nil
	}

	return Color{}, invalid
}

var namedColors = map[string]Color{
	"white": White, "black": Black, "transparent": Transparent,
	"red": {255, 0, 0, 255}, "green": {0, 128, 0, 255}, "blue": {0, 0, 255, 255},
	"yellow": {255, 255, 0, 255}, "orange": {255, 165, 0, 255}, "purple": {128, 0, 128, 255},
	"gray": {128, 128, 128, 255}, "grey": {128, 128, 128, 255},
}

func parseHex(hex string) (Color, bool) {
	for _, r := range hex {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return Color{}, false
		}
	}

	digit := func(i int) uint8 {
		v, _ := strconv.ParseUint(hex[i:i+1], 16, 8)

		return uint8(v) * 17
	}
	pair := func(i int) uint8 {
		v, _ := strconv.ParseUint(hex[i:i+2], 16, 8)

		return uint8(v)
	}

	switch len(hex) {
	case 3:
		return Color{digit(0), digit(1), digit(2), 255}, true
	case 4:
		return Color{digit(0), digit(1), digit(2), digit(3)}, true
	case 6:
		return Color{pair(0), pair(2), pair(4), 255}, true
	case 8:
		return Color{pair(0), pair(2), pair(4), pair(6)}, true
	}

	return Color{}, false
}

func parseFunctional(inner string) (Color, bool) {
	parts := strings.Split(inner, ",")
	if len(parts) != 3 && len(parts) != 4 {
		return Color{}, false
	}

	var channels [3]uint8

	for i := range channels {
		v, err := strconv.ParseUint(strings.TrimSpace(parts[i]), 10, 8)
		if err != nil {
			return Color{}, false
		}

		channels[i] = uint8(v)
	}

	alpha := uint8(255)

	if len(parts) == 4 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		if err != nil || v < 0 || v > 1 {
			return Color{}, false
		}

		alpha = uint8(v*255 + 0.5)
	}

	return Color{channels[0], channels[1], channels[2], alpha}, true
}

func (c Color) toStd() color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A} }
