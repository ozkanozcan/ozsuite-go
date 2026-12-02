// Package purifier is the Laravel Go adapter of the purifier core module
// (github.com/ozkanozcan/ozsuite-go/purifier): HTML sanitizing with named
// profiles, for the PHP packages mews/purifier and stevebauman/purify. The
// sanitizing itself is done by github.com/microcosm-cc/bluemonday.
//
// It is a community package, not an official Laravel package. This module
// reads the settings from the environment, builds the [Purifier], registers
// it as a service, adds the "purify" template function and offers a
// middleware, a validation rule and helpers for request input and model
// hooks.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{purifier.New()},
//
// then clean anywhere with the context:
//
//	safe := purifier.Clean(ctx, html)
//	post, err := purifier.CleanWith(ctx, html, "rich-text")
//
// and in templates:
//
//	{{purify .Post.Body}}
//	{{purify .Comment.Body "comment"}}
package purifier

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/purifier"
	laravel "go.laravel.com"
)

// FuncName is the name of the template function that cleans HTML.
const FuncName = "purify"

// Types of the core module, re-exported so applications import one package.
type (
	// Purifier is the set of named, compiled profiles.
	Purifier = core.Purifier
	// Sanitizer is one compiled profile.
	Sanitizer = core.Sanitizer
	// Profile is one set of cleaning rules.
	Profile = core.Profile
	// Mode says whether disallowed markup is stripped or escaped.
	Mode = core.Mode
	// Target says what happens to the target attribute of links.
	Target = core.Target
	// ProfileError is the error for an unknown profile name.
	ProfileError = core.ProfileError
	// OptionError is the error for an invalid mode or target text.
	OptionError = core.OptionError
)

// Names of the profiles that are always registered, and the struct tag that
// marks fields for [CleanStruct].
const (
	// DefaultProfile is the general purpose profile.
	DefaultProfile = core.DefaultProfile
	// StrictProfile allows inline formatting only.
	StrictProfile = core.StrictProfile
	// CommentProfile is for untrusted user comments.
	CommentProfile = core.CommentProfile
	// RichTextProfile is for WYSIWYG editor output.
	RichTextProfile = core.RichTextProfile
	// TextProfile removes all markup.
	TextProfile = core.TextProfile
	// StructTag is the struct tag that names the profile of a field.
	StructTag = core.StructTag
	// AnyTag is the tag key for attributes and classes of every tag.
	AnyTag = core.AnyTag
)

// Modes and targets.
const (
	// ModeStrip removes disallowed markup and keeps its text.
	ModeStrip = core.ModeStrip
	// ModeEscape shows disallowed markup as visible text.
	ModeEscape = core.ModeEscape
	// TargetStrip removes target from links.
	TargetStrip = core.TargetStrip
	// TargetKeep keeps _blank and _self.
	TargetKeep = core.TargetKeep
	// TargetBlank opens absolute links in a new tab.
	TargetBlank = core.TargetBlank
)

// Sentinel errors of the core module, for errors.Is.
var (
	// ErrUnknownProfile means no profile has the requested name.
	ErrUnknownProfile = core.ErrUnknownProfile
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrInvalidTarget means CleanStruct did not get a pointer to a struct.
	ErrInvalidTarget = core.ErrInvalidTarget
	// ErrUnsupportedField means a purify tag on a field that cannot be cleaned.
	ErrUnsupportedField = core.ErrUnsupportedField
)

// Standard returns the general purpose profile.
func Standard() Profile { return core.Standard() }

// Strict returns the inline formatting profile.
func Strict() Profile { return core.Strict() }

// Comment returns the profile for untrusted user comments.
func Comment() Profile { return core.Comment() }

// RichText returns the profile for WYSIWYG editor output.
func RichText() Profile { return core.RichText() }

// Text returns the plain text profile.
func Text() Profile { return core.Text() }

// Empty returns a profile that allows nothing.
func Empty() Profile { return core.Empty() }

