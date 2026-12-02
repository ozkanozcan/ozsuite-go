# Changelog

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
