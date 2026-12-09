# xssprotection

Cross-site scripting protection for request input, in Go. The framework-free core of the Laravel Go counterpart of
[`protonemedia/laravel-xss-protection`](https://github.com/protonemedia/laravel-xss-protection) by Pascal Baljet
(Protone Media). Part of OzSuite for Go.

For the Laravel Go middleware, settings and event use the adapter module, see
[laravelgo/xssprotection](../laravelgo/xssprotection). This is a community package, not an official Laravel package.

The PHP package cleans with `voku/anti-xss`. This module cleans with the [purifier](../purifier) module, an allow-list
sanitizer built on [`bluemonday`](https://github.com/microcosm-cc/bluemonday): markup the profile allows (`<b>`, `<p>`)
passes; scripts, event handlers, `javascript:` links, comments and unknown tags are removed. Invisible control
characters and Blade echo statements are removed as in the PHP package.

**Laravel Go compatibility:** the adapter module [laravelgo/xssprotection](../laravelgo/xssprotection) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/xssprotection
```

Requires Go 1.24 or newer.

## Usage

```go
p, err := xssprotection.New() // defaults match the PHP package
if err != nil {
	return err // wraps xssprotection.ErrInvalidConfig
}

text, found := p.CleanString("hey <script>alert(1)</script>") // "hey ", true
text, found = p.CleanString("Tom & Jerry")                     // "Tom & Jerry", false

// One value of a request, by its dot-path key: nil when malicious (the default), the value otherwise.
value, found := p.Value("comment", "hey <script>alert(1)</script>")

// Decoded JSON or form input, at any depth. Returns a cleaned copy and what was found.
clean, result := p.CleanMap(input)
result.Keys     // ["comment", "items.2.title"]
result.Original // the values before cleaning, by key
```

A value is malicious when cleaning changed more than how text is escaped. `Tom & Jerry`, `1 < 2` and `<B>bold</B>`
pass untouched; `<img onerror=x()>`, `<script>`, `<blink>`, comments, a tag that never ends and control characters
are found. Only strings are cleaned; `nil`, booleans and numbers pass.

Options:

| Option | Meaning | Default |
| --- | --- | --- |
| `WithProfile(name)` | purifier profile: `default`, `strict`, `comment`, `rich-text`, `text` | the purifier's default |
| `WithPurifier(p)` | use your own `*purifier.Purifier` and its profiles | built by `New` |
| `WithEvilTags(...)`, `WithEvilAttributes(...)` | remove more tags, or attributes from every tag | none |
| `WithBladeEchoes(true)` | leave `{{ $x }}` statements alone | removed |
| `WithBladeEchoTags(pairs...)` | the delimiters of echo statements | `{!! !!}`, `{{ }}`, `{{{ }}}` |
| `WithCompletelyReplace(false)` | keep the cleaned text instead of `nil` | `true` |
| `WithSkipKeys(...)` | keys never cleaned: dot paths with `*`, such as `rows.*.html` | none |
| `WithSkipKeyFunc(fn)` | skip a key by a function of the key and value | none |

The cleaned text of a value that lost markup is the purifier's output, so its text is HTML-escaped (`a & b` becomes
`a &amp; b` when a script was removed next to it). Cleaning is for HTML contexts; it does not replace output encoding.

## Coverage

What of `protonemedia/laravel-xss-protection` the core covers. The middleware, settings and event are in the adapter.

| PHP package feature | Status |
| --- | --- |
| Cleaning input values (`xss_clean`) | Done, with the purifier. Different engine: plain text such as `javascript:x` without markup is not changed |
| Invisible character removal | Done, raw and URL-encoded |
| Blade echo removal, `blade_echo_tags`, `allow_blade_echoes` | Done |
| `completely_replace_malicious_input` | Done (`WithCompletelyReplace`) |
| Skip keys (`$exceptKeys`) and `skipKeyWhen` | Done (`WithSkipKeys` with wildcards, `WithSkipKeyFunc`) |
| `anti_xss.evil` tags and attributes | Done, as removals from the allow-list (`class` and `style` need their own handling in the purifier) |
| `anti_xss.replacement` | Not done: the purifier removes, it does not substitute text |
| `voku/portable-utf8` vendoring | Not applicable |

## Testing

Table tests for strings, options and maps, and a fuzz test (`go test -fuzz FuzzCleanString`) that checks cleaned output
is clean. No network is used.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-xssprotection): I reply within one working day.

## License

MIT. See NOTICE for the original package's license.
