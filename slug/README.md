# slug

URL slugs for Go: transliteration that is correct for Turkish, German and Cyrillic, optional Unicode slugs, length
limits, reserved words and unique slugs (`post`, `post-2`, `post-3`). Standard library only, no framework and no
database needed. Part of OzSuite for Go. It is the Go counterpart of the `laravel-slug` Rust crate.

For Laravel Go models (slug filled automatically on create) use the adapter module, see
[laravelgo/slug](../laravelgo/slug). This is a community package, not an official Laravel package.

**PHP counterparts:** [spatie/laravel-sluggable](https://github.com/spatie/laravel-sluggable) and
[cviebrock/eloquent-sluggable](https://github.com/cviebrock/eloquent-sluggable). This module covers their slug
engine and uniqueness logic (separator, max length, reserved slugs, unique suffixes, custom engine and suffix
strategy). Model traits, route binding and multiple slug columns per model are not part of the core; the adapter
covers the model side for Laravel Go.

**Laravel Go compatibility:** the adapter module [laravelgo/slug](../laravelgo/slug) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/slug
```

Requires Go 1.24 or newer.

## Usage

```go
slug.Slugify("Hello, World!")        // hello-world
slug.Slugify("Привет, мир!")         // privet-mir

s, err := slug.New(slug.Options{Locale: slug.LocaleTurkish, MaxLength: 40})
if err != nil {
	return err // wraps slug.ErrInvalidOptions
}
s.Slugify("İstanbul'da Çarşı, Şeker ve Öğüt") // istanbulda-carsi-seker-ve-ogut

g, _ := slug.New(slug.Options{Locale: slug.LocaleGerman})
g.Slugify("Über Größe") // ueber-groesse
```

Transliteration runs **before** lowercasing, so `İ` becomes `i` and not `i` plus a combining dot.

| Input | Default | `LocaleTurkish` | `LocaleGerman` |
| --- | --- | --- | --- |
| `ç ğ ı İ ö ş ü` | `c g i i o s u` | `c g i i o s u` | `c g i i oe s ue` |
| `ä ö ü ß` | `a o u ss` | `a o u ss` | `ae oe ue ss` |
| `ж х щ ь` | `zh kh shch` (sign dropped) | same | same |

Other locales: `LocaleDanish` (also Norwegian, `æ ø å` to `ae oe aa`) and `LocaleUkrainian`. `slug.ParseLocale`
accepts `tr`, `tr_TR`, `de-AT`, `nb` and friends.

### Options

`Options` is a plain struct whose zero value is a useful configuration (ASCII, lowercase, `-`, no limit), so fields
are named for the non-default choice.

| Field | Default | Meaning |
| --- | --- | --- |
| `Separator` | `-` | Between words and before the unique suffix. |
| `MaxLength` | 0 (none) | Longest slug in characters, before the unique suffix. |
| `BreakWords` | false | Cut in the middle of a word. Default cuts on a word boundary: `my source string` at 12 is `my-source`. |
| `KeepCase` | false | Do not lowercase. |
| `KeepUnicode` | false | Keep letters of any script instead of ASCII. |
| `Locale` | default | Transliteration language. |
| `Reserved` | none | Slugs that may never be used as they are (case-insensitive). |
| `Replace` | none | Literal replacements before transliteration, for example `{From: "&", To: " and "}`. |
| `FirstSuffix` | 2 | First suffix for a taken slug. |
| `SuffixSeparator` | `Separator` | A different separator for the suffix only. |
| `Method` | none | Replaces the built-in engine. |
| `Suffix` | none | Replaces the numeric suffix. |

`Truncate`, `SlugifyParts` (several source values joined with a space), `IsReserved` and `IsValid` (is this string
already shaped like a slug?) are methods of the `Slugifier`.

### Unique slugs

Two callbacks, pick the one that fits your store.

```go
// One existence check per candidate: post, then post-2, post-3 ...
slugStr, err := s.Unique(ctx, title, func(ctx context.Context, candidate string) (bool, error) {
	return repo.SlugExists(ctx, candidate)
})

// One lookup for every similar slug (a database does it in a single query).
slugStr, err = s.UniqueSimilar(ctx, title, func(ctx context.Context, base, sep string) ([]string, error) {
	return repo.SlugsLike(ctx, base, sep) // slug = base OR slug LIKE 'base-%'
})
```

`Unique` fills gaps (`post`, `post-3` exist, answer `post-2`). `UniqueSimilar` returns the base when it is free and
otherwise one more than the highest numeric suffix in use, like the PHP packages. In both, a reserved slug counts as
taken. The suffix is not counted in `MaxLength`, so leave a few characters of room in the column. Two concurrent
requests can still pick the same slug: keep a unique index and retry on a violation. `slug.ExistsIn` and
`slug.SimilarIn` give in-memory callbacks for tests.

## Error handling

Errors are sentinels for `errors.Is`: `ErrEmptySlug` (nothing to build a slug from), `ErrLookup` (your callback
failed; the original error is wrapped too), `ErrSuffixTaken` (a custom suffix collided), `ErrSuffixExhausted`,
`ErrInvalidOptions` and `ErrUnknownLocale`. A canceled context stops the exists-based search and returns the
context error.

## What is not covered

- Transliteration tables are hand-written (the core uses only the standard library): Latin diacritics, Cyrillic and
  Greek are covered. Scripts such as Arabic, Hebrew or CJK become word separators; use `KeepUnicode`, `Replace` or
  `Method` for them.
- No model integration or multiple slug columns here; see the Laravel Go adapter.

## Testing

```shell
go test ./...
```

The tests need no network or database.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-slug): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
