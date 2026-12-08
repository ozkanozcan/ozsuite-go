# laravelgo/captcha

Captcha verification for [Laravel Go](https://laravel.com/go): Google reCAPTCHA v2 and v3, Cloudflare Turnstile and
hCaptcha behind one config switch, with a validation rule, a route middleware and view functions for the widget. A thin
adapter over the framework-independent [captcha](../../captcha) core module. Part of OzSuite for Go.

It is the Go counterpart of the PHP package [`anhskohbo/no-captcha`](https://github.com/anhskohbo/no-captcha) (and of
[`ryangjchandler/laravel-cloudflare-turnstile`](https://github.com/ryangjchandler/laravel-cloudflare-turnstile) for
Turnstile) and of the `laravel-captcha` Rust crate. This is a community package, not an official Laravel package.
Laravel Go is pre-1.0, so its API may change; all framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/captcha
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/captcha"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{captcha.New()},
	}
}
```

`captcha.New` accepts functions that change the settings after they are read from the environment:

```go
captcha.New(func(cfg *captcha.Config) { cfg.ScoreThreshold = 0.7 })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when `CAPTCHA_SECRET` is missing, `CAPTCHA_DRIVER` is unknown or a value does not parse.

| Variable | Default | Meaning |
| --- | --- | --- |
| `CAPTCHA_DRIVER` | `recaptcha` | `recaptcha` (v2), `recaptcha_v3`, `turnstile` or `hcaptcha`. |
| `CAPTCHA_SITE_KEY` | none | Public site key for the widget. |
| `CAPTCHA_SECRET` | none | Secret key for verification. Required. Never logged. |
| `CAPTCHA_SCORE_THRESHOLD` | `0.5` | Minimum reCAPTCHA v3 score. |
| `CAPTCHA_EXPECTED_ACTION` | none | Action every token must carry (v3, Turnstile). |
| `CAPTCHA_HOSTNAME` | none | Hostname a token must have been solved on. |
| `CAPTCHA_HOSTNAMES` | none | Comma separated allow list of hostnames (`example.com,www.example.com`). Combines with `CAPTCHA_HOSTNAME`; the answer's hostname must match one of them (case and a trailing dot ignored). Unset means no hostname check. |
| `CAPTCHA_SEND_IP` | `true` | Send the visitor's IP (`remoteip`). |
| `CAPTCHA_VERIFY_URL` | provider default | Siteverify override (proxy, Turnstile China endpoint, tests). |
| `CAPTCHA_TIMEOUT` | `10` | Request timeout in seconds. |
| `CAPTCHA_CONNECT_TIMEOUT` | `5` | Connect timeout in seconds. |
| `CAPTCHA_LANGUAGE`, `CAPTCHA_THEME`, `CAPTCHA_SIZE` | none | Widget options. |
| `CAPTCHA_LOGGING` | `false` | One debug log line per failed verification (tokens are never logged). |

## Validation rule

`captcha.Rule` is a custom validation rule. Put it on the field that carries the token (the widget submits
`g-recaptcha-response`, `cf-turnstile-response` or `h-captcha-response`):

```go
type Login struct {
	Email   string `json:"email"`
	Captcha string `json:"cf-turnstile-response"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Captcha, captcha.Rule{Action: "login"}),
	)
}
```

Fields: `Action`, `MinScore`, `Hostname`, `Hostnames` override the configured expectations for that field. The rule also runs on a
missing token, so `rule.Required` is optional. A failed check is a field error (422) with `captcha.FailureMessage`;
replace it with `rule.Message(captcha.Rule{}, "...")`. A broken setup (wrong secret, provider down, timeout) is returned
as a `*web.Error` with status 500 or 503 instead of blaming the visitor.

A rule only receives the context, not the request, so the package adds a small global middleware that stores the
visitor's IP (as resolved through your trusted proxies) in the context; the rule sends it as `remoteip`. Turn this off
with `CAPTCHA_SEND_IP=false`. Read it with `captcha.ClientIP(ctx)`, or set it yourself with `captcha.WithClientIP`.

## Middleware

```go
route.Post("/contact", contact.Send).Middleware(captcha.Require{Action: "contact"})
```

The token is read from the `X-Captcha-Token` header, then from the body field of the configured driver, then from
`captcha_token`. A request without a valid token gets a 422 before the handler runs; a broken setup gets 500 or 503.
Attach it to routes or groups, not to the global stack, because it reads the request body.

## Widget in templates

```html
<form method="post">
	{{csrfField}}
	{{captchaWidget "login"}}   {{/* or {{captchaWidget}} without an action */}}
	<button>Send</button>
</form>
{{captchaScript}}
```

Both functions return trusted HTML. From Go: `captcha.From(ctx).Widget("login")` and `.ScriptTag()`. For reCAPTCHA v3
the widget is a hidden `g-recaptcha-response` input that a small script fills and refreshes every 100 seconds.

## Using the client directly

```go
client := captcha.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

