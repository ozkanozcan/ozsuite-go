package localization

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Context describes the current request for URL generation. The zero value
// works: relative URLs are then built without a host.
type Context struct {
	// Locale is the current locale code, as set by the locale middleware. Empty
	// means "not detected yet": see [Localization.Current].
	Locale string
	// Root is the scheme and host of generated absolute URLs, such as
	// "https://example.com", without a trailing slash. Empty builds paths.
	Root string
	// BasePath is the path the application is mounted under, such as "/app".
	BasePath string
	// URL is the full URL of the current request, with its query. It is used
	// when a method is given no URL.
	URL string
	// RouteKey is the translation key ("routes.about") of the route that
	// matched the current request, or "".
	RouteKey string
	// Attributes are the route parameters of the current request.
	Attributes map[string]any
	// Patterns are the URI patterns of the application's routes ("/{locale}/post/{id}"),
	// only used to recover route attributes from a URL that is not the
	// current one. Optional.
	Patterns []string
	// AcceptLanguage is the Accept-Language header, for [Localization.Current].
	AcceptLanguage string
	// RemoteHost is the REMOTE_HOST of the request, for [Localization.Current].
	RemoteHost string
}

// LocalizedRoutable is implemented by route attribute values that have a
// translated route key per locale, for example a model with a slug in each
// language (LocalizedUrlRoutable in the PHP package).
type LocalizedRoutable interface {
	LocalizedRouteKey(locale string) string
}

// RouteKeyer is implemented by route attribute values that have one route
// key (UrlRoutable in the PHP package).
type RouteKeyer interface {
	RouteKey() string
}

// URLOption customizes [Localization.LocalizedURL].
type URLOption func(*urlOptions)

type urlOptions struct {
	attrs map[string]any
	force bool
}

// WithAttributes gives the route attributes to substitute into translated
// routes. Without it they are taken from the URL, or the Context.
func WithAttributes(attrs map[string]any) URLOption {
	return func(o *urlOptions) { o.attrs = attrs }
}

// ForceLocale keeps the locale prefix even when it is the hidden default locale.
func ForceLocale() URLOption { return func(o *urlOptions) { o.force = true } }

// Current returns the current locale of c: its Locale when set; else, when
// Accept-Language is used, the negotiated locale; else the default locale.
func (l *Localization) Current(c Context) string {
	if c.Locale != "" {
		return c.Locale
	}
	if l.cfg.UseAcceptLanguageHeader && c.AcceptLanguage != "" {
		return l.Negotiate(c.AcceptLanguage, c.RemoteHost)
	}
	return l.cfg.DefaultLocale
}

// LocalizedURL returns rawURL (the current URL when empty) in locale
// (getLocalizedURL). It replaces or adds the locale prefix, respects the
// hidden default locale and the URL aliases, keeps the query string and the
// fragment, and, when the path is a translated route, translates its segments.
// It returns [ErrUnsupportedLocale] for a locale that is not supported.
func (l *Localization) LocalizedURL(c Context, locale, rawURL string, opts ...URLOption) (string, error) {
	if !l.IsSupported(locale) {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedLocale, locale)
	}
	return l.localize(c, l.FromURLCode(locale), rawURL, false, opts)
}

// NonLocalizedURL returns rawURL (the current URL when empty) without a
// locale prefix (getNonLocalizedURL).
func (l *Localization) NonLocalizedURL(c Context, rawURL string) string {
	u, _ := l.localize(c, "", rawURL, true, nil)
	return u
}

