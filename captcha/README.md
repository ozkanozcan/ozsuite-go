# captcha

Server-side captcha verification for Go: Google reCAPTCHA v2 and v3, Cloudflare Turnstile and hCaptcha behind one
interface, plus the matching widget markup. Standard library only, no framework needed. Part of OzSuite for Go.
It is the Go counterpart of the PHP package [`anhskohbo/no-captcha`](https://github.com/anhskohbo/no-captcha) (also
covering what
[`ryangjchandler/laravel-cloudflare-turnstile`](https://github.com/ryangjchandler/laravel-cloudflare-turnstile) does for
Turnstile) and of the `laravel-captcha` Rust crate.

For Laravel Go (validation rule, middleware, view functions) use the adapter module,
see [laravelgo/captcha](../laravelgo/captcha). This is a community package, not an official Laravel package.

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
	Hostname: "example.com", // optional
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
| `Hostname` | Hostname every token must have been solved on. `Check.Hostname` overrides it. |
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
  `ErrInvalidResponse`, or a wrapped network error. The request URL is stripped from them.
- Configuration problems wrap `ErrInvalidConfig` (and `ErrMissingSecret` or `ErrInvalidDriver`).
- `captcha.IsVerificationFailure(err)` tells a failed visitor from a broken setup. An `*APIError` with a configuration
  code (wrong secret, bad request, site key mismatch) or `internal-error` is not a verification failure.
- Every error has `Permanent() bool` for retry decisions: true for local and verification errors and for provider codes
  that cannot succeed on retry, false for timeouts, invalid responses and `internal-error`.

## Testing

Point `Config.VerifyURL` (or `WithVerifyURL`) at an `httptest` server. The package's own tests never call a provider.
For local development against the real endpoints, use Cloudflare Turnstile's official
[test keys](https://developers.cloudflare.com/turnstile/troubleshooting/testing/): site key `1x00000000000000000000AA`
and secret `1x0000000000000000000000000000000AA` always pass; `2x00000000000000000000AB` and
`2x0000000000000000000000000000000AA` always fail. Never ship test keys to production.

## Differences from the PHP packages

Covered: reCAPTCHA v2 and v3, Turnstile and hCaptcha verification, v3 score, action and hostname checks, widget and
script markup. Not covered: reCAPTCHA Enterprise, the invisible-button helpers and display-name macros of
`no-captcha`, and the `Captcha::` Blade and form-macro API. Those are PHP and Blade specific.

## License

MIT.
