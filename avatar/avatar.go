package avatar

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
)

// resolved is the set of settings an avatar renders with: the base config,
// or a theme laid over it.
type resolved struct {
	shape       Shape
	chars       int
	width       int
	height      int
	responsive  bool
	fontSize    float64
	ascii       bool
	uppercase   bool
	rtl         bool
	fonts       []Font
	foregrounds []string
	backgrounds []string
	border      Border
}

func resolvedFrom(c Config) resolved {
	return resolved{
		shape: c.Shape, chars: c.Chars, width: c.Width, height: c.Height, responsive: c.Responsive,
		fontSize: c.FontSize, ascii: c.ASCII, uppercase: c.Uppercase, rtl: c.RTL, fonts: c.Fonts,
		foregrounds: c.Foregrounds, backgrounds: c.Backgrounds, border: c.Border,
	}
}

// overlay returns the base settings with the theme's own values on top.
func (r resolved) overlay(t Theme) resolved {
	if t.Shape != "" {
		r.shape = t.Shape
	}

	if t.Chars != 0 {
		r.chars = t.Chars
	}

	if t.Backgrounds != nil {
		r.backgrounds = t.Backgrounds
	}

	if t.Foregrounds != nil {
		r.foregrounds = t.Foregrounds
	}

	if t.Fonts != nil {
		r.fonts = t.Fonts
	}

	if t.FontSize != 0 {
		r.fontSize = t.FontSize
	}

	if t.Width != 0 {
		r.width = t.Width
	}

	if t.Height != 0 {
		r.height = t.Height
	}

	if t.Responsive != nil {
		r.responsive = *t.Responsive
	}

	if t.ASCII != nil {
		r.ascii = *t.ASCII
	}

	if t.Uppercase != nil {
		r.uppercase = *t.Uppercase
	}

	if t.RTL != nil {
		r.rtl = *t.RTL
	}

	if t.BorderSize != nil {
		r.border.Size = *t.BorderSize
	}

	if t.BorderColor != "" {
		r.border.Color = t.BorderColor
	}

	if t.BorderRadius != nil {
		r.border.Radius = *t.BorderRadius
	}

	return r
}

// Avatar is an immutable initials avatar. Build a template with New, make
// one for a name with Create, adjust it with the With methods, then render
// it. Every method returns a new value, so a template is safe to share.
//
// The colors and the font are picked from the name the same way every time
// (the sum of the name's bytes modulo the number of choices, as in
// laravolt/avatar), so a user keeps their avatar. An empty name picks at
// random.
type Avatar struct {
	config     Config
	base       resolved
	current    resolved
	theme      []string
	generator  Generator
	cache      Cache
	name       string
	fontFamily string
	background string
	foreground string
	font       Font
}

// New returns a template avatar. Call Create to make one for a name.
func New(config Config) Avatar {
	a := Avatar{
		config:     config,
		base:       resolvedFrom(config),
		current:    resolvedFrom(config),
		theme:      config.Theme,
		generator:  DefaultGenerator{},
		cache:      NewMemoryCache(),
		background: "#CCCCCC",
		foreground: "#FFFFFF",
	}

	return a.initTheme()
}

// WithGenerator replaces the initials generator.
func (a Avatar) WithGenerator(g Generator) Avatar {
	a.generator = g

	return a
}

// WithCache replaces the cache Base64 uses.
func (a Avatar) WithCache(c Cache) Avatar {
	a.cache = c

	return a
}

// Create returns an avatar for name. Theme, colors and font are picked again
// from the name, so settings made with With methods on the template are
// replaced by the theme's: call them after Create.
func (a Avatar) Create(name string) Avatar {
	a.name = name

	return a.initTheme()
}

// AddTheme adds or replaces a named theme.
func (a Avatar) AddTheme(name string, theme Theme) Avatar {
	a.config = a.config.WithTheme(name, theme)

	return a
}

// WithTheme switches to one named theme. An unknown name changes nothing.
func (a Avatar) WithTheme(name string) Avatar {
	for _, t := range a.config.Themes {
		if t.Name == name {
			a.theme = []string{name}

			return a.initTheme()
		}
	}

	return a
}

// WithThemes picks from several themes by name, "*" for all.
func (a Avatar) WithThemes(names ...string) Avatar {
	a.theme = append([]string(nil), names...)

	return a.initTheme()
}

// WithBackground sets the fill color: any CSS color string for SVG; for PNG
// ParseColor must read it.
func (a Avatar) WithBackground(color string) Avatar { a.background = color; return a }

// WithForeground sets the text color.
func (a Avatar) WithForeground(color string) Avatar { a.foreground = color; return a }

// WithDimension sets width and height in pixels.
func (a Avatar) WithDimension(width, height int) Avatar {
	a.current.width, a.current.height = width, height

	return a
}