v, err := client.Check(ctx, captcha.Check{Token: token, RemoteIP: ip, Action: "login"})
if captcha.IsVerificationFailure(err) { /* reject the visitor */ }
```

The adapter re-exports `Client`, `Check`, `Verification`, `Driver`, `ErrorCode`, `APIError`, `ScoreError`,
`MismatchError`, the drivers and the error sentinels. For the `Code*` provider error code constants import the core
module.

## Error handling

Provider rejections are `*captcha.APIError` (`errors.Is(err, captcha.ErrRejected)`), low scores `*captcha.ScoreError`
(`ErrLowScore`), wrong action or hostname `*captcha.MismatchError`. `captcha.IsVerificationFailure(err)` is true for a
failed visitor and false for a setup or availability problem. Every error has `Permanent() bool`. See the core README for
the full list.

## Image captcha

`captcha.NewImage()` is a second package, independent of `captcha.New()`: it needs no provider keys, so an application can
install either or both. It is the Laravel Go counterpart of
[`mews/captcha`](https://github.com/mewebstudio/captcha) (Muharrem ERIN, MIT).

```go
Packages: []laravel.Package{captcha.NewImage().WithPreset("login", loginOptions)},
```

Routes (web group): `GET /captcha/{config}` sends the image (JPEG) and keeps the answer in the session;
`GET /captcha/api/{config}` answers `{"sensitive": false, "key": "...", "img": "data:image/jpeg;base64,..."}` and keeps
the answer in the cache under `key`. The preset is optional (`default`); an unknown preset is a 404. Rate limit the
routes in your application.

Validate with the rules, or check by hand with `captcha.CheckImage(ctx, value)` and
`captcha.CheckImageAPI(ctx, value, key)`:

```go
type Register struct {
	Email      string `json:"email"`
	Captcha    string `json:"captcha"`
	CaptchaKey string `json:"captcha_key"`
}

func (f *Register) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required),
		rule.Field(&f.Captcha, captcha.ImageRule{}), // page flow, answer in the session (web group)
		// rule.Field(&f.Captcha, captcha.ImageAPIRule{KeyField: "captcha_key"}), // API flow, any route
	)
}
```

In templates: `{{captchaImg "flat" .Attrs}}` (an `<img>` tag; attrs is an optional `map[string]string`) and
`{{captchaSrc "flat"}}`. In Go: `captcha.ImageSrc(ctx, "flat")`. An image can be tried once: a wrong answer burns it.
The answer expires after the preset's `Expire` (60 seconds, measured with the framework clock). The expected answer is
stored only as a salted SHA-256 digest.

| Variable | Default | Meaning |
| --- | --- | --- |
| `CAPTCHA_IMAGE_DISABLE` | `false` | Remove the routes and let the rules pass (`captcha.disable`). |
| `CAPTCHA_IMAGE_ROUTE` | `captcha` | Route prefix. |
| `CAPTCHA_IMAGE_CHARACTERS` | letters and digits | Characters for every preset. |
| `CAPTCHA_IMAGE_FONTS_DIRECTORY` | builtin fonts | `.ttf` / `.otf` fonts. |
| `CAPTCHA_IMAGE_BACKGROUNDS_DIRECTORY` | generated texture | `.png` / `.jpg` backgrounds. |
| `CAPTCHA_IMAGE_FORMAT` | `jpeg` | `jpeg` or `png`. |
| `CAPTCHA_IMAGE_EXPIRE` | `60` | Seconds an image stays valid. |

Presets and their options are documented in the [core module](../../captcha). In tests register a preset with
`FixedAnswer` set so the rule accepts a known answer (never in production). Coverage of `mews/captcha`: about 90 percent
(presets, options, session and API flows, `captcha` and `captcha_api` rules, `captcha_src`/`captcha_img`,
`captcha_check`/`captcha_api_check`, disable switch); not covered are the `encrypt` option (the API key is a random id),
the bundled background images and four of the six fonts, the Imagick driver, the facade and Lumen controller.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
provider := httptest.NewServer(...) // answers {"success":true}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{captcha.New()}},
	laraveltest.Env(map[string]string{
		"CAPTCHA_DRIVER": "turnstile", "CAPTCHA_SECRET": "s", "CAPTCHA_VERIFY_URL": provider.URL,
	}),
)
client.PostJSON("/login", map[string]string{"cf-turnstile-response": "any"}).AssertOK()
```

For local development against the real endpoints use Cloudflare Turnstile's
[test keys](https://developers.cloudflare.com/turnstile/troubleshooting/testing/).

## Differences from the PHP packages

Covered: validation rule, widget and script markup, reCAPTCHA v2 and v3, Turnstile, hCaptcha, score, action and hostname
checks. Not covered: reCAPTCHA Enterprise and the Blade directive and form macro API of `no-captcha`; the Go
equivalents are the view functions above.

## License

MIT.
