// Package avatar is the Laravel Go adapter of the avatar core module
// (github.com/ozkanozcan/ozsuite-go/avatar): initials avatars from names and
// emails, configured from the environment, reachable from any context, usable
// in views and as HTTP responses.
//
// It is the Laravel Go counterpart of the PHP package laravolt/avatar. This
// package is a community package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{avatar.New()},
//
// then make avatars anywhere with [Make]:
//
//	svg := avatar.Make(ctx, "Joko Widodo").WithSize(64).SVG()
//
// in a view with the avatar, avatarURI, avatarBase64 and avatarGravatar
// functions:
//
//	{{avatar .Name "size" 48 "shape" "square"}}
//	<img src="{{avatarURI .Name "theme" "pastel"}}" alt="">
//
// or from a handler with [PNGResponse] and [SVGResponse].
package avatar

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strconv"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/avatar"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Avatar is the immutable avatar builder.
	Avatar = core.Avatar
	// Config is all avatar settings.
	Config = core.Config
	// Shape is the avatar shape.
	Shape = core.Shape
	// Theme holds the settings a theme overrides.
	Theme = core.Theme
	// NamedTheme is a theme with its name.
	NamedTheme = core.NamedTheme
	// Border is the border of an avatar.
	Border = core.Border
	// Font is where the glyphs of a PNG avatar come from.
	Font = core.Font
	// Generator turns a name into initials.
	Generator = core.Generator
	// DefaultGenerator is the default initials rules.
	DefaultGenerator = core.DefaultGenerator
	// Cache stores rendered data URIs.
	Cache = core.Cache
	// MemoryCache is a process-local Cache.
	MemoryCache = core.MemoryCache
	// CacheConfig says how Base64 results are cached.
	CacheConfig = core.CacheConfig
	// Color is an RGBA color.
	Color = core.Color
	// Format is an export format.
	Format = core.Format
	// ExportOptions are the encoder options.
	ExportOptions = core.ExportOptions
	// ResponsiveSize is one entry of Avatar.ExportResponsiveSizes.
	ResponsiveSize = core.ResponsiveSize
	// SpriteVariation is one cell of a sprite sheet.
	SpriteVariation = core.SpriteVariation
)

// Constants of the core module.
const (
	// Circle is the default shape.
	Circle = core.Circle
	// Square is the square shape.
	Square = core.Square
	// BorderForeground makes the border follow the text color.
	BorderForeground = core.BorderForeground
	// BorderBackground makes the border follow the fill color.
	BorderBackground = core.BorderBackground
	// FormatPNG is the default export format.
	FormatPNG = core.FormatPNG
	// FormatJPEG is the JPEG export format.
	FormatJPEG = core.FormatJPEG
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidColor means a color string could not be read.
	ErrInvalidColor = core.ErrInvalidColor
	// ErrInvalidDimension means a side is zero or too large.
	ErrInvalidDimension = core.ErrInvalidDimension
	// ErrUnsupportedShape means the shape is not circle or square.
	ErrUnsupportedShape = core.ErrUnsupportedShape
	// ErrUnsupportedFormat means the format is not png or jpg.
	ErrUnsupportedFormat = core.ErrUnsupportedFormat
	// ErrFont means a font could not be loaded.
	ErrFont = core.ErrFont
	// ErrEncode means encoding or writing failed.
	ErrEncode = core.ErrEncode
)

// NewAvatar returns a template avatar from a Config, ignoring the
// application's AVATAR_* settings. Use [Make] or [From] to start from them.
func NewAvatar(c Config) Avatar { return core.New(c) }

// DefaultConfig is the PHP package's config.php.
func DefaultConfig() Config { return core.DefaultConfig() }

// MinimalConfig is the fallback of the PHP class: one grey fill, no themes.
func MinimalConfig() Config { return core.MinimalConfig() }

// BuiltinThemes returns the four themes of the PHP package.
func BuiltinThemes() []NamedTheme { return core.BuiltinThemes() }

// Palette returns a theme with only a fill palette and a text palette.
func Palette(backgrounds, foregrounds []string) Theme { return core.Palette(backgrounds, foregrounds) }

// EmbeddedFont is the bundled Open Sans Bold subset.
func EmbeddedFont() Font { return core.EmbeddedFont() }

// FontFile is a font file read when an image is rendered.
func FontFile(path string) Font { return core.FontFile(path) }

// FontData is font bytes you already hold.
func FontData(data []byte) Font { return core.FontData(data) }

// ParseColor reads #rgb, #rrggbb, #rrggbbaa, rgb(), rgba() and basic names.
func ParseColor(value string) (Color, error) { return core.ParseColor(value) }

// NewMemoryCache returns an empty process-local cache.
func NewMemoryCache() *MemoryCache { return core.NewMemoryCache() }

// forever is the lifetime of "forever" in a cache that needs a ttl.
const forever = 10 * 365 * 24 * time.Hour

