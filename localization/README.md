# localization

Locale URL prefixes, Accept-Language negotiation, localized URL building and translated route segments for Go.
Standard library only, no framework needed. Part of OzSuite for Go.
It is the Go counterpart of [`mcamara/laravel-localization`](https://github.com/mcamara/laravel-localization)
by mcamara and its contributors.

For Laravel Go (routes per locale, middleware, helpers) use the adapter [laravelgo/localization](../laravelgo/localization).
A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/localization](../laravelgo/localization) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/localization
```

Requires Go 1.24 or newer.

## Usage

```go
locales, _ := localization.Pick("en", "es", "tr") // built-in table of 297 locales
cfg := localization.DefaultConfig()
cfg.Locales = locales
cfg.HideDefaultLocaleInURL = true

l, err := localization.New(cfg, localization.WithTranslator(localization.MapTranslator{
	"en": {"routes.about": "about", "routes.view": "view/{id}"},
	"es": {"routes.about": "acerca", "routes.view": "ver/{id}"},
}))
l.Trans("routes.about", "en") // register translated route keys
l.Trans("routes.view", "en")

c := localization.Context{Locale: "en", Root: "https://example.com"}
l.LocalizedURL(c, "es", "https://example.com/about")   // https://example.com/es/acerca
l.NonLocalizedURL(c, "https://example.com/es/acerca")  // https://example.com/acerca
l.RouteURL(c, "es", "routes.view", map[string]any{"id": 7}, false) // https://example.com/es/ver/7
l.Negotiate("tr-TR,tr;q=0.9,en;q=0.5", "")             // "tr"
l.Alternates(c)                                         // language selector and hreflang data
```

Redirect decisions are plain functions of the request: `FilterRedirect` (strip a hidden default prefix) and
`Remember` (session or cookie locale, negotiation, redirect). A route attribute can implement `LocalizedRoutable`
(`LocalizedRouteKey(locale)`) to give a different value per locale. `LoadJSON` reads `lang/<locale>/<file>.json`.

## Configuration

| Field | PHP key | Meaning |
| --- | --- | --- |
| `Locales` | `supportedLocales` | Supported locales; the first answers `*`. |
| `DefaultLocale` | `app.locale` | Must be supported. |
| `UseAcceptLanguageHeader` | `useAcceptLanguageHeader` | Negotiate from the header. Default `true`. |
| `HideDefaultLocaleInURL` | `hideDefaultLocaleInURL` | No prefix for the default locale. |
| `Order` | `localesOrder` | Order of selectors. |
| `Mapping` | `localesMapping` | URL aliases, such as `{"en-GB": "en"}`. |
| `URLsIgnored` | `urlsIgnored` | Ignored paths with `*`. Default empty (PHP: `/skipped`). |
| `HTTPMethodsIgnored` | `httpMethodsIgnored` | Default POST, PUT, PATCH, DELETE. |

## Coverage

Of mcamara/laravel-localization: about 85% of the features, see the adapter README for the Laravel parts.

| Feature | Status |
| --- | --- |
| Supported locales, default locale, order, mapping, hidden default | Done |
| Locale name, native, script, regional, direction | Done |
| `getLocalizedURL`, `getNonLocalizedURL`, `localizeURL`, force default | Done |
| Translated routes (`transRoute`, `getURLFromRouteNameTranslated`, `getRouteNameFromAPath`) | Done |
| `LocalizedUrlRoutable`, `UrlRoutable`, `routes.translation` event | Done (`LocalizedRoutable`, `RouteKeyer`, `AttributeHook`) |
| `LanguageNegotiator` | Done |
| Redirect filter, session and cookie redirect rules | Done (as decisions) |
| Ignored URLs and methods | Done |
| Route cache commands, `setlocale` and UTF-8 suffix, `ROUTING_LOCALE` | Not applicable |
| intl `acceptFromHttp` fallback | Not done (redundant) |

Differences: the default ignored URL list is empty; locale URL aliases are also used when building translated route URLs;
parameter values are URL-escaped; a leftover URL segment no longer matches a route pattern.

## Testing

```shell
go test -race ./...
```

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-localization): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