// WithSize makes the avatar a square of side pixels.
func (a Avatar) WithSize(side int) Avatar { return a.WithDimension(side, side) }

// WithResponsive leaves width and height off the SVG so it scales with its
// container.
func (a Avatar) WithResponsive(responsive bool) Avatar { a.current.responsive = responsive; return a }

// WithFontSize sets the font size in pixels.
func (a Avatar) WithFontSize(size float64) Avatar { a.current.fontSize = size; return a }

// WithFontFamily sets the font-family of the SVG text, for web fonts.
func (a Avatar) WithFontFamily(family string) Avatar { a.fontFamily = family; return a }

// WithBorder sets the border size, color and corner radius.
func (a Avatar) WithBorder(size int, color string, radius int) Avatar {
	a.current.border = Border{Size: size, Color: color, Radius: radius}

	return a
}

// WithBorderRadius sets the corner radius of a square avatar.
func (a Avatar) WithBorderRadius(radius int) Avatar { a.current.border.Radius = radius; return a }

// WithShape sets the shape.
func (a Avatar) WithShape(shape Shape) Avatar { a.current.shape = shape; return a }

// WithChars sets how many initials to draw.
func (a Avatar) WithChars(chars int) Avatar { a.current.chars = chars; return a }

// WithUppercase uppercases the initials.
func (a Avatar) WithUppercase(v bool) Avatar { a.current.uppercase = v; return a }

// WithASCII transliterates the name to ASCII before taking initials.
func (a Avatar) WithASCII(v bool) Avatar { a.current.ascii = v; return a }

// WithRTL reverses the initials, for right-to-left scripts.
func (a Avatar) WithRTL(v bool) Avatar { a.current.rtl = v; return a }

// WithFont sets the font for PNG output. A FontFile that is not a regular
// file is ignored, like the PHP package ignores an invalid font file.
func (a Avatar) WithFont(f Font) Avatar {
	if f.path != "" {
		if info, err := os.Stat(f.path); err != nil || !info.Mode().IsRegular() {
			return a
		}
	}

	a.font = f

	return a
}

// Name returns the name the avatar was created for.
func (a Avatar) Name() string { return a.name }

// Initials returns the initials that are drawn.
func (a Avatar) Initials() string {
	return a.generator.Make(a.name, a.current.chars, a.current.uppercase, a.current.ascii, a.current.rtl)
}

// Background returns the fill color.
func (a Avatar) Background() string { return a.background }

// Foreground returns the text color.
func (a Avatar) Foreground() string { return a.foreground }

// Shape returns the shape.
func (a Avatar) Shape() Shape { return a.current.shape }

// Width returns the width in pixels.
func (a Avatar) Width() int { return a.current.width }

// Height returns the height in pixels.
func (a Avatar) Height() int { return a.current.height }

// FontSize returns the font size in pixels.
func (a Avatar) FontSize() float64 { return a.current.fontSize }

// Chars returns the number of initials.
func (a Avatar) Chars() int { return a.current.chars }

// Border returns the border.
func (a Avatar) Border() Border { return a.current.border }

// Font returns the font used for PNG output.
func (a Avatar) Font() Font { return a.font }

// Config returns the settings the avatar was built from.
func (a Avatar) Config() Config { return a.config }

// BorderColor returns the color the border resolves to.
func (a Avatar) BorderColor() string {
	switch a.current.border.Color {
	case BorderForeground:
		return a.foreground
	case BorderBackground:
		return a.background
	}

	return a.current.border.Color
}

// initTheme picks the theme, then foreground, background and font, all from
// the name.
func (a Avatar) initTheme() Avatar {
	if themes := a.resolveThemes(); len(themes) > 0 {
		a.current = a.base.overlay(themes[a.pick(len(themes))])
	}

	if n := len(a.current.foregrounds); n > 0 {
		a.foreground = a.current.foregrounds[a.pick(n)]
	}

	if n := len(a.current.backgrounds); n > 0 {
		a.background = a.current.backgrounds[a.pick(n)]
	}

	if n := len(a.current.fonts); n > 0 {
		a = a.WithFont(a.current.fonts[a.pick(n)])
	}

	return a
}

// resolveThemes returns the themes to pick from, in definition order and
// keyed by name like the PHP array. An unknown name is an empty theme.
func (a Avatar) resolveThemes() []Theme {
	var names []string

	themes := map[string]Theme{}
	put := func(name string, t Theme) {
		if _, seen := themes[name]; !seen {
			names = append(names, name)
		}

		themes[name] = t
	}

	for _, name := range a.theme {
		if name == "*" {
			for _, t := range a.config.Themes {
				put(t.Name, t.Theme)
			}

			continue
		}

		var found Theme

		for _, t := range a.config.Themes {
			if t.Name == name {
				found = t.Theme
			}
		}

		put(name, found)
	}

	out := make([]Theme, 0, len(names))
	for _, n := range names {
		out = append(out, themes[n])
	}

	return out
}

