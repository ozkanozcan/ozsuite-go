# laravelgo/twilio

Twilio notifications for [Laravel Go](https://laravel.com/go): SMS, MMS, WhatsApp and voice calls. A thin adapter over
the framework-independent [twilio](../../twilio) core module. Part of OzSuite for Go. It is the Go counterpart of the
`laravel-twilio` Rust crate and of the PHP package
[`laravel-notification-channels/twilio`](https://github.com/laravel-notification-channels/twilio) (listed as "Needs port"
for Go on package-port.laravel.cloud).

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/twilio
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/twilio"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{twilio.New()},
	}
}
```

`twilio.New` accepts functions that change the settings after they are read from the environment:

```go
twilio.New(func(cfg *twilio.Config) { cfg.From = "+15551112222" })
```

## Configuration

Same variable names as the PHP package and the Rust crate. Put them in `.env` (see [.env.example](.env.example)).
`Register` returns an error, so the application refuses to start, when the Account SID or the credentials are missing.

| Variable | Default | Meaning |
| --- | --- | --- |
| `TWILIO_ACCOUNT_SID` | none | Account SID. Required. |
| `TWILIO_AUTH_TOKEN` | none | Auth token (not needed with an API key). Never logged. |
| `TWILIO_USERNAME` | none | API key SID (alternative to the auth token). |
| `TWILIO_PASSWORD` | none | API key secret. Never logged. The API key wins when both are set. |
| `TWILIO_FROM` | none | Default sender number. |
| `TWILIO_ALPHA_SENDER` | none | Alphanumeric sender id, used by messages with `UseAlphanumericSender`. |
| `TWILIO_SMS_SERVICE_SID` | none | Default Messaging Service SID (recommended by Twilio). |
| `TWILIO_SHORTEN_URLS` | `false` | Enable Twilio's URL shortener. |
| `TWILIO_DEBUG_TO` | none | Route every message and call to this number (development). |
| `TWILIO_ENABLED` | `true` | `false` turns the channels into no-ops; no credentials are needed then. |
| `TWILIO_IGNORED_ERROR_CODES` | `21608,21211,21614,21408` | Twilio error codes the channels swallow; `*` swallows all. An empty value means the default. |
| `TWILIO_API_URL` | `https://api.twilio.com` | API base URL, for proxies and tests. Also `Config.BaseURL`. |
| `TWILIO_TIMEOUT` | `30` | Request timeout in seconds. |
| `TWILIO_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `TWILIO_PROXY` | none | Proxy URL (Go addition). |
| `TWILIO_LOGGING` | `false` | One debug log line per request (bodies are never logged). Go addition. |

## Notifications

The notifiable implements `twilio.Notifiable`, and a notification adds a `twilio.Message` (text) or a
`twilio.CallMessage` (voice call) to its `Channels`:

```go
// models/user.go
func (u User) TwilioNumber() string { return u.Phone } // E.164, for example +15558675309

// notifications/account_approved.go
func (n AccountApproved) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			twilio.Message{Body: "Your " + n.Service + " account was approved!"},
			// MMS:        twilio.Message{Body: "Look", MediaURLs: []string{"https://picsum.photos/300"}},
			// WhatsApp:   twilio.Message{Body: "Hello", WhatsApp: true, From: "+14155238886"},
			// Template:   twilio.Message{ContentSID: "HXXXXXXXX", ContentVariables: map[string]string{"1": "John"}},
			// Service:    twilio.Message{Body: "Hi", MessagingServiceSID: "MGXXXXXXXX", StatusCallback: "https://example.com/status"},
			// Voice call: twilio.Say("Your account was approved"),
		},
	}, nil
}

err := notification.Send(ctx, AccountApproved{Service: "Acme"}, &user)
```

Text messages go through the `twilio` channel and calls through the `twilio_call` channel; Laravel Go picks the channel by
the message's type. An empty `TwilioNumber()` skips both for that user, and a message's own `To` wins over the
notifiable's number. Messages have `Validate()` (a text needs a body, media URL or content SID and at most 1,600
characters; a call needs a TwiML URL, inline TwiML or an application SID), so a bad message fails where the notification
is built, and they round-trip through JSON, so they can be queued.

As in the PHP package, `TWILIO_ENABLED=false` makes the channels no-ops, and Twilio errors whose code is listed in
`TWILIO_IGNORED_ERROR_CODES` are swallowed (logged at debug level). Local errors (missing sender and so on) are never
swallowed.

## Using the client directly

```go
client := twilio.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

res, err := client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Hello"})
client.Call(ctx, twilio.CallMessage{To: "+15558675309", URL: "https://example.com/twiml"})
account, err := client.FetchAccount(ctx)
```

`From` returns nil only when the package is disabled and has no credentials. The adapter re-exports `Client`,
`Message`, `CallMessage`, `Resource`, `APIError`, `Say`, `Signature`, `ValidateSignature` and the error sentinels.

## Webhook signatures

For Twilio status callbacks, validate the `X-Twilio-Signature` header with the configured auth token:

```go
// Keep the package value you list in laravel.Options.Packages.
var pkg = twilio.New()

var status = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if err := pkg.ValidateRequest(r, "https://example.com/api/twilio/status"); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// r.PostForm holds MessageSid, MessageStatus, ...
})

// routes/api.go
func API(route *routing.Router, cfg *config.Config) {
	route.Post("/twilio/status", web.WrapHandler(status))
}
```

The URL must be the public URL configured in Twilio. An API key secret cannot validate webhooks, so
`ValidateRequest` needs `TWILIO_AUTH_TOKEN`. The adapter does not register any route itself.

## Error handling

Twilio refusals are `*twilio.APIError` values (`Code`, `Message`, `MoreInfo`, `Status`). Match them with
`errors.Is(err, twilio.ErrAuth)` (also `ErrRateLimited`, `ErrInvalidNumber`, `ErrUnverifiedNumber`, `ErrRegionDisabled`,
`ErrOptedOut`) or with `errors.Is(err, &twilio.APIError{Code: 21211})`. Errors have `Permanent() bool`: true for local
validation errors and HTTP 4xx answers (except 408 and 429), false for rate limits, server errors and transport
failures. Laravel Go's queue stops retrying a queued notification when it is true. See the core README for details.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers 201 {"sid":"SM1","status":"queued"}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{twilio.New()}},
	laraveltest.Env(map[string]string{
		"TWILIO_ACCOUNT_SID": "AC...", "TWILIO_AUTH_TOKEN": "t", "TWILIO_FROM": "+15550001111", "TWILIO_API_URL": fake.URL,
	}),
)
notification.Send(client.Context(), AccountApproved{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

## Not covered

Compared with the Rust crate: there is no `twilio:test` console command (use `client.FetchAccount` and `client.Send`
from your own command). Message status callbacks are only signature-validated, not parsed into typed values, and no
webhook route is registered. Not verified against a live Twilio account.

## License

MIT.
