package captcha

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"
)

// ImageFormat is the encoding of a generated image.
type ImageFormat string

// The image encodings.
const (
	// FormatJPEG is what mews/captcha sends (quality from ImageOptions.Quality).
	FormatJPEG ImageFormat = "jpeg"
	// FormatPNG is lossless.
	FormatPNG ImageFormat = "png"
)

// MIME returns the content type of the format.
func (f ImageFormat) MIME() string {
	if f == FormatPNG {
		return "image/png"
	}

	return "image/jpeg"
}

// Extension returns the file extension without the dot.
func (f ImageFormat) Extension() string {
	if f == FormatPNG {
		return "png"
	}

	return "jpg"
}

// ImageOptions is one captcha preset: the settings of a config/captcha.php
// entry of mews/captcha. DefaultImageOptions holds the defaults of its class;
// the builtin presets change some of them.
type ImageOptions struct {
	// Characters the text is drawn from. Ignored in math mode.
	Characters []rune
	// Length is the number of characters.
	Length int
	// Width and Height are the image size in pixels.
	Width, Height int
	// Angle is the maximum rotation of a character in degrees, both ways.
	Angle int
	// Lines is the number of random lines over the text. One more is drawn, like mews/captcha.
	Lines int
	// LineWidth is the thickness of the lines in pixels.
	LineWidth int
	// LineColor is the colour of the lines.
	LineColor color.RGBA
	// FontColors are the text colours to choose from. Empty means a random dark colour per character.
	FontColors []color.RGBA
	// BackgroundColor is the background colour.
	BackgroundColor color.RGBA
	// BackgroundImage draws a textured background (or a custom picture) over the colour.
	BackgroundImage bool
	// Contrast is from -100 to 100.
	Contrast int
	// Quality is the JPEG quality from 1 to 100.
	Quality int
	// Sharpen is the sharpen amount, 0 for none.
	Sharpen int
	// Blur is the blur amount, 0 for none.
	Blur int
	// Invert inverts the colours.
	Invert bool
	// Sensitive compares the answer case sensitively and keeps the case of the characters.
	Sensitive bool
	// Math draws a sum such as "12 + 3 = " and expects its result.
	Math bool
	// TextLeftPadding is the left padding of the text.
	TextLeftPadding int
	// MarginTop is the top of the text, 0 centers it.
	MarginTop int
	// Expire is how long an issued captcha stays valid.
	Expire time.Duration
	// Format is the image encoding.
	Format ImageFormat
	// FixedAnswer, when set, is always the answer instead of a random one. For tests only: it defeats the captcha.
	FixedAnswer string
}

// DefaultCharacters is the character set of mews/captcha's config: letters of
// both cases and digits.
func DefaultCharacters() []rune {
	var out []rune
	for _, r := range [][2]rune{{'A', 'Z'}, {'a', 'z'}, {'0', '9'}} {
		for c := r[0]; c <= r[1]; c++ {
			out = append(out, c)
		}
	}

	return out
}

// DefaultImageOptions returns the defaults of mews/captcha's class.
func DefaultImageOptions() ImageOptions {
	return ImageOptions{
		Characters:      DefaultCharacters(),
		Length:          5,
		Width:           120,
		Height:          36,
		Angle:           15,
		Lines:           3,
		LineWidth:       2,
		LineColor:       color.RGBA{0xff, 0x00, 0xff, 0xff},
		BackgroundColor: color.RGBA{0xff, 0xff, 0xff, 0xff},
		BackgroundImage: true,
		Quality:         90,
		TextLeftPadding: 4,
		Expire:          60 * time.Second,
		Format:          FormatJPEG,
	}
}

// PresetDefault is the "default" preset: 6 characters, 345x65.
func PresetDefault() ImageOptions {
	o := DefaultImageOptions()
	o.Length, o.Width, o.Height = 6, 345, 65

	return o
}

// PresetFlat is the "flat" preset: coloured characters, 6 lines, a cyan background.
func PresetFlat() ImageOptions {
	o := DefaultImageOptions()
	o.Length, o.Width, o.Height, o.Quality, o.Lines = 6, 345, 65, 100, 6
	o.BackgroundColor = color.RGBA{0x28, 0xfa, 0xef, 0xff}
	for _, hex := range []string{"#2c3e50", "#c0392b", "#16a085", "#c0392b", "#8e44ad", "#303f9f", "#f57c00", "#795548"} {
		c, _ := ParseColor(hex)
		o.FontColors = append(o.FontColors, c)
	}

	return o
}

// PresetMini is the "mini" preset: 3 characters, 60x32.
func PresetMini() ImageOptions {
	o := DefaultImageOptions()
	o.Length, o.Width, o.Height = 3, 60, 32

	return o
}

// PresetInverse is the "inverse" preset: case sensitive, sharpened and blurred.
func PresetInverse() ImageOptions {
	o := DefaultImageOptions()
	o.Sensitive, o.Angle, o.Sharpen, o.Blur, o.Contrast = true, 12, 10, 2, -5

	return o
}

// PresetMath is the "math" preset: a sum such as "12 + 3 = ".
func PresetMath() ImageOptions {
	o := DefaultImageOptions()
	o.Length, o.Math = 9, true

	return o
}

// ParseColor parses #rrggbb, rrggbb, #rgb or rgb.
func ParseColor(text string) (color.RGBA, error) {
	hex := strings.TrimPrefix(strings.TrimSpace(text), "#")
	bad := fmt.Errorf("captcha: %q is not a colour, use #rgb or #rrggbb", text)

	var v [3]uint8
	switch len(hex) {
	case 6:
		if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &v[0], &v[1], &v[2]); err != nil {
			return color.RGBA{}, bad
		}
	case 3:
		for i := range 3 {
			var d uint8
			if _, err := fmt.Sscanf(hex[i:i+1], "%x", &d); err != nil {
				return color.RGBA{}, bad
			}
			v[i] = d * 17
		}
	default:
		return color.RGBA{}, bad
	}
	if strings.ContainsAny(hex, " +-") {
		return color.RGBA{}, bad
	}

	return color.RGBA{v[0], v[1], v[2], 0xff}, nil
}

// ImagePresets are the named presets.
type ImagePresets map[string]ImageOptions

// DefaultImagePresets returns default, flat, mini, inverse and math.
func DefaultImagePresets() ImagePresets {
	return ImagePresets{
		"default": PresetDefault(), "flat": PresetFlat(), "mini": PresetMini(),
		"inverse": PresetInverse(), "math": PresetMath(),
	}
}

// Names returns the preset names in order.
func (p ImagePresets) Names() []string {
	names := make([]string, 0, len(p))
	for name := range p {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}
