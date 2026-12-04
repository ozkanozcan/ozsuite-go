// Package localization is the framework-independent core of OzSuite
// localization, a Go counterpart of mcamara/laravel-localization. It keeps
// the list of supported locales, detects the locale of a URL, negotiates it
// from Accept-Language, builds localized and non-localized URLs (with hidden
// default locale, locale aliases and translated route segments) and decides
// the redirects of the session, cookie and default-locale middlewares. It
// needs only the standard library and has no HTTP framework dependency.
//
// A [Localization] is immutable apart from the registry of translated route
// keys, and safe for concurrent use. Everything that depends on the current
// request goes into a [Context].
package localization

import (
	"slices"
	"sort"
	"strings"
	"sync"
)

// Localization holds the supported locales and the URL rules.
type Localization struct {
	cfg        Config
	locales    []Locale
	byCode     map[string]Locale
	toURL      map[string]string // locale code -> URL code
	fromURL    map[string]string // URL code -> locale code
	translator Translator
	hook       AttributeHook

	mu     sync.RWMutex
	routes []string // translated route keys, in registration order
}

// AttributeHook can add or change the route attributes of a URL for a target
// locale. It is the counterpart of the routes.translation event of the PHP
// package: return the translated slugs, for example {"slug": "mi-articulo"}.
// The returned values are merged over attrs.
type AttributeHook func(locale string, attrs map[string]any) map[string]any

// Option customizes [New].
type Option func(*Localization)

// WithTranslator sets the source of the translated route segments.
func WithTranslator(t Translator) Option { return func(l *Localization) { l.translator = t } }

// WithAttributeHook sets the hook that translates route attributes.
func WithAttributeHook(h AttributeHook) Option { return func(l *Localization) { l.hook = h } }

// New validates cfg and returns the Localization. It returns
// [ErrNoSupportedLocales] for an empty list, [ErrUnsupportedLocale] when the
// default locale is not in the list and [ErrInvalidConfig] for other mistakes.
func New(cfg Config, opts ...Option) (*Localization, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	cfg.Locales = slices.Clone(cfg.Locales)
	l := &Localization{
		cfg:     cfg,
		locales: cfg.Locales,
		byCode:  make(map[string]Locale, len(cfg.Locales)),
		toURL:   map[string]string{},
		fromURL: map[string]string{},
	}
	for _, loc := range cfg.Locales {
		l.byCode[loc.Code] = loc
		u := loc.Code
		if m, ok := cfg.Mapping[loc.Code]; ok {
			u = m
		}
		l.toURL[loc.Code] = u
		l.fromURL[u] = loc.Code
	}
	for _, o := range opts {
		o(l)
	}
	return l, nil
}

// Config returns the settings that New validated.
func (l *Localization) Config() Config { return l.cfg }

// Default returns the default locale code.
func (l *Localization) Default() string { return l.cfg.DefaultLocale }

// Locales returns the supported locales in configuration order.
func (l *Localization) Locales() []Locale { return slices.Clone(l.locales) }

// Codes returns the supported locale codes in configuration order (getSupportedLanguagesKeys).
func (l *Localization) Codes() []string {
	codes := make([]string, len(l.locales))
	for i, loc := range l.locales {
		codes[i] = loc.Code
	}
	return codes
}

// Ordered returns the supported locales in the order of Config.Order, the
// listed ones first and the rest in configuration order (getLocalesOrder).
func (l *Localization) Ordered() []Locale {
	out := slices.Clone(l.locales)
	rank := func(code string) int {
		if i := slices.Index(l.cfg.Order, code); i >= 0 {
			return i
		}
		return len(l.cfg.Order)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i].Code) < rank(out[j].Code) })
	return out
}

// Locale returns the supported locale with the code.
func (l *Localization) Locale(code string) (Locale, bool) {
	loc, ok := l.byCode[code]
	return loc, ok
}

// HideDefault reports whether the default locale has no URL prefix.
func (l *Localization) HideDefault() bool { return l.cfg.HideDefaultLocaleInURL }

// UseAcceptLanguage reports whether the Accept-Language header is negotiated.
func (l *Localization) UseAcceptLanguage() bool { return l.cfg.UseAcceptLanguageHeader }

// HideURLAndAcceptHeader reports whether the default locale is hidden and the
// header is negotiated (hideUrlAndAcceptHeader).
func (l *Localization) HideURLAndAcceptHeader() bool {
	return l.cfg.HideDefaultLocaleInURL && l.cfg.UseAcceptLanguageHeader
}

// IsHiddenDefault reports whether locale is the default locale and the
// default locale is hidden from URLs.
func (l *Localization) IsHiddenDefault(locale string) bool {
	return locale == l.cfg.DefaultLocale && l.cfg.HideDefaultLocaleInURL
}

// IsSupported reports whether code names a supported locale, either by its
// locale code or by its URL alias (checkLocaleInSupportedLocales).
func (l *Localization) IsSupported(code string) bool {
	if code == "" {
		return false
	}
	_, ok := l.byCode[code]
	if ok {
		return true
	}
	_, ok = l.fromURL[code]
	return ok
}

// URLCode returns the code that locale has in URLs: its Config.Mapping alias,
// or the locale itself (getLocaleFromMapping).
func (l *Localization) URLCode(locale string) string {
	if u, ok := l.toURL[locale]; ok {
		return u
	}
	return locale
}

// FromURLCode returns the locale that a URL segment stands for, the inverse
// of [Localization.URLCode] (getInversedLocaleFromMapping). An unknown
// segment is returned unchanged.
func (l *Localization) FromURLCode(segment string) string {
	if loc, ok := l.fromURL[segment]; ok {
		return loc
	}
	return segment
}

// Resolve returns the supported locale that the URL segment names, if any.
// This is what setLocale does with the first URL segment.
func (l *Localization) Resolve(segment string) (string, bool) {
	if loc, ok := l.fromURL[segment]; ok {
		return loc, true
	}
	return "", false
}

// Prefix returns the URL prefix, without slashes, under which routes of
// locale are registered: "" for a hidden default locale, the URL code otherwise.
func (l *Localization) Prefix(locale string) string {
	if l.IsHiddenDefault(locale) {
		return ""
	}
	return l.URLCode(locale)
}

// Ignored reports whether a request is excluded from localization: its method
// is in Config.HTTPMethodsIgnored or its path matches Config.URLsIgnored.
func (l *Localization) Ignored(method, path string) bool {
	for _, m := range l.cfg.HTTPMethodsIgnored {
		if strings.EqualFold(m, method) {
			return true
		}
	}
	p := strings.Trim(path, "/")
	if p == "" {
		p = "/"
	}
	for _, pattern := range l.cfg.URLsIgnored {
		if pattern != "/" {
			pattern = strings.Trim(pattern, "/")
		}
		if wildcard(pattern, p) {
			return true
		}
	}
	return false
}

// wildcard matches text against a pattern where "*" stands for any run of characters.
func wildcard(pattern, text string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == text
	}
	if !strings.HasPrefix(text, parts[0]) {
		return false
	}
	text = text[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(text, mid)
		if i < 0 {
			return false
		}
		text = text[i+len(mid):]
	}
	return strings.HasSuffix(text, last)
}
