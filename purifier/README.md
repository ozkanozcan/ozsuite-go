# purifier

HTML sanitizing for Go with a PHP-package-like API: named profiles, allowed tags, attributes, classes, style
properties and URL schemes, safe links, helpers for strings, slices, maps, decoded JSON and tagged struct fields.
Part of OzSuite for Go. It is the Go counterpart of the PHP packages
[`mews/purifier`](https://github.com/mewebstudio/Purifier) and
[`stevebauman/purify`](https://github.com/stevebauman/purify) and of the `laravel-purifier` Rust crate.

The sanitizing itself is done by [`github.com/microcosm-cc/bluemonday`](https://github.com/microcosm-cc/bluemonday)
(BSD-3-Clause), an allow-list sanitizer built on the `golang.org/x/net/html` tokenizer. What this package adds is the
profile model and presets, the extra rules listed below (class tokens, id prefix, escape mode, length limit, blocked
tags and attributes), well-nested output and the helpers around it. The Laravel Go integration (configuration from
`.env`, service, template function, middleware, validation rule) is in the adapter module,
see [laravelgo/purifier](../laravelgo/purifier).

This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/purifier](../laravelgo/purifier) requires Laravel Go v0.3.0
since v0.1.2.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/purifier
```

Requires Go 1.24 or newer. The dependency is `bluemonday` (with `douceur`, `gorilla/css` and `golang.org/x/net`).
`go.mod` asks for `golang.org/x/net` v0.50.0, newer than the one `bluemonday` v1.0.27 lists, because older HTML
tokenizers have had parsing bugs that matter to a sanitizer.

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/purifier"

p, err := purifier.New(
	purifier.WithProfile("blog", purifier.RichText().
		AddTags("mark").
		Classes("code", "language-go", "language-php").
		Target(purifier.TargetBlank).
		MaxLength(50_000)),
)
if err != nil {
	return err
}

safe := p.Clean(`<p onclick="x()">Hi</p><script>x()</script>`) // <p>Hi</p>
post, err := p.CleanWith(body, "blog")                         // named profile
```

A `Purifier` and the `Sanitizer` values inside it are immutable and safe for concurrent use. Build one at start up
and share it. There is no package-level state and no default instance.

Profiles are plain values. Every method returns a changed copy and leaves the receiver alone, so a preset can be
reused as the base of several profiles:

```go
comment := purifier.Comment().AddTags("h4").NoFollow(true)
strict := comment.RemoveTags("a")
```

### Profiles

`New` registers these presets. Replace one by registering a profile with the same name, and pick the profile that
`Clean` uses with `WithDefaultProfile`.

| Name | For | Allows |
| --- | --- | --- |
| `default` | general content | headings, paragraphs, lists, tables, links, images, `http` `https` `mailto` `tel`. No styles or classes. |
| `strict` | short inline text | `b strong i em u br p`. No attributes, links or images. |
| `comment` | untrusted comments | basic formatting, quotes, code, lists, links with `rel="nofollow noreferrer"`, no relative URLs. |
| `rich-text` | WYSIWYG editors (TinyMCE, Quill, Trix) | `default` plus figures, details, more table attributes, `class`, `lang`, `dir`, safe inline `style` properties, `target` on links. |
| `text` | plain text | nothing: every tag is removed. |

Everything is configurable on `Profile`: `Tags`, `AddTags`, `RemoveTags`, `Attributes(tag, ...)` (`"*"` or
`purifier.AnyTag` for every tag), `AddAttributes`, `Classes(tag, ...)`, `URLSchemes`, `StyleProperties`, `NoFollow`,
`NoReferrer`, `ExternalLinkRel`, `InternalHosts`, `KeepRel`, `Target` (`TargetStrip`, `TargetKeep`, `TargetBlank`), `Mode` (`ModeStrip`, `ModeEscape`),
`AllowRelativeURLs`, `KeepComments`, `IDPrefix` and `MaxLength`. `WithProfileTransform` applies a change to every
profile at once, handy for settings such as `NoFollow` or a length limit.

What can never be allowed, whatever the profile says: `script`, `style`, `iframe`, `object`, `embed`, `svg`, `math`,
`template` and similar containers, `on*` attributes, `srcdoc`, `rel` (links get it from the profile; only the tokens
you list with `KeepRel` are taken from the input), URL attributes that the underlying sanitizer does not check (`action`, `formaction`, `poster`, `srcset` and
similar), and the `javascript:` and `vbscript:` schemes. `data:` URLs are removed unless you add `data` to
`URLSchemes`, which applies to links as well as images, so only do it for a profile that never renders links from
untrusted authors. `href`, `src` and `cite` are only honoured on the tags whose URLs are checked.

### From a PHP configuration

`ParseAllowed` reads the string syntax of HTMLPurifier's `HTML.Allowed`, which `mews/purifier` and
`stevebauman/purify` use in their config files:

```go
profile, err := purifier.ParseAllowed("p,b,i,a[href|title],img[src|alt|width|height],*[class],span[style]")
profile = profile.StyleProperties("color", "font-weight") // CSS.AllowedProperties
```

### Modes, links and limits

`ModeStrip` (default) removes unknown tags and keeps their text. `ModeEscape` shows them as visible text:
`<blink>hi</blink>` becomes `&lt;blink&gt;hi&lt;/blink&gt;`. Scripts, styles and other code containers are removed with
their content in strip mode.

Links get `rel="noreferrer"` (and `nofollow` with `NoFollow(true)`). A link with `target="_blank"` also gets
`noopener`. `TargetKeep` keeps `_blank` and `_self` as the author wrote them, `TargetBlank` adds `_blank` to every
absolute link.

`MaxLength(n)` cuts the result to at most `n` characters of markup. The cut is made before the last open tag or
entity, the open tags are closed again and the result never exceeds `n`.

The output is always well nested: an unclosed tag is closed, a stray end tag is dropped.

### Link rel

By default every link gets `rel="noreferrer"` and any `rel` the author wrote is removed. Two settings change that.
Both are off in every preset, so the default output does not change.

```go
// Only links that leave the site get rel="noopener".
site := purifier.Standard().
	ExternalLinkRel("noopener").
	InternalHosts("example.com", "www.example.com")

// Keep what the author wrote, if it is on the list.
ugc := purifier.Comment().KeepRel("nofollow", "ugc", "sponsored")

s, _ := site.Build()
s.Clean(`<a href="https://other.test/">a</a><a href="//WWW.Example.com/b">b</a><a href="/c">c</a>`)
// <a href="https://other.test/" rel="noopener">a</a><a href="//WWW.Example.com/b">b</a><a href="/c">c</a>
```

**Internal or external** (`ExternalLinkRel`). A link is internal when its `href` is relative (`/a`, `a/b`, `../x`,
`?q=1`, `#top`, or empty), when it is a `mailto:` or `tel:` link (they open no page, so there is no opener or referrer
to protect), or when it is an absolute `http`, `https`, `ftp`, `ws` or `wss` URL, or `//host/path`, whose host is in
`InternalHosts`. Hosts are compared exactly, without case, port, user info or a trailing dot; there are no wildcards, so
list `www.example.com` as well as `example.com`. Everything else is external: other hosts, look-alikes such as
`example.com.evil.test`, schemes without a host such as `data:`, and anything that cannot be classified with certainty.
A link without an `href` (or whose `href` the profile removed) gets no external value.

The `href` is read the way a browser reads it, not with `net/url`: leading and trailing control characters and spaces
and every tab and newline are removed, a backslash counts as a slash (`https:\\host`), extra slashes before the host
are skipped, and the host ends at the first `/`, `\`, `?` or `#`, so `https://example.com\@evil.test` is `example.com`
and `https://example.com@evil.test` is `evil.test`. When the browser's reading depends on the page the link is on
(`https:example.com`, `https:/example.com`), the link counts as external. That is the safe side: a wrong guess only ever
adds a `rel`.

Internationalized host names are compared as written (`Bücher.example` and `xn--bcher-kva.example` are two entries);
only ASCII letters are case-folded.

**With the rest of the profile.** `ExternalLinkRel` replaces the profile's rel for every link: while it is set,
`NoReferrer` (and its default) is not applied to any link, so there is nothing to switch off. `NoFollow(true)` still
adds `nofollow` to every link, and a link that ends up with `target="_blank"` always gets `noopener`, internal or not
(also a link without an `href`). An empty value turns the feature off again. The order is the external value, then
`nofollow`, then `noopener`, then kept tokens.

**Kept tokens** (`KeepRel`). The author's `rel` is split at ASCII whitespace and compared without case. Listed tokens
are kept, written in lowercase after the profile's own value, without duplicates. Unlisted tokens are dropped, and so is
anything not separated by ASCII whitespace (`nofollow,ugc` or a no-break space make one unknown token). If nothing is
left and the profile adds nothing, no `rel` attribute is written. `rel` is only kept on `a`. A link that only has a
`rel` is still dropped, like any link without an `href` or other allowed attribute. Keeping tokens never lets anything
else through: tags, attributes and URL schemes are still checked by the profile. List only tokens you trust authors
with; `opener` is the one that weakens a link. The two settings combine, for example `noopener nofollow ugc`.

Profiles registered in code, including with the Laravel Go adapter's `Config.AddProfile`, use these methods like any
other; there are no environment variables for them, because the host list belongs with the profile.

### Bytes, slices, maps, JSON and structs

```go
p.CleanBytes(b)                         // []byte in, []byte out
p.CleanInPlace(&s)                      // *string, nil is ignored
p.CleanSlice([]string{...})             // PHP: Purifier::clean(array)
p.CleanMap(map[string]string{...})      // values only, keys stay
p.CleanAny(decodedJSON)                 // strings inside []any and map[string]any, any depth
```

Each has a `...With(..., profile)` variant that returns a `*ProfileError` for an unknown name. An unknown profile is an
error and never falls back to another profile.

Struct fields can name their profile with a `purify` tag, which is the Go counterpart of the PHP casts
(`CleanHtml`, `PurifyHtmlOnSet`). `CleanStruct` cleans the tagged fields in place and descends into nested structs,
pointers, slices and maps of structs:

```go
type Post struct {
	Title string   `purify:"text"`
	Body  string   `purify:"rich-text"`
	Tags  []string `purify:"strict"`
	Teaser *string `purify:""`  // empty value: the default profile
	Notes []Note                // untagged: searched for tagged fields
	Secret string   `purify:"-"` // skipped
}

err := p.CleanStruct(&post)
```

Tagged fields can be strings, string pointers, slices or arrays of those, and maps with string keys. Anything else is
an `ErrUnsupportedField`.

`p.ContainsMarkup(text)` tells whether text contains HTML markup, for validation. Characters such as `<` and `&` that
are plain text do not count.

### Using the result

`Clean` returns HTML for an HTML text or element context. Do not place it inside an attribute value, a `<script>` or a
`<style>` element, and do not use it as a substitute for output encoding of plain text. Cleaning the same string twice
gives the same result.

## PHP to Go

| PHP | Go |
| --- | --- |
| `Purifier::clean($html)`, `Purify::clean($html)` | `p.Clean(html)` |
| `Purifier::clean($html, 'profile')`, `Purify::config('profile')->clean($html)` | `p.CleanWith(html, "profile")` |
| `Purifier::clean($array)` | `p.CleanSlice`, `p.CleanMap`, `p.CleanAny` |
| `HTML.Allowed` | `purifier.ParseAllowed(spec)` or `Tags` and `Attributes` |
| `CSS.AllowedProperties` | `StyleProperties` |
| `URI.AllowedSchemes` | `URLSchemes` |
| `HTML.Nofollow`, `HTML.TargetBlank`, `HTML.TargetNoopener` | `NoFollow`, `Target`, automatic `noopener` |
| `Attr.IDPrefix` | `IDPrefix` |
| `Core.EscapeInvalidTags` | `Mode(ModeEscape)` |
| `CleanHtml`, `PurifyHtmlOnSet` casts | `purify` struct tag and `CleanStruct` |

## Coverage

What of `mews/purifier` and `stevebauman/purify` this module covers.

| PHP package feature | Status |
| --- | --- |
| Named configuration sets, a default set | Supported: named profiles, the five presets, `WithDefaultProfile` |
| `clean($string)` and `clean($array)` | Supported: strings, bytes, slices, maps, decoded JSON |
| `HTML.Allowed` string syntax | Supported by `ParseAllowed`, except the `-attr` and `tag.class` forms |
| `CSS.AllowedProperties` | Supported, with a built-in deny list for `url(`, `expression`, comments and escapes |
| `URI.AllowedSchemes` | Supported. `ftp`, `nntp` and `news` are not defaults |
| `HTML.Nofollow`, `HTML.TargetBlank`, `HTML.TargetNoopener`, `HTML.TargetNoreferrer` | Supported. `TargetBlank` only touches absolute links |
| `Attr.EnableID`, `Attr.IDPrefix` | Supported |
| `Attr.AllowedClasses`-style class lists | Supported per tag, class by class |
| `Core.EscapeInvalidTags` | Supported as `ModeEscape` |
| Eloquent casts (`CleanHtml`, `PurifyHtmlOnGet`, `PurifyHtmlOnSet`) | Replaced by the `purify` struct tag, `CleanStruct` and model hook helpers in the adapter. There is no cast on read |
| Facade and `clean()` helper | Not applicable in core. See the Laravel Go adapter |
| `AutoFormat.AutoParagraph`, `Linkify`, `RemoveEmpty` and other AutoFormat options | Not supported |
| Custom HTML definitions (`addElement`, `addAttribute`) | Not supported. Allow tags and attributes in a profile instead; there is no content model |
| `Filter.YouTube`, `HTML.SafeIframe` | Not supported. `iframe` is never allowed |
| HTMLPurifier's content model fixes (a `p` cannot contain a `div`, implied end tags) | Not supported. Output is well nested but not restructured |
| XHTML output, `HTML.Doctype`, `Core.Encoding`, serializer cache path | Not applicable. Go strings are UTF-8, output is HTML5 and nothing is cached on disk |
| `URI.Base`, `URI.MakeAbsolute`, `URI.DisableExternal*`, `CSS.MaxImgLength` and similar | Not supported |
| Extras not in the PHP packages | `ModeEscape` on any profile, `MaxLength`, `ContainsMarkup`, `ParseAllowed`, struct tags |

Differences in output to expect when moving from the PHP packages: `bluemonday` is a token filter, not a DOM
rebuilder, so `<br>` stays `<br>` (not `<br />`), an `<a>` whose `href` was removed is dropped, and an element whose
only class was removed loses the attribute instead of keeping `class=""`.

## Errors

Every error matches a sentinel with `errors.Is`:

| Sentinel | Meaning |
| --- | --- |
| `ErrUnknownProfile` | No profile has the requested name. The error is a `*ProfileError` with the name. |
| `ErrInvalidConfig` | An empty profile name, a negative length limit, an unknown mode or target. Invalid text is an `*OptionError`. |
| `ErrInvalidTarget` | `CleanStruct` did not get a non-nil pointer to a struct. |
| `ErrUnsupportedField` | A `purify` tag on a field that is not made of strings, or on an unexported field. |

Cleaning itself never fails: markup that cannot be made safe is removed.

## Testing

`go test ./...` runs an XSS corpus of more than ninety vectors (script tags, event handlers, `javascript:` and `data:`
URLs with entity and whitespace tricks, SVG and MathML vectors, style attacks, raw text containers, comments and
malformed nesting) against every preset and a hostile configuration. It also checks that cleaning is idempotent and
that output is well nested, that deep and huge inputs are handled, and that a shared `Purifier` is race free
(`go test -race`). `go test -fuzz=FuzzClean` fuzzes the same invariants. No test touches the network.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-purifier): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). `bluemonday` is BSD-3-Clause.
