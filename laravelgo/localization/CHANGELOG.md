# Changelog

## v0.1.0

- Laravel Go package: reads `LOCALIZATION_*` settings, registers the core service (`localization.From(ctx)`).
- `Package.Routes` registers routes per locale (prefix, names `<locale>.<name>`), `Group.Path` and `Group.GetT` for translated segments.
- Middleware `SetLocale`, `RedirectFilter`, `SessionRedirect`, `CookieRedirect`.
- `For(ctx)` helper (locale, direction, URLs, language selector), template functions, commands `localization:locales` and `localization:routes`.
