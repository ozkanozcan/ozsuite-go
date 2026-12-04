package localization

import "strings"

// Decision is the answer of the redirect rules of the session and cookie
// middlewares.
type Decision struct {
	// Locale is the locale the rules settled on.
	Locale string
	// Store is true when Locale must be remembered (put in the session, or in
	// the cookie) even though the request is not redirected.
	Store bool
	// Redirect is the URL to answer with, status 302 and the header
	// "Vary: Accept-Language". Empty means let the request through.
	Redirect string
}

// firstSegment returns the first segment of a request path.
func firstSegment(path string) string {
	seg, _, _ := strings.Cut(strings.TrimLeft(path, "/"), "/")
	return seg
}

// FilterRedirect decides the work of the redirect filter middleware
// (LaravelLocalizationRedirectFilter): a URL that starts with the hidden
// default locale is redirected to the same URL without it. Ignored requests
// (see [Localization.Ignored]) are not redirected. It returns the target and
// true when the request must be redirected (status 302).
func (l *Localization) FilterRedirect(c Context, method, path string) (string, bool) {
	if l.Ignored(method, path) {
		return "", false
	}
	seg := firstSegment(path)
	if l.IsSupported(seg) && l.IsHiddenDefault(l.FromURLCode(seg)) {
		return l.NonLocalizedURL(c, ""), true
	}
	return "", false
}

// Remember decides the work of the session and cookie redirect middlewares
// (LocaleSessionRedirect, LocaleCookieRedirect). stored is the locale that the
// session or the cookie holds, or "". The rules:
//
//  1. A URL that starts with a supported locale stores that locale (the
//     value is the URL segment, as the PHP package stores it) and passes.
//  2. Without a stored locale, when the default locale is hidden and
//     Accept-Language is used, the negotiated locale is stored.
//  3. The stored locale, or else the current one, is redirected to its
//     localized URL unless it is the hidden default locale.
//
// Ignored requests pass. The locale is only used when it is supported.
func (l *Localization) Remember(c Context, method, path, stored string) Decision {
	if l.Ignored(method, path) {
		return Decision{}
	}
	if seg := firstSegment(path); l.IsSupported(seg) {
		return Decision{Locale: seg, Store: true}
	}
	locale := stored
	store := false
	if locale == "" && l.HideURLAndAcceptHeader() {
		locale = l.Negotiate(c.AcceptLanguage, c.RemoteHost)
		store = true
	}
	if locale == "" {
		locale = l.Current(c)
	}
	if locale != "" && l.IsSupported(locale) && !l.IsHiddenDefault(l.FromURLCode(locale)) {
		target, err := l.LocalizedURL(c, locale, "")
		if err != nil {
			return Decision{Locale: locale, Store: store}
		}
		return Decision{Locale: locale, Store: store, Redirect: target}
	}
	return Decision{Locale: locale, Store: store}
}

// Alternate is one entry of a language selector.
type Alternate struct {
	// Locale is the supported locale.
	Locale Locale
	// URL is the current page in that locale.
	URL string
	// Current is true for the current locale.
	Current bool
}

// Alternates returns the current page in every supported locale, in the order
// of Config.Order. It is the data of a language selector and of hreflang
// links. A locale whose URL cannot be built is left out.
func (l *Localization) Alternates(c Context, opts ...URLOption) []Alternate {
	current := l.Current(c)
	var out []Alternate
	for _, loc := range l.Ordered() {
		u, err := l.LocalizedURL(c, loc.Code, "", opts...)
		if err != nil {
			continue
		}
		out = append(out, Alternate{Locale: loc, URL: u, Current: loc.Code == current})
	}
	return out
}