// Package installs avatar generation in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	template  atomic.Pointer[Avatar]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the template avatar is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the AVATAR_* settings, applies the configure functions,
// builds the template avatar, registers the package service and adds the
// avatar, avatarURI, avatarBase64 and avatarGravatar view functions. It is
// safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("avatar: AVATAR_WIDTH and AVATAR_HEIGHT must be above zero (check the AVATAR_* settings in your .env file)")
	}

	tpl := core.New(cfg)
	p.template.Store(&tpl)

	app.Services(p)
	app.ViewFuncs(func(context.Context) template.FuncMap {
		return template.FuncMap{
			"avatar":         p.viewInline,
			"avatarURI":      p.viewURI,
			"avatarBase64":   p.viewBase64,
			"avatarGravatar": p.viewGravatar,
		}
	})

	return nil
}

// Template returns the template avatar built by Register, or the core
// module's DefaultConfig before that.
func (p *Package) Template() Avatar {
	if a := p.template.Load(); a != nil {
		return *a
	}

	return core.New(core.DefaultConfig())
}

// From returns the template avatar for the application that ctx carries.
// Like laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) Avatar {
	return laravel.ServicesOf[*Package](ctx).Template()
}

// Make is the Avatar::create of the PHP facade: an avatar for name with the
// configured defaults.
func Make(ctx context.Context, name string) Avatar {
	return From(ctx).Create(name)
}

// Base64 returns the PNG data URI of an avatar, cached in the application's
// default cache store for the configured duration. The core Avatar.Base64
// caches in memory; this shares the result across processes with Redis or
// the database cache.
func Base64(ctx context.Context, a Avatar) (string, error) {
	cfg := a.Config().Cache
	if !cfg.Active() {
		img, err := a.Render()
		if err != nil {
			return "", err
		}

		return core.DataURI(img)
	}

	ttl := cfg.TTL()
	if ttl == 0 {
		ttl = forever
	}

	return cache.Remember(ctx, a.CacheKey(), ttl, func(context.Context) (string, error) {
		img, err := a.Render()
		if err != nil {
			return "", err
		}

		return core.DataURI(img)
	})
}

func configFromEnv(env *config.Env) Config {
	def := core.DefaultConfig()

	cfg := Config{
		Shape:      env.Value("AVATAR_SHAPE", def.Shape, envParser(core.ParseShape, "isn't circle or square")),
		Chars:      env.Int("AVATAR_CHARS", def.Chars),
		Width:      env.Int("AVATAR_WIDTH", def.Width),
		Height:     env.Int("AVATAR_HEIGHT", def.Height),
		Responsive: env.Bool("AVATAR_RESPONSIVE", def.Responsive),
		FontSize:   env.Value("AVATAR_FONT_SIZE", def.FontSize, envParser(parseFloat, "isn't a number")),
		ASCII:      env.Bool("AVATAR_ASCII", def.ASCII),
		Uppercase:  env.Bool("AVATAR_UPPERCASE", def.Uppercase),
		RTL:        env.Bool("AVATAR_RTL", def.RTL),
		Fonts:      def.Fonts,
		Border: core.Border{
			Size:   env.Int("AVATAR_BORDER_SIZE", def.Border.Size),
			Color:  env.String("AVATAR_BORDER_COLOR", def.Border.Color),
			Radius: env.Int("AVATAR_BORDER_RADIUS", def.Border.Radius),
		},
		Foregrounds: def.Foregrounds,
		Backgrounds: def.Backgrounds,
		Theme:       def.Theme,
		Themes:      def.Themes,
		Cache: core.CacheConfig{
			Enabled:   env.Bool("AVATAR_CACHE_ENABLED", def.Cache.Enabled),
			KeyPrefix: env.String("AVATAR_CACHE_PREFIX", def.Cache.KeyPrefix),
			Duration:  time.Duration(env.Int("AVATAR_CACHE_DURATION", int(def.Cache.Duration/time.Second))) * time.Second,
			Forever:   env.Bool("AVATAR_CACHE_FOREVER", false),
		},
	}

	if paths := env.List("AVATAR_FONTS"); len(paths) > 0 {
		cfg.Fonts = nil
		for _, path := range paths {
			cfg.Fonts = append(cfg.Fonts, core.FontFile(path))
		}
	}

	if list := env.List("AVATAR_FOREGROUNDS"); len(list) > 0 {
		cfg.Foregrounds = list
	}

	if list := env.List("AVATAR_BACKGROUNDS"); len(list) > 0 {
		cfg.Backgrounds = list
	}

	if list := env.List("AVATAR_THEME"); len(list) > 0 {
		cfg.Theme = list
	}

	return cfg
}

func parseFloat(value string) (float64, error) { return strconv.ParseFloat(value, 64) }

// envParser adapts a parser to config.Env.Value, whose error text must finish
// the sentence `NAME is set to "value", which ...`.
func envParser[T any](parse func(string) (T, error), problem string) func(string) (T, error) {
	return func(value string) (T, error) {
		v, err := parse(value)
		if err != nil {
			var zero T

			return zero, errors.New(problem)
		}

		return v, nil
	}
}
