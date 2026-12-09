# captcha

Captcha for Go: self-hosted image captchas in the style of `mews/captcha`, plus server-side verification of Google
reCAPTCHA v2 and v3, Cloudflare Turnstile and hCaptcha behind one interface and the matching widget markup. No framework
needed. The only dependency is `golang.org/x/image` (BSD-3-Clause), used to draw the text. Part of OzSuite for Go.
Also the Go counterpart of [`mews/captcha`](https://github.com/mewebstudio/captcha) (Muharrem ERIN, MIT).
It is the Go counterpart of the PHP package [`anhskohbo/no-captcha`](https://github.com/anhskohbo/no-captcha) (also
covering what
[`ryangjchandler/laravel-cloudflare-turnstile`](https://github.com/ryangjchandler/laravel-cloudflare-turnstile) does for
Turnstile) and of the `laravel-captcha` Rust crate.

For Laravel Go (validation rule, middleware, view functions) use the adapter module,
see [laravelgo/captcha](../laravelgo/captcha). This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/captcha](../laravelgo/captcha) requires Laravel Go v0.3.0
since v0.2.2.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/captcha
```

Requires Go 1.24 or newer.


## Usage

```go
client, err := captcha.New(captcha.Config{
	Driver:  captcha.DriverRecaptchaV3, // recaptcha, recaptcha_v3, turnstile or hcaptcha
	SiteKey: os.Getenv("CAPTCHA_SITE_KEY"),
	Secret:  os.Getenv("CAPTCHA_SECRET"),
})
if err != nil {
	return err // wraps captcha.ErrInvalidConfig
}

v, err := client.Check(ctx, captcha.Check{
	Token:    r.FormValue(client.Driver().ResponseField()),
	RemoteIP: ip,       // optional, sent as remoteip
	Action:   "login",  // optional, reCAPTCHA v3 and Turnstile
	MinScore: 0.7,      // optional, reCAPTCHA v3
	Hostname: "example.com", // optional; Hostnames: []string{"example.com", "www.example.com"} allows several
})
switch {
case err == nil:
	fmt.Println(v.Score, v.Action, v.Hostname)
case captcha.IsVerificationFailure(err):
	// the visitor failed: missing, bad, replayed or low scoring token, wrong action or hostname
default:
	// setup or provider problem: wrong secret, provider down, timeout. Not the visitor's fault.
}
```

`client.Verify(ctx, token, remoteIP)` is the short form. The siteverify endpoints used are the official ones:
[reCAPTCHA](https://developers.google.com/recaptcha/docs/verify) (`https://www.google.com/recaptcha/api/siteverify`),
[Turnstile](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/)
(`https://challenges.cloudflare.com/turnstile/v0/siteverify`) and
[hCaptcha](https://docs.hcaptcha.com/#verify-the-user-response-server-side) (`https://api.hcaptcha.com/siteverify`).
The request is a form POST with `secret`, `response`, `remoteip` and, for hCaptcha, `sitekey`.

### Widget markup

```go
fmt.Fprint(w, client.Widget("login")) // template.HTML: a div, or a hidden input plus script for v3
fmt.Fprint(w, client.ScriptTag())     // the provider's script, once per page
```

Both return `html/template.HTML`, so an `html/template` does not escape them again. Every configured value is escaped.
For reCAPTCHA v3 the widget is a hidden `g-recaptcha-response` input that a small script fills and refreshes every 100
seconds.

### Config and options

| Field | Meaning |
| --- | --- |
| `Driver` | Provider. Empty means `DriverRecaptcha`. |
| `SiteKey` | Public key for the widget. Also sent to hCaptcha as `sitekey`. |
| `Secret` | Secret key. Required. Redacted from `fmt` output, never logged, never in an error. |
| `ScoreThreshold` | Minimum reCAPTCHA v3 score, 0 to 1. Zero means `0.5`. |
| `ExpectedAction` | Action every token must carry (v3, Turnstile). `Check.Action` overrides it. |
| `Hostname` | Hostname a token must have been solved on. Combines with `Hostnames`. `Check.Hostname` and `Check.Hostnames` replace both. |
| `Hostnames` | More hostnames a token may have been solved on. The answer's hostname must match one entry of `Hostname` plus `Hostnames` (case and a trailing dot ignored, blank entries dropped); with no entries the hostname is not checked. A mismatch reports the allowed names joined by `", "`. |
| `OmitRemoteIP` | Do not send `remoteip`. |
| `VerifyURL` | Siteverify override (proxy, Turnstile China endpoint, tests). |
| `Timeout`, `ConnectTimeout` | Default HTTP client timeouts (10s, 5s). |
| `Language`, `Theme`, `Size` | Widget options. |

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithVerifyURL(string)`, `WithLogger(*slog.Logger)` (one
debug line per failed verification; tokens and secrets are never logged).

## Errors

Every method that talks to the network takes a `context.Context` first, and cancelling it cancels the request.

- A provider answering `success: false` is `*APIError` with typed `Codes` (`captcha.CodeInvalidInputResponse`,
  `CodeTimeoutOrDuplicate`, `CodeInternalError`, ...). Match it with `errors.Is(err, captcha.ErrRejected)`.
- A reCAPTCHA v3 score below the threshold is `*ScoreError` (`ErrLowScore`); a wrong action or hostname is
  `*MismatchError` (`ErrActionMismatch`, `ErrHostnameMismatch`); a missing score is `ErrMissingScore`; an empty token is
  `ErrMissingToken`.
- Transport problems: `ErrTimeout` (also matches `context.DeadlineExceeded` when that was the cause),
  `ErrInvalidResponse` (also for a non-JSON body and for `"success":true` on any status other than HTTP 200), or a wrapped
  network error. The request URL is stripped from them.
- Configuration problems wrap `ErrInvalidConfig` (and `ErrMissingSecret` or `ErrInvalidDriver`).
- `captcha.IsVerificationFailure(err)` tells a failed visitor from a broken setup. An `*APIError` with a configuration
  code (wrong secret, bad request, site key mismatch) or `internal-error` is not a verification failure.
- Every error has `Permanent() bool` for retry decisions: true for local and verification errors and for provider codes
  that cannot succeed on retry, false for timeouts, invalid responses and `internal-error`.

## Image captcha

A random text (or a small sum) drawn on a noisy picture that the visitor types back. Nothing leaves your server. The
builtin presets are `default`, `flat`, `mini`, `inverse` and `math` with the sizes and settings of `mews/captcha`.

```go
images, err := captcha.NewImageCaptcha()
store := captcha.NewMemoryStore()

issued, err := store.Issue(images, "default") // issued.Image (JPEG), issued.Key, issued.DataURI(), issued.Sensitive
ok := store.Check(issued.Key, typedByTheVisitor)
```

`MemoryStore` plays the API mode of `mews/captcha`: a key works once (a wrong answer burns it) and expires with the
preset's `Expire` (60 seconds). It lives in one process; with several, call `images.Generate(preset)` and keep
`generated.Answer` (a JSON serializable salted SHA-256 digest, compared in constant time) in a shared store.

Options of a preset (`captcha.ImageOptions`, the keys of a `config/captcha.php` entry): `Characters`, `Length`, `Width`,
`Height`, `Angle`, `Lines`, `LineWidth`, `LineColor`, `FontColors`, `BackgroundColor`, `BackgroundImage`, `Contrast`,
`Quality`, `Sharpen`, `Blur`, `Invert`, `Sensitive`, `Math`, `TextLeftPadding`, `MarginTop`, `Expire`, `Format` (JPEG or
PNG). Add presets with `captcha.WithPreset(name, options)`, change the character set with `WithCharacters`, and use your own
fonts and backgrounds with `WithFontsDir` and `WithBackgroundsDir`. `ImgTag` and `WithCacheBuster` build the `<img>` tag
and the cache-busting URL (`captcha_img()` and `captcha_src()`).

Two fonts are built in, ABeeZee and Asap Bold (SIL Open Font License 1.1, see [NOTICE](NOTICE)). The background is a
generated texture, so no image assets are bundled; point `WithBackgroundsDir` at your own pictures for the look of the
original. `ImageOptions.FixedAnswer` makes the answer fixed for tests (never in production).

## Testing

Point `Config.VerifyURL` (or `WithVerifyURL`) at an `httptest` server. The package's own tests never call a provider.
For local development against the real endpoints, use Cloudflare Turnstile's official
[test keys](https://developers.cloudflare.com/turnstile/troubleshooting/testing/): site key `1x00000000000000000000AA`
and secret `1x0000000000000000000000000000000AA` always pass; `2x00000000000000000000AB` and
`2x0000000000000000000000000000000AA` always fail. Never ship test keys to production.

## Differences from the PHP packages

`mews/captcha`: covered are the five presets and all their options, text and math captchas, case sensitivity, custom
fonts and backgrounds, expiry, API mode with key, data URI and `sensitive`, the `captcha_src`/`captcha_img` helpers and
the one-try rule; about 90 percent including the Laravel Go adapter. Not covered: the `encrypt` option (the API key is a
random id, the answer stays hashed in the store), the bundled background images and four of its six fonts, the Imagick
driver, the facade and Lumen controller (PHP specific). The pictures are not pixel identical to the PHP package's.

`no-captcha`: covered are reCAPTCHA v2 and v3, Turnstile and hCaptcha verification, v3 score, action and hostname checks, widget and
script markup. Not covered: reCAPTCHA Enterprise, the invisible-button helpers and display-name macros of
`no-captcha`, and the `Captcha::` Blade and form-macro API. Those are PHP and Blade specific.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-captcha): I reply within one working day.

## License

MIT. The notices of `mews/captcha` and of the bundled fonts are in [NOTICE](NOTICE).