// ParseAllowed builds a profile from the HTML.Allowed syntax of the PHP
// packages: "p,b,a[href|title],*[class]".
func ParseAllowed(spec string) (Profile, error) { return core.ParseAllowed(spec) }

// ParseMode parses "strip" or "escape".
func ParseMode(s string) (Mode, error) { return core.ParseMode(s) }

// ParseTarget parses "strip", "keep" or "blank".
func ParseTarget(s string) (Target, error) { return core.ParseTarget(s) }

// Config is the package's settings. Register reads them from the environment,
// then applies the configure functions given to [New].
type Config struct {
	// Profile is the name of the profile that Clean uses (PURIFIER_PROFILE).
	// Default "default".
	Profile string
	// Mode forces "strip" or "escape" on every profile (PURIFIER_MODE). Empty
	// keeps each profile's own mode.
	Mode string
	// NoFollow adds rel="nofollow" to links in every profile
	// (PURIFIER_NOFOLLOW).
	NoFollow bool
	// MaxLength limits every profile to this many characters of markup
	// (PURIFIER_MAX_LENGTH). Zero keeps each profile's own limit.
	MaxLength int
	// Profiles are profiles defined in code, by name. They replace presets
	// with the same name. They are not read from the environment; add them
	// with [Config.AddProfile] in a configure function.
	Profiles map[string]Profile
}

// AddProfile registers a profile in code, replacing a preset or an earlier
// profile with the same name.
func (c *Config) AddProfile(name string, profile Profile) {
	if c.Profiles == nil {
		c.Profiles = map[string]Profile{}
	}
	c.Profiles[name] = profile
}

// Package installs the purifier in a Laravel Go application. Create it with
// [New].
type Package struct {
	configure []func(*Config)
	purifier  atomic.Pointer[core.Purifier]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the purifier is built:
//
//	purifier.New(func(cfg *purifier.Config) {
//		cfg.AddProfile("blog", purifier.RichText().Classes("code", "language-go"))
//	})
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the PURIFIER_* settings, applies the configure functions,
// builds the purifier and registers the package service and the "purify"
// template function. It returns an error, which stops the application from
// starting, when a setting is invalid or the default profile does not exist.
// It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Profile:   env.String("PURIFIER_PROFILE", core.DefaultProfile),
		Mode:      env.String("PURIFIER_MODE", ""),
		NoFollow:  env.Bool("PURIFIER_NOFOLLOW", false),
		MaxLength: env.Int("PURIFIER_MAX_LENGTH", 0),
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	built, err := build(cfg)
	if err != nil {
		return err
	}
	p.purifier.Store(built)

	app.Services(p)
	app.ViewFuncs(func(context.Context) template.FuncMap {
		return template.FuncMap{FuncName: p.view}
	})

	return nil
}

func build(cfg Config) (*core.Purifier, error) {
	opts := make([]core.Option, 0, len(cfg.Profiles)+2)
	for name, profile := range cfg.Profiles {
		opts = append(opts, core.WithProfile(name, profile))
	}

	mode, forceMode := core.ModeStrip, strings.TrimSpace(cfg.Mode) != ""
	if forceMode {
		var err error
		if mode, err = core.ParseMode(cfg.Mode); err != nil {
			return nil, fmt.Errorf("%w (set PURIFIER_MODE to strip or escape)", err)
		}
	}
	if forceMode || cfg.NoFollow || cfg.MaxLength != 0 {
		opts = append(opts, core.WithProfileTransform(func(profile core.Profile) core.Profile {
			if forceMode {
				profile = profile.Mode(mode)
			}
			if cfg.NoFollow {
				profile = profile.NoFollow(true)
			}
			if cfg.MaxLength != 0 {
				profile = profile.MaxLength(cfg.MaxLength)
			}

			return profile
		}))
	}
	if cfg.Profile != "" {
		opts = append(opts, core.WithDefaultProfile(cfg.Profile))
	}

	built, err := core.New(opts...)
	if err != nil {
		var profileErr *core.ProfileError
		if errors.As(err, &profileErr) {
			return nil, fmt.Errorf("%w (set PURIFIER_PROFILE to one of: %s)", profileErr, strings.Join(profileNames(cfg), ", "))
		}

		return nil, err
	}

	return built, nil
}