// pick returns an index below n derived from the name: the sum of its bytes
// modulo n. An empty name picks a random uppercase letter first.
func (a Avatar) pick(n int) int {
	var sum int

	if a.name == "" {
		sum = 65 + rand.IntN(26)
	} else {
		for i := 0; i < len(a.name); i++ {
			sum += int(a.name[i])
		}
	}

	return sum % n
}

// SVG returns the avatar as an SVG document string.
func (a Avatar) SVG() string {
	w, h := float64(a.current.width), float64(a.current.height)
	border := float64(a.current.border.Size)
	inner := w - border
	borderColor := escapeXML(a.BorderColor())
	fill := escapeXML(a.background)

	var b strings.Builder

	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg"`)

	if !a.current.responsive {
		fmt.Fprintf(&b, ` width="%s" height="%s"`, num(w), num(h))
	}

	fmt.Fprintf(&b, ` viewBox="0 0 %s %s">`, num(w), num(h))

	switch a.current.shape {
	case Square:
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" stroke="%s" stroke-width="%s" rx="%d" fill="%s" />`,
			num(border/2), num(border/2), num(inner), num(h-border), borderColor, num(border), a.current.border.Radius, fill)
	case Circle:
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" stroke="%s" stroke-width="%s" fill="%s" />`,
			num(w/2), num(h/2), num(inner/2), borderColor, num(border), fill)
	}

	fmt.Fprintf(&b, `<text font-size="%s`, num(a.current.fontSize))

	if a.fontFamily != "" {
		fmt.Fprintf(&b, `" font-family="%s`, escapeXML(a.fontFamily))
	}

	fmt.Fprintf(&b, `" fill="%s" x="50%%" y="50%%" dy=".1em" style="line-height:1" alignment-baseline="middle" text-anchor="middle" dominant-baseline="central">%s</text></svg>`,
		escapeXML(a.foreground), escapeXML(a.Initials()))

	return b.String()
}

// String returns the SVG, so an avatar can be printed into a template.
func (a Avatar) String() string { return a.SVG() }

// SVGDataURI returns the SVG as a data:image/svg+xml;base64,... URI for an
// <img src>.
func (a Avatar) SVGDataURI() string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(a.SVG()))
}

// Gravatar returns the Gravatar URL for the name (an email address): SHA-256
// of the trimmed, lowercased name, with s set to the width. See
// https://docs.gravatar.com/api/avatars/images/ for the parameters.
func (a Avatar) Gravatar() string { return a.GravatarWith(nil) }

// GravatarWith is Gravatar with query parameters such as d, r and s. They
// win over the defaults and are sorted by key.
func (a Avatar) GravatarWith(params map[string]string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(a.name))))
	attrs := map[string]string{}

	if a.current.width > 0 {
		attrs["s"] = strconv.Itoa(a.current.width)
	}

	for k, v := range params {
		attrs[k] = v
	}

	out := "https://www.gravatar.com/avatar/" + hex.EncodeToString(sum[:])

	if len(attrs) == 0 {
		return out
	}

	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, url.QueryEscape(k)+"="+url.QueryEscape(attrs[k]))
	}

	return out + "?" + strings.Join(pairs, "&")
}

// CacheKey is the key Base64 caches under: the prefix plus a hash of
// everything that changes the picture.
func (a Avatar) CacheKey() string {
	font := "embedded"

	switch {
	case a.font.data != nil:
		sum := sha256.Sum256(a.font.data)
		font = "data:" + hex.EncodeToString(sum[:])
	case a.font.path != "":
		font = "path:" + a.font.path
	}

	parts := []string{
		a.name, a.Initials(), string(a.current.shape), strconv.Itoa(a.current.chars), font,
		num(a.current.fontSize), strconv.Itoa(a.current.width), strconv.Itoa(a.current.height),
		strconv.Itoa(a.current.border.Size), a.BorderColor(), strconv.Itoa(a.current.border.Radius),
		a.background, a.foreground, a.fontFamily,
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))

	return a.config.Cache.KeyPrefix + hex.EncodeToString(sum[:])[:32]
}

// ContentHash is a short hash of the visible attributes, used in exported
// file names.
func (a Avatar) ContentHash() string {
	text := fmt.Sprintf("%s|%d|%d|%s|%s|%s|%s|%d|%s", a.name, a.current.width, a.current.height,
		num(a.current.fontSize), a.background, a.foreground, a.current.shape, a.current.border.Size, a.BorderColor())
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:])[:8]
}

// num formats a number the way PHP concatenation does: no trailing zeros.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// escapeXML escapes text for XML content or a double-quoted attribute.
func escapeXML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}
