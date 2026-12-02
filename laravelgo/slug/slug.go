// Package slug is the Laravel Go adapter of the slug core module
// (github.com/ozkanozcan/ozsuite-go/slug): URL slugs that are correct for
// Turkish, German and Cyrillic text, unique slugs (post, post-2, post-3) and
// model hooks that fill a slug column when a row is created.
//
// It is a community package, not an official Laravel package. It
// corresponds to the PHP packages spatie/laravel-sluggable and
// cviebrock/eloquent-sluggable.
//
// Install it in bootstrap/app.go to read the SLUG_* defaults from the
// environment:
//
//	Packages: []laravel.Package{slug.New()},
//
// Then make a model sluggable by implementing [Sluggable] and forwarding
// the framework's model hooks to [Creating] and [Updating]:
//
//	func (p *Post) SlugField() *string { return &p.Slug }
//	func (p *Post) SlugSources() []slug.Source { return []slug.Source{slug.Column("title", p.Title)} }
//
//	func (p *Post) Creating(ctx context.Context) error { return slug.Creating(ctx, p) }
//	func (p *Post) Updating(ctx context.Context, v db.Values) error { return slug.Updating(ctx, p, v) }
//
// The package does not need to be installed for the hooks to work: without
// it the defaults of [DefaultSettings] apply.
package slug

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/slug"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Slugifier turns text into slugs with a fixed set of Options.
	Slugifier = core.Slugifier
	// Options configure a Slugifier.
	Options = core.Options
	// Replacement is one literal text replacement.
	Replacement = core.Replacement
	// SuffixContext is what a custom Options.Suffix function receives.
	SuffixContext = core.SuffixContext
	// Locale selects language-specific transliteration rules.
	Locale = core.Locale
)

// Locales.
const (
	// LocaleDefault uses language-neutral rules.
	LocaleDefault = core.LocaleDefault
	// LocaleTurkish handles the dotted and dotless i explicitly.
	LocaleTurkish = core.LocaleTurkish
	// LocaleGerman turns umlauts into digraphs (ae, oe, ue).
	LocaleGerman = core.LocaleGerman
	// LocaleDanish (also Norwegian) turns ae, oe, aa letters into digraphs.
	LocaleDanish = core.LocaleDanish
	// LocaleUkrainian transliterates g as h.
	LocaleUkrainian = core.LocaleUkrainian
)

// Errors of the core module, for errors.Is.
var (
	// ErrEmptySlug means the text holds nothing a slug can be built from.
	ErrEmptySlug = core.ErrEmptySlug
	// ErrLookup wraps a failed database lookup during a uniqueness check.
	ErrLookup = core.ErrLookup
	// ErrSuffixTaken means a custom suffix produced a slug that is taken.
	ErrSuffixTaken = core.ErrSuffixTaken
	// ErrInvalidOptions wraps every option error.
	ErrInvalidOptions = core.ErrInvalidOptions
	// ErrUnknownLocale means an unknown locale name.
	ErrUnknownLocale = core.ErrUnknownLocale
)

// Slugify turns text into a slug with the default options.
func Slugify(text string) string { return core.Slugify(text) }

// Transliterate converts text to ASCII with the rules of locale.
func Transliterate(text string, locale Locale) string { return core.Transliterate(text, locale) }

// ParseLocale parses a locale name such as "tr", "tr_TR" or "german".
func ParseLocale(value string) (Locale, error) { return core.ParseLocale(value) }

// NewSlugifier returns a core Slugifier for opts, for use without a model.
func NewSlugifier(opts Options) (*Slugifier, error) { return core.New(opts) }

