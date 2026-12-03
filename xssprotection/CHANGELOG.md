# Changelog

## v0.1.0

- `Protector` with `New(opts ...Option)`: cleans input values against XSS with the purifier module.
- `CleanString`, `Value` (per key and value, honoring skip keys and the replace mode) and `CleanMap` (decoded JSON or
  forms, returns a cleaned copy and a `Result` with the malicious dot-path keys and their original values).
- Malicious means more than re-escaping: `Tom & Jerry` and `1 < 2` pass, scripts, event handlers, javascript: links,
  unknown tags, comments and tags that never end are found. Compared with the `golang.org/x/net/html` tokenizer.
- Invisible and URL-encoded control characters are removed; Blade echo statements (`{{ }}`, `{!! !!}`, `{{{ }}}`,
  configurable) are removed unless allowed. Passes repeat until stable, so removals cannot rebuild a tag or an echo.
- Options: `WithProfile`, `WithPurifier`, `WithEvilTags`, `WithEvilAttributes`, `WithBladeEchoes`, `WithBladeEchoTags`,
  `WithCompletelyReplace`, `WithSkipKeys` (dot paths with `*`), `WithSkipKeyFunc`. `KeyMatches` and `DefaultBladeEchoTags`.
- Fuzz test for idempotence.