func (l *Localization) localize(c Context, locale, rawURL string, strip bool, opts []URLOption) (string, error) {
	var o urlOptions
	for _, f := range opts {
		f(&o)
	}
	current := l.Current(c)
	attrs := o.attrs
	if len(attrs) == 0 && !strip {
		attrs = l.extractAttributes(c, rawURL, locale)
	}

	var query, fragment string
	var abs string
	if rawURL == "" {
		cur := c.URL
		if cur == "" {
			cur = "/"
		}
		abs = l.absolute(c, cur)
		u := parseLoose(abs)
		query, fragment = u.RawQuery, u.Fragment
		if !strip && c.RouteKey != "" {
			if route, ok := l.RouteURL(c, locale, c.RouteKey, attrs, o.force); ok {
				return withTail(route, query, fragment), nil
			}
		}
	} else {
		abs = l.absolute(c, rawURL)
		u := parseLoose(abs)
		query, fragment = u.RawQuery, u.Fragment
	}

	u := parseLoose(abs)
	u.RawQuery, u.Fragment = "", ""

	if !strip {
		if key, ok := l.findTranslatedRouteByURL(c, current, u, attrs); ok {
			if route, ok := l.RouteURL(c, locale, key, attrs, o.force); ok {
				return withTail(route, query, fragment), nil
			}
		}
	}

	path := u.EscapedPath()
	hadLeadingSlash := strings.HasPrefix(path, "/")
	path = "/" + strings.TrimLeft(path, "/")
	if base := strings.Trim(c.BasePath, "/"); base != "" {
		if rest, ok := cutBase(path, "/"+base); ok {
			path = rest
		}
	}
	rest, urlLocale, _ := l.stripLocale(path)
	if urlLocale == "" {
		urlLocale = l.cfg.DefaultLocale
	}
	rest = strings.TrimLeft(rest, "/")

	if !strip {
		if key, ok := l.findTranslatedRouteByPath(rest, urlLocale); ok {
			if route, ok := l.RouteURL(c, locale, key, attrs, o.force); ok {
				return withTail(route, query, fragment), nil
			}
		}
		if o.force || locale != l.cfg.DefaultLocale || !l.cfg.HideDefaultLocaleInURL {
			rest = l.URLCode(locale) + "/" + rest
		}
	}

	if base := strings.Trim(c.BasePath, "/"); base != "" {
		rest = base + "/" + rest
	}
	rest = strings.TrimRight(rest, "/")
	if hadLeadingSlash || u.Host != "" {
		rest = "/" + rest
	}
	if u.Host != "" || u.Scheme != "" {
		if rest == "" {
			rest = "/"
		}
		u.Path, u.RawPath = "", ""
		out := (&url.URL{Scheme: u.Scheme, User: u.User, Host: u.Host}).String() + rest
		return withTail(out, query, fragment), nil
	}
	return withTail(rest, query, fragment), nil
}

// RouteURL returns the URL of the translated route key in locale
// (getURLFromRouteNameTranslated): the locale prefix, then the translated
// segment with attrs substituted for {name} and {name?}. The second result is
// false when there is nothing to build: the default locale is hidden and the
// key has no translation. The locale must be supported, otherwise the URL is
// built with the default locale.
func (l *Localization) RouteURL(c Context, locale, key string, attrs map[string]any, force bool) (string, bool) {
	if !l.IsSupported(locale) {
		locale = l.cfg.DefaultLocale
	}
	locale = l.FromURLCode(locale)
	route := ""
	if force || !l.IsHiddenDefault(locale) {
		route = "/" + l.URLCode(locale)
	}
	if l.translator != nil && l.translator.Has(key, locale) {
		route += "/" + l.translator.Get(key, locale)
		route = l.substitute(attrs, route, locale)
	}
	if route == "" {
		return "", false
	}
	return strings.TrimRight(l.absolute(c, route), "/"), true
}

// Trans registers key as a translated route and returns its segment in
// locale (transRoute). Registered keys are found again when a URL of such a
// route is localized. An untranslated key returns the key.
func (l *Localization) Trans(key, locale string) string {
	l.mu.Lock()
	found := false
	for _, k := range l.routes {
		if k == key {
			found = true
			break
		}
	}
	if !found {
		l.routes = append(l.routes, key)
	}
	l.mu.Unlock()
	if l.translator == nil {
		return key
	}
	return l.translator.Get(key, locale)
}

// TranslatedRoutes returns the registered route keys in registration order.
func (l *Localization) TranslatedRoutes() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return append([]string(nil), l.routes...)
}

