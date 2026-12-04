package localization

import (
	"fmt"
	"net/http"
	"strings"
)

// Config is the package's settings, like config/laravellocalization.php of the PHP package.
type Config struct {
	// Locales are the supported locales in configuration order. The first one
	// is what a "*" Accept-Language answers. Required.
	Locales []Locale
	// DefaultLocale is the application's default locale (the PHP package reads
	// app.locale). It must be one of Locales.
	DefaultLocale string
	// UseAcceptLanguageHeader negotiates the locale from the Accept-Language
	// header when the URL names none.
	UseAcceptLanguageHeader bool
	// HideDefaultLocaleInURL leaves the prefix off URLs of the default locale.
	HideDefaultLocaleInURL bool
	// Order lists locale codes in the order language selectors should show
	// them. Locales that are not listed follow in configuration order.
	Order []string
	// Mapping maps a locale code to the code used in URLs, for example
	// {"en-GB": "en"} serves the locale en-GB under /en. An entry whose key is
	// not a supported locale but whose value is one is a negotiation alias:
	// the Accept-Language value "en-GB" then selects the locale "uk".
	Mapping map[string]string
	// URLsIgnored are paths that are never localized, matched with "*"
	// wildcards after trimming "/" (the pattern "/" matches the root only).
	URLsIgnored []string
	// HTTPMethodsIgnored are methods that are never localized.
	HTTPMethodsIgnored []string
}

// DefaultConfig returns the PHP package's defaults without locales:
// Accept-Language negotiation on, default locale visible, no ignored paths
// (the PHP file ignores the example path "/skipped") and POST, PUT, PATCH and
// DELETE ignored.
func DefaultConfig() Config {
	return Config{
		DefaultLocale:           "en",
		UseAcceptLanguageHeader: true,
		HTTPMethodsIgnored:      []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
	}
}

func (c Config) validate() error {
	if len(c.Locales) == 0 {
		return ErrNoSupportedLocales
	}
	seen := map[string]bool{}
	for _, l := range c.Locales {
		switch {
		case strings.TrimSpace(l.Code) == "":
			return fmt.Errorf("%w: a locale has no code", ErrInvalidConfig)
		case strings.ContainsAny(l.Code, "/ ?#"):
			return fmt.Errorf("%w: locale code %q contains a character that cannot be in a URL segment", ErrInvalidConfig, l.Code)
		case seen[l.Code]:
			return fmt.Errorf("%w: locale %q is listed twice", ErrInvalidConfig, l.Code)
		}
		seen[l.Code] = true
	}
	if !seen[c.DefaultLocale] {
		return fmt.Errorf("%w: default locale %q is not in the supported locales", ErrUnsupportedLocale, c.DefaultLocale)
	}
	for _, code := range c.Order {
		if !seen[code] {
			return fmt.Errorf("%w: order names %q, which is not a supported locale", ErrInvalidConfig, code)
		}
	}
	for code, url := range c.Mapping {
		if url == "" || strings.ContainsAny(url, "/ ?#") {
			return fmt.Errorf("%w: mapping of %q is %q, which cannot be a URL segment", ErrInvalidConfig, code, url)
		}
		if !seen[code] {
			// An alias of a header value, such as {"en-GB": "uk"} when only
			// "uk" is supported: it only takes part in negotiation.
			if !seen[url] {
				return fmt.Errorf("%w: mapping names %q, which is not a supported locale, and %q is not one either", ErrInvalidConfig, code, url)
			}
			continue
		}
		if seen[url] && url != code {
			return fmt.Errorf("%w: mapping of %q to %q clashes with that locale", ErrInvalidConfig, code, url)
		}
	}
	urls := map[string]string{}
	for _, l := range c.Locales {
		u := l.Code
		if m, ok := c.Mapping[l.Code]; ok {
			u = m
		}
		if prev, dup := urls[u]; dup {
			return fmt.Errorf("%w: locales %q and %q share the URL code %q", ErrInvalidConfig, prev, l.Code, u)
		}
		urls[u] = l.Code
	}
	return nil
}
