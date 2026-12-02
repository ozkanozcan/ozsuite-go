# Changelog

## v0.1.0 - Initial release

- `Slugifier` with `Options`: separator, maximum length (word-aware), case, Unicode or ASCII output,
  locale, reserved slugs, literal replacements, custom engine.
- Transliteration for Turkish, German, Danish, Ukrainian, Cyrillic, Greek and Latin diacritics,
  run before lowercasing so the dotted capital I is handled correctly.
- Unique slugs with an `exists` callback (`Unique`) or a one-query `similar` callback (`UniqueSimilar`),
  custom suffix strategy, `ExistsIn` and `SimilarIn` helpers for tests.
- `IsValid` to check the shape of a slug.
- Sentinel errors: `ErrEmptySlug`, `ErrLookup`, `ErrSuffixTaken`, `ErrSuffixExhausted`,
  `ErrInvalidOptions`, `ErrUnknownLocale`.
