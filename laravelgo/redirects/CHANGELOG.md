# Changelog

## v0.1.0 - Initial release

- Laravel Go package: reads `REDIRECT_404_*` settings, builds the core `Redirector` from `Config.Rules` or a custom
  `Source`, registers it as a service (`redirects.From(ctx)`).
- Global `Middleware` that replaces a 404 response with the matching rule's redirect or 410.
- Rules with `{name}`, `{name?}`, `{name*}` and `*` patterns and target substitution (core feature), re-exported `ParsePattern`, `ExpandTarget` and the pattern errors.
- `REDIRECT_404_STATUS_CODES` and `REDIRECT_404_ALL_ERRORS` choose which response statuses trigger a lookup (default 404 only).