// Config is the application-wide slug configuration, read from the
// environment by Register. Change single fields with the functions given to
// [New].
type Config struct {
	// Separator goes between words and before the unique suffix
	// (SLUG_SEPARATOR, default "-").
	Separator string
	// MaxLength is the longest slug in characters, before the unique suffix
	// (SLUG_MAX_LENGTH, default 0 = no limit).
	MaxLength int
	// MaxLengthKeepWords cuts on a word boundary when MaxLength applies
	// (SLUG_MAX_LENGTH_KEEP_WORDS, default true).
	MaxLengthKeepWords bool
	// Lowercase lowercases slugs (SLUG_LOWERCASE, default true).
	Lowercase bool
	// Transliterate produces ASCII slugs. When false, letters of any script
	// are kept (SLUG_TRANSLITERATE, default true).
	Transliterate bool
	// Locale is the transliteration language: default, tr, de, da (also nb,
	// nn, no) or uk (SLUG_LOCALE, default "default").
	Locale Locale
	// Reserved lists slugs that may never be used as they are
	// (SLUG_RESERVED, comma separated, default none).
	Reserved []string
	// FirstSuffix is the first suffix tried for a taken slug
	// (SLUG_FIRST_SUFFIX, default 2).
	FirstSuffix int
	// Unique makes slugs unique (SLUG_UNIQUE, default true).
	Unique bool
	// OnUpdate regenerates the slug when a source column changes on update
	// (SLUG_ON_UPDATE, default false).
	OnUpdate bool
	// IncludeTrashed counts soft-deleted rows when checking uniqueness
	// (SLUG_INCLUDE_TRASHED, default false).
	IncludeTrashed bool
}

// Settings returns the per-model settings these defaults describe.
func (c Config) Settings() Settings {
	return Settings{
		Options: Options{
			Separator:   c.Separator,
			MaxLength:   c.MaxLength,
			BreakWords:  !c.MaxLengthKeepWords,
			KeepCase:    !c.Lowercase,
			KeepUnicode: !c.Transliterate,
			Locale:      c.Locale,
			Reserved:    append([]string(nil), c.Reserved...),
			FirstSuffix: c.FirstSuffix,
		},
		Unique:         c.Unique,
		OnUpdate:       c.OnUpdate,
		IncludeTrashed: c.IncludeTrashed,
	}
}

// DefaultConfig returns the configuration used when no environment variable
// is set.
func DefaultConfig() Config {
	return Config{
		Separator:          "-",
		MaxLengthKeepWords: true,
		Lowercase:          true,
		Transliterate:      true,
		Locale:             LocaleDefault,
		FirstSuffix:        2,
		Unique:             true,
	}
}

// Settings are the slug settings of one model: the core Options plus what
// only matters for models. A model changes them by implementing
// [Configurer].
type Settings struct {
	// Options say how slugs are built.
	Options Options
	// Unique makes slugs unique. When false the plain slug is used even if it
	// exists.
	Unique bool
	// OnUpdate regenerates the slug when a source changes on update.
	OnUpdate bool
	// IncludeTrashed counts soft-deleted rows when checking uniqueness.
	IncludeTrashed bool
}

// DefaultSettings returns the settings used when the package is not
// installed: DefaultConfig's.
func DefaultSettings() Settings { return DefaultConfig().Settings() }

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Settings are the application-wide defaults read from the environment.
	Settings Settings
}

// Package installs the slug configuration. Add it to
// laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it
// is read from the environment:
//
//	slug.New(func(c *slug.Config) { c.Locale = slug.LocaleTurkish })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the SLUG_* environment variables, applies the configure
// functions, checks the result and registers the Service. It is idempotent.
// An invalid value (a bad number, an unknown SLUG_LOCALE, a negative length)
// returns an error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Separator:          env.String("SLUG_SEPARATOR", "-"),
		MaxLength:          env.Int("SLUG_MAX_LENGTH", 0),
		MaxLengthKeepWords: env.Bool("SLUG_MAX_LENGTH_KEEP_WORDS", true),
		Lowercase:          env.Bool("SLUG_LOWERCASE", true),
		Transliterate:      env.Bool("SLUG_TRANSLITERATE", true),
		Locale:             env.Value("SLUG_LOCALE", LocaleDefault, core.ParseLocale),
		Reserved:           env.List("SLUG_RESERVED"),
		FirstSuffix:        env.Int("SLUG_FIRST_SUFFIX", 2),
		Unique:             env.Bool("SLUG_UNIQUE", true),
		OnUpdate:           env.Bool("SLUG_ON_UPDATE", false),
		IncludeTrashed:     env.Bool("SLUG_INCLUDE_TRASHED", false),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("slug: %w", err)
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}

	settings := cfg.Settings()
	if _, err := core.New(settings.Options); err != nil {
		return fmt.Errorf("slug: %w", err)
	}
	app.Services(&Service{Settings: settings})
	return nil
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// settingsFrom returns the installed settings, or DefaultSettings when the
// package is not installed or ctx has no application.
func settingsFrom(ctx context.Context) (settings Settings) {
	defer func() {
		if recover() != nil {
			settings = DefaultSettings()
		}
	}()
	return From(ctx).Settings
}