func profileNames(cfg Config) []string {
	names := []string{core.CommentProfile, core.DefaultProfile, core.RichTextProfile, core.StrictProfile, core.TextProfile}
	for name := range cfg.Profiles {
		names = append(names, name)
	}

	seen := map[string]bool{}
	unique := names[:0]
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			unique = append(unique, name)
		}
	}

	return unique
}

// Purifier returns the purifier built by Register, or nil before that.
func (p *Package) Purifier() *Purifier { return p.purifier.Load() }

// From returns the purifier of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Purifier {
	return laravel.ServicesOf[*Package](ctx).Purifier()
}

// Clean cleans html with the default profile of ctx's application.
func Clean(ctx context.Context, html string) string {
	return From(ctx).Clean(html)
}

// CleanWith cleans html with the named profile of ctx's application. An
// unknown name returns an error matching [ErrUnknownProfile].
func CleanWith(ctx context.Context, html, profile string) (string, error) {
	return From(ctx).CleanWith(html, profile)
}

// CleanStruct cleans, in place, every field of *target that carries a purify
// tag, with the profile the tag names. See the core module's
// Purifier.CleanStruct for the supported field types. It is meant for form
// structs after validation, and for model hooks:
//
//	func (a *Article) Creating(ctx context.Context) error {
//		return purifier.CleanStruct(ctx, a)
//	}
func CleanStruct(ctx context.Context, target any) error {
	return From(ctx).CleanStruct(target)
}

// CleanValues cleans, with the default profile, the string values of the named
// fields in values, in place. Fields that are absent or not strings are left
// alone. It fits the values map of a model's Updating hook:
//
//	func (a *Article) Updating(ctx context.Context, values db.Values) error {
//		return purifier.CleanValues(ctx, values, "body", "summary")
//	}
func CleanValues[M ~map[string]any](ctx context.Context, values M, fields ...string) error {
	return CleanValuesWith(ctx, values, "", fields...)
}

// CleanValuesWith is [CleanValues] with a named profile. An empty name means
// the default profile; an unknown one returns an error matching
// [ErrUnknownProfile] before any value changes.
func CleanValuesWith[M ~map[string]any](ctx context.Context, values M, profile string, fields ...string) error {
	sanitizer, err := From(ctx).Sanitizer(profile)
	if err != nil {
		return err
	}
	for _, field := range fields {
		if text, ok := values[field].(string); ok {
			values[field] = sanitizer.Clean(text)
		}
	}

	return nil
}

// view is the template function: {{purify .Body}} or {{purify .Body "comment"}}.
// Its result is marked safe, so html/template does not escape it again.
func (p *Package) view(value any, profile ...string) (template.HTML, error) {
	if len(profile) > 1 {
		return "", fmt.Errorf("purifier: %s takes at most one profile name, got %d", FuncName, len(profile))
	}
	cleaner := p.Purifier()
	if cleaner == nil {
		return "", fmt.Errorf("purifier: the package is not registered")
	}

	name := ""
	if len(profile) == 1 {
		name = profile[0]
	}
	sanitizer, err := cleaner.Sanitizer(name)
	if err != nil {
		return "", err
	}

	return template.HTML(sanitizer.Clean(text(value))), nil
}

// text converts the values a template may hand over to the string to clean.
func text(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case template.HTML:
		return string(v)
	case []byte:
		return string(v)
	case *string:
		if v == nil {
			return ""
		}

		return *v
	case fmt.Stringer:
		return v.String()
	}

	return fmt.Sprint(value)
}
