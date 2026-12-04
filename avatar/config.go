package avatar

import (
	"fmt"
	"strings"
	"time"
)

// Shape is the avatar shape.
type Shape string

// The shapes.
const (
	// Circle is the default.
	Circle Shape = "circle"
	// Square may have rounded corners, see Border.Radius.
	Square Shape = "square"
)

// ParseShape reads circle or square, ignoring case.
func ParseShape(value string) (Shape, error) {
	switch s := Shape(strings.ToLower(strings.TrimSpace(value))); s {
	case Circle, Square:
		return s, nil
	}

	return "", fmt.Errorf("%w %q", ErrUnsupportedShape, value)
}

// Border colors that follow the avatar's own colors. Any other value is a
// color string such as #aabbcc.
const (
	// BorderForeground uses the text color.
	BorderForeground = "foreground"
	// BorderBackground uses the fill color, an invisible border.
	BorderBackground = "background"
)

// Border is the border of an avatar.
type Border struct {
	// Size is the width in pixels, drawn centered on the shape's edge.
	Size int
	// Color is BorderForeground, BorderBackground or a color string.
	Color string
	// Radius is the corner radius of a square avatar.
	Radius int
}

// Font is where the glyphs of a PNG avatar come from: the embedded Open Sans
// Bold subset (the zero value), a font file, or font bytes. SVG output never
// loads fonts.
type Font struct {
	path string
	data []byte
}

// EmbeddedFont is the bundled Open Sans Bold subset (SIL OFL 1.1): Latin,
// Latin Extended, Greek and Cyrillic.
func EmbeddedFont() Font { return Font{} }

// FontFile is a TrueType or OpenType file, read when an image is rendered.
func FontFile(path string) Font { return Font{path: path} }

// FontData is font bytes you already hold, for example an embedded Arabic
// font. The slice is not copied; do not change it.
func FontData(data []byte) Font { return Font{data: data} }

// IsEmbedded reports whether the font is the bundled one.
func (f Font) IsEmbedded() bool { return f.path == "" && f.data == nil }

func (f Font) label() string {
	switch {
	case f.data != nil:
		return "in-memory font"
	case f.path != "":
		return f.path
	}

	return "embedded Open Sans Bold"
}

// Theme holds the settings a theme overrides. Anything left at its zero
// value, or nil, is inherited from the base Config.
type Theme struct {
	Shape        Shape
	Chars        int
	Backgrounds  []string
	Foregrounds  []string
	Fonts        []Font
	FontSize     float64
	Width        int
	Height       int
	Responsive   *bool
	ASCII        *bool
	Uppercase    *bool
	RTL          *bool
	BorderSize   *int
	BorderColor  string
	BorderRadius *int
}

// Palette returns a theme with only a fill palette and a text palette.
func Palette(backgrounds, foregrounds []string) Theme {
	return Theme{Backgrounds: backgrounds, Foregrounds: foregrounds}
}

// NamedTheme is a theme with its name. Themes are kept in a slice because
// the order matters for the pick.
type NamedTheme struct {
	Name  string
	Theme Theme
}

// CacheConfig says how Base64 results are cached.
type CacheConfig struct {
	// Enabled turns caching on.
	Enabled bool
	// KeyPrefix starts every cache key.
	KeyPrefix string
	// Duration is the time to live. Zero with Forever false disables caching.
	Duration time.Duration
	// Forever caches without expiry and ignores Duration.
	Forever bool
}

// Active reports whether results are cached at all.
func (c CacheConfig) Active() bool { return c.Enabled && (c.Forever || c.Duration > 0) }

// TTL returns the lifetime to hand to a Cache: zero means forever.
func (c CacheConfig) TTL() time.Duration {
	if c.Forever {
		return 0
	}

	return c.Duration
}

// Colorful is the palette of the colorful theme and of the base settings
// (Material 500).
var Colorful = []string{
	"#f44336", "#E91E63", "#9C27B0", "#673AB7", "#3F51B5", "#2196F3", "#03A9F4", "#00BCD4", "#009688", "#4CAF50",
	"#8BC34A", "#CDDC39", "#FFC107", "#FF9800", "#FF5722",
}

// Pastel is the palette of the pastel theme (Material 200).
var Pastel = []string{
	"#ef9a9a", "#F48FB1", "#CE93D8", "#B39DDB", "#9FA8DA", "#90CAF9", "#81D4FA", "#80DEEA", "#80CBC4", "#A5D6A7",
	"#E6EE9C", "#FFAB91", "#FFCCBC", "#D7CCC8",
}

// BuiltinThemes returns the four themes of the PHP package's config file:
// grayscale-light, grayscale-dark, colorful and pastel.
func BuiltinThemes() []NamedTheme {
	return []NamedTheme{
		{"grayscale-light", Palette([]string{"#edf2f7", "#e2e8f0", "#cbd5e0"}, []string{"#a0aec0"})},
		{"grayscale-dark", Palette([]string{"#2d3748", "#4a5568", "#718096"}, []string{"#e2e8f0"})},
		{"colorful", Palette(append([]string(nil), Colorful...), []string{"#FFFFFF"})},
		{"pastel", Palette(append([]string(nil), Pastel...), []string{"#FFF"})},
	}
}

// Config is all avatar settings: the base values, the themes and the cache.
// DefaultConfig is the PHP package's config.php; MinimalConfig is the
// fallback the PHP class uses when it gets no config at all.
type Config struct {
	Shape       Shape
	Chars       int // number of initials; a one word name uses its first N characters
	Width       int
	Height      int
	Responsive  bool // leave width and height off the SVG
	FontSize    float64
	ASCII       bool
	Uppercase   bool
	RTL         bool
	Fonts       []Font
	Foregrounds []string
	Backgrounds []string
	Border      Border
	// Theme lists the theme names avatars pick from, or "*" for all. Empty
	// means no theme.
	Theme  []string
	Themes []NamedTheme
	Cache  CacheConfig
}

// MinimalConfig is the built-in fallback: one grey fill, white text, no themes.
func MinimalConfig() Config {
	return Config{
		Shape:       Circle,
		Chars:       2,
		Width:       100,
		Height:      100,
		FontSize:    48,
		Fonts:       []Font{EmbeddedFont()},
		Foregrounds: []string{"#FFFFFF"},
		Backgrounds: []string{"#CCCCCC"},
		Border:      Border{Size: 1, Color: BorderBackground},
		Cache:       CacheConfig{Enabled: true, KeyPrefix: "avatar_", Duration: 24 * time.Hour},
	}
}

// DefaultConfig is the PHP package's config.php: the colorful palette, white
// text, the four built-in themes and the colorful theme selected.
func DefaultConfig() Config {
	c := MinimalConfig()
	c.Backgrounds = append([]string(nil), Colorful...)
	c.Theme = []string{"colorful"}
	c.Themes = BuiltinThemes()

	return c
}

// WithTheme returns a copy with a named theme added, or replaced when the
// name exists.
func (c Config) WithTheme(name string, theme Theme) Config {
	themes := append([]NamedTheme(nil), c.Themes...)

	for i := range themes {
		if themes[i].Name == name {
			themes[i].Theme = theme
			c.Themes = themes

			return c
		}
	}

	c.Themes = append(themes, NamedTheme{name, theme})

	return c
}

// Bool returns a pointer to v, for the optional fields of Theme.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v, for the optional fields of Theme.
func Int(v int) *int { return &v }
