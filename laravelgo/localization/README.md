# laravelgo/localization

Locale URL prefixes for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[localization](../../localization) core module. Part of OzSuite for Go.
Laravel Go counterpart of [`mcamara/laravel-localization`](https://github.com/mcamara/laravel-localization) by mcamara and contributors.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/localization
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0.

```go
pkg := localization.New(func(cfg *localization.Config) {
	cfg.Translations = localization.MapTranslator{
		"en": {"routes.about": "about"},
		"es": {"routes.about": "acerca"},
	}
	// or cfg.TranslationsFS = os.DirFS("."), with lang/<locale>/routes.json
})

// bootstrap/app.go: Packages: []laravel.Package{pkg}
// routes function (the web group, so sessions exist):
pkg.Routes(route, func(g *localization.Group) {
	g.Get("/", home).Name("home")      // "en.home", "es.home"
	g.GetT("routes.about", about)      // /en/about, /es/acerca
}, localization.RedirectFilter{}, localization.SessionRedirect{})
```

`Routes` calls your function once per locale with a router prefixed by the locale (no prefix for a hidden default
locale, which is also registered under its prefix so `RedirectFilter` can redirect it). In handlers and templates:

```go
h := localization.For(r.Context())
h.Locale(); h.Direction(); h.URL("es"); h.Alternates() // language selector
```

Template functions: `locale`, `direction`, `locales`, `localizedURL "es"`, `nonLocalizedURL`.
Commands: `localization:locales`, `localization:routes <locale>` (like `route:trans:list`).

## Configuration

See [.env.example](.env.example).

| Variable | Default |
| --- | --- |
| `LOCALIZATION_LOCALES` | the default locale |
| `LOCALIZATION_DEFAULT_LOCALE` | `APP_LOCALE`, else `en` |
| `LOCALIZATION_USE_ACCEPT_LANGUAGE_HEADER` | `true` |
| `LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL` | `false` |
| `LOCALIZATION_LOCALES_ORDER`, `LOCALIZATION_LOCALES_MAPPING` | empty |
| `LOCALIZATION_URLS_IGNORED`, `LOCALIZATION_HTTP_METHODS_IGNORED` | empty, `POST,PUT,PATCH,DELETE` |
| `LOCALIZATION_COOKIE_NAME`, `LOCALIZATION_SESSION_KEY` | `locale` |

## Coverage

About 80% of mcamara/laravel-localization including its Laravel integration.

| Feature | Status |
| --- | --- |
| Config, provider registration, service | Done (env + `Config`, `From`) |
| `LaravelLocalizationRedirectFilter`, `LocaleSessionRedirect`, `LocaleCookieRedirect` | Done |
| `LaravelLocalizationRoutes` (route key of the current route) | Done, derived from the route name |
| `setLocale` from the URL segment | Done (`SetLocale`) |
| Localized routes, translated segments, URL helpers, selector data | Done |
| Commands `route:trans:list` | Done as `localization:routes` |
| `route:trans:cache` and `clear`, `ROUTING_LOCALE`, `setlocale()` | Not applicable (routes are not cached per locale) |
| `LaravelLocalizationViewPath` | Not done (no view path stack in the framework) |
| Application locale and translator switch | Not done: Laravel Go has no locale setting, read `For(ctx).Locale()` |
| Attribute recovery of other URLs | Needs `Config.RoutePatterns` |

## Testing

```shell
go test -race ./...
```

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