// RouteKeyFromPath returns the registered route key whose translated segment,
// with attributes substituted, equals path in the current locale
// (getRouteNameFromAPath). The path may be a full URL.
func (l *Localization) RouteKeyFromPath(c Context, rawPath string) (string, bool) {
	if l.translator == nil {
		return "", false
	}
	attrs := l.extractAttributes(c, rawPath, "")
	u := parseLoose(rawPath)
	path := u.Path
	cur := l.Current(c)
	path = strings.Trim(strings.Replace(path, "/"+l.URLCode(cur)+"/", "", 1), "/")
	for _, key := range l.TranslatedRoutes() {
		seg := l.substitute(attrs, l.translator.Get(key, cur), cur)
		if strings.Trim(seg, "/") == path {
			return key, true
		}
	}
	return "", false
}

func (l *Localization) findTranslatedRouteByPath(path, locale string) (string, bool) {
	if l.translator == nil {
		return "", false
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		decoded = path
	}
	for _, key := range l.TranslatedRoutes() {
		if l.translator.Has(key, locale) && l.translator.Get(key, locale) == decoded {
			return key, true
		}
	}
	return "", false
}

func (l *Localization) findTranslatedRouteByURL(c Context, current string, u *url.URL, attrs map[string]any) (string, bool) {
	if l.translator == nil {
		return "", false
	}
	target := l.strippedPath(u.Path)
	if target == "" {
		return "", false
	}
	for _, key := range l.TranslatedRoutes() {
		route, ok := l.RouteURL(c, current, key, attrs, false)
		if !ok {
			continue
		}
		ru := parseLoose(route)
		if l.strippedPath(ru.Path) == target {
			return key, true
		}
	}
	return "", false
}

// strippedPath removes the locale prefix of a decoded path and the slashes around it.
func (l *Localization) strippedPath(path string) string {
	rest, _, _ := l.stripLocale("/" + strings.TrimLeft(path, "/"))
	return strings.Trim(rest, "/")
}

// stripLocale removes a leading "/<locale>" segment of an escaped path. It
// returns the rest, which starts with "/" unless the path was just the locale,
// the locale it found (not its URL code) and whether there was one.
func (l *Localization) stripLocale(path string) (rest, locale string, found bool) {
	trimmed := strings.TrimLeft(path, "/")
	seg, tail, hasTail := strings.Cut(trimmed, "/")
	if loc, ok := l.fromURL[seg]; ok {
		if hasTail {
			return "/" + tail, loc, true
		}
		return "", loc, true
	}
	return path, "", false
}

func (l *Localization) absolute(c Context, uri string) string {
	if u := parseLoose(uri); u.Scheme != "" && u.Host != "" {
		return uri
	}
	if !strings.HasPrefix(uri, "/") {
		uri = "/" + uri
	}
	root := strings.TrimRight(c.Root, "/")
	base := strings.Trim(c.BasePath, "/")
	if root != "" && base != "" && !strings.HasPrefix(strings.TrimLeft(uri, "/"), base+"/") && strings.TrimLeft(uri, "/") != base {
		root += "/" + base
	}
	return root + uri
}

func cutBase(path, base string) (string, bool) {
	if path == base {
		return "/", true
	}
	if strings.HasPrefix(path, base+"/") {
		return path[len(base):], true
	}
	return path, false
}

func parseLoose(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		return &url.URL{Path: s}
	}
	return u
}

func withTail(u, query, fragment string) string {
	if query != "" {
		u += "?" + query
	}
	if fragment != "" {
		u += "#" + fragment
	}
	return u
}

var optionalSegment = regexp.MustCompile(`/\{\w+\?\}`)

func (l *Localization) substitute(attrs map[string]any, route, locale string) string {
	for key, value := range attrs {
		s := attributeString(value, locale)
		if s == "" {
			route = strings.ReplaceAll(route, "/{"+key+"?}", "")
		}
		route = strings.ReplaceAll(route, "{"+key+"}", url.PathEscape(s))
		route = strings.ReplaceAll(route, "{"+key+"?}", url.PathEscape(s))
	}
	return optionalSegment.ReplaceAllString(route, "")
}

func attributeString(v any, locale string) string {
	switch t := v.(type) {
	case nil:
		return ""
	case LocalizedRoutable:
		return t.LocalizedRouteKey(locale)
	case RouteKeyer:
		return t.RouteKey()
	case string:
		return t
	default:
		return fmt.Sprint(v)
	}
}
