# Changelog

## v0.1.1 - Link rel per link kind

- Profiles registered with `Config.AddProfile` can use the new link `rel` settings of the core `v0.1.1`:
  `ExternalLinkRel` with `InternalHosts` (a `rel` for external links only) and `KeepRel` (author `rel` tokens that are
  on an allow list). No new environment variables and no API change in this module; it needs core `v0.1.1`.

## v0.1.0 - Initial release

- `Package` with `New(configure ...func(*Config))` and `Register`: reads `PURIFIER_PROFILE`, `PURIFIER_MODE`,
  `PURIFIER_NOFOLLOW` and `PURIFIER_MAX_LENGTH`, adds profiles from code with `Config.AddProfile`, builds the
  `Purifier` and registers it as a service. A bad setting stops the application from starting.
- `From(ctx)`, `Clean(ctx, html)` and `CleanWith(ctx, html, profile)`.
- The `purify` template function: `{{purify .Body}}` and `{{purify .Body "comment"}}`, returning `template.HTML`.
- `CleanInput` middleware that cleans chosen query and body fields (dot paths with `*` wildcards) through the
  request's `Transform`, without reading the body early.
- `NoHTML` validation rule.
- `CleanStruct` for `purify` struct tags, and `CleanValues` and `CleanValuesWith` for model hooks.
- Re-exports of the core types, presets, constants and sentinel errors.
