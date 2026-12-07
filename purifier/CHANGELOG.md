# Changelog

## v0.1.1 - Link rel per link kind

### Added

- `Profile.ExternalLinkRel` and `Profile.InternalHosts`: a `rel` value for external links only. Relative links,
  `mailto:` and `tel:` links and absolute links to a listed host (compared without case, port, user info or trailing
  dot; `//host/x`, backslash and whitespace tricks are read the way a browser reads them) are internal and get none.
  Anything that cannot be classified with certainty is external. Setting it replaces the profile's rel for every link
  (`NoReferrer` included), `NoFollow` still applies to every link, and a link with `target="_blank"` always gets
  `noopener`.
- `Profile.KeepRel`: keep the tokens of an author's `rel` that are on an allow list (`nofollow`, `ugc`, `sponsored`
  ...), written in lowercase after the profile's own value; everything else is dropped and no empty `rel` is written.
  Only on `a`, and a link that has nothing but a `rel` is still dropped.
- Both settings work on profiles registered with `WithProfile` and, in the Laravel Go adapter, `Config.AddProfile`.

### Changed

- Nothing changes for existing profiles: the new settings are off in every preset and the default output is identical.

## v0.1.0 - Initial release

- `Purifier`: named, compiled profiles with the presets `default`, `strict`, `comment`, `rich-text` and `text`,
  `WithProfile`, `WithDefaultProfile` and `WithProfileTransform`. Safe for concurrent use, no package-level state.
- `Profile`: an immutable builder for tags, attributes, classes, URL schemes, style properties, `rel`, `target`,
  relative URLs, comments, id prefix, strip or escape mode and a length limit. `ParseAllowed` reads the
  `HTML.Allowed` syntax of the PHP packages.
- `Clean`, `CleanWith`, `CleanBytes`, `CleanInPlace`, `CleanSlice`, `CleanMap`, `CleanAny`, `CleanStruct` (the `purify`
  struct tag) and `ContainsMarkup`.
- Always blocked: script, style, iframe, object, embed, svg, math, template and similar tags, `on*`, `srcdoc` and `rel`
  attributes, unchecked URL attributes, and the `javascript:` and `vbscript:` schemes. Well nested output.
- Sentinel errors (`ErrUnknownProfile`, `ErrInvalidConfig`, `ErrInvalidTarget`, `ErrUnsupportedField`) and typed
  `*ProfileError` and `*OptionError`.
- Sanitizing by `github.com/microcosm-cc/bluemonday` v1.0.27, with `golang.org/x/net` v0.50.0.
