# Changelog

## v0.1.0

- Initial release. Supported locales (with the 297-locale table of the PHP package), hidden default locale, locale URL aliases, locale order.
- `Negotiate`: Accept-Language negotiation like the PHP `LanguageNegotiator`.
- `LocalizedURL`, `NonLocalizedURL`, `RouteURL`, translated route segments with `{param}` and `{param?}`, `LocalizedRoutable`, attribute hook, route attribute recovery from patterns, base path support.
- `FilterRedirect` and `Remember`: the decisions of the redirect filter, session and cookie middlewares.
- `Alternates` for language selectors and hreflang links, `Ignored` for ignored paths and methods.
- `MapTranslator` and `LoadJSON` for translated route segments.
