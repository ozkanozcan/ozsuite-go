# whatsapp

[WhatsApp Business Cloud API](https://developers.facebook.com/docs/whatsapp/cloud-api) (Meta Graph API) client for Go.
Standard library only, no framework needed. Part of OzSuite for Go. It is the Go counterpart of the
`laravel-whatsapp` Rust crate.

For Laravel Go notifications use the adapter module, see [laravelgo/whatsapp](../laravelgo/whatsapp).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/whatsapp](../laravelgo/whatsapp) requires Laravel Go v0.3.0
since v0.2.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/whatsapp
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := whatsapp.New(whatsapp.Config{
	PhoneNumberID: os.Getenv("WHATSAPP_PHONE_NUMBER_ID"), // from Meta > WhatsApp > API Setup, not the number itself
	AccessToken:   os.Getenv("WHATSAPP_ACCESS_TOKEN"),
})
if err != nil {
	return err // wraps whatsapp.ErrInvalidConfig
}

// Plain text (no link preview). Numbers are sent as given, E.164 such as +905551234567.
receipt, err := client.SendText(ctx, "+905551234567", "Hello World!")
fmt.Println(receipt.MessageID) // wamid...

// A message value: link previews on by default, JSON round-trippable.
client.Send(ctx, whatsapp.Message{To: "+905551234567", Text: "See https://example.com"})

// Approved template, needed outside the 24-hour customer service window.
client.SendTemplate(ctx, "+905551234567", "order_shipped", "tr", whatsapp.BodyComponent("#1234"))
// or any component shape the API accepts:
client.SendTemplate(ctx, "+905551234567", "promo", "en_US", whatsapp.Component{
	"type": "header", "parameters": []any{map[string]any{"type": "image", "image": map[string]any{"link": "https://example.com/p.jpg"}}},
})

// Media by public HTTPS link.
client.SendImage(ctx, to, "https://example.com/photo.jpg", "Caption")
client.SendDocument(ctx, to, "https://example.com/r.pdf", "Report", "report.pdf")
client.SendAudio(ctx, to, "https://example.com/voice.mp3")
client.SendVideo(ctx, to, "https://example.com/clip.mp4", "")

// Any other Graph API call: GET sends the payload as the query string, anything else is a JSON POST.
raw, err := client.Request(ctx, "GET", whatsapp.DefaultBaseURL+"/"+phoneID, map[string]any{"fields": "id,verified_name"})
```

Endpoint: `POST {base}/{phone-number-id}/messages` with `Authorization: Bearer <token>` and a JSON body. The base URL
defaults to `https://graph.facebook.com/v27.0` (`DefaultBaseURL`).

`Deliver(ctx, route, msg)` resolves the recipient the way the Laravel Go channel does: the message's own `To`, then
`route`, then `Config.To`. `ErrMissingRecipient` when none is set.

### Config and options

| Field | Meaning |
| --- | --- |
| `PhoneNumberID`, `AccessToken` | Required. The token is redacted from `fmt` output, errors and logs. |
| `To` | Default recipient for `Deliver`. |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |
| `RetryTimes`, `RetrySleep` | Retries for rate-limited answers (HTTP 429 or error 130429). Zero means 3 retries and 1s; a negative `RetryTimes` disables retries. The wait honors the context. |

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` (include the version, for example
`https://graph.facebook.com/v21.0`, for proxies, other versions and tests), `WithLogger(*slog.Logger)` for one debug
line per send (texts and the token are never logged).

## Webhooks

Meta posts inbound messages and delivery statuses to your webhook URL. The package verifies and parses them, and can
serve the endpoint for you. In the Meta app dashboard (WhatsApp > Configuration) set the callback URL and a verify
token of your choice; the app secret is under App settings > Basic.

```go
handler := whatsapp.NewWebhookHandler(
	whatsapp.WebhookConfig{VerifyToken: os.Getenv("WHATSAPP_VERIFY_TOKEN"), AppSecret: os.Getenv("WHATSAPP_APP_SECRET")},
	func(ctx context.Context, w whatsapp.Webhook) error {
		for _, m := range w.Messages() { // flattened, with PhoneNumberID and ContactName
			fmt.Println(m.From, m.ContactName, m.Type, m.Content())
			_ = client.MarkAsRead(ctx, m.ID) // blue ticks
		}
		for _, s := range w.Statuses() { // sent, delivered, read, failed
			if err := s.Err(); err != nil { // failed: an *APIError with Meta's code
				log.Printf("%s failed: %v (permanent: %v)", s.ID, err, err.Permanent())
			}
		}
		return nil // an error answers 500, so Meta retries
	},
)
http.Handle("/whatsapp/webhook", handler)
```

The handler answers GET with the challenge (200) or 403, and POST with 200 after the callback succeeds. It reads the
raw body (413 above 4 MiB, change it with `WithMaxBodyBytes`), checks `X-Hub-Signature-256` (401), parses (400) and
returns 500 when the callback fails. Other methods get 405. An empty verify token or app secret is refused with 500,
never accepted. Use `WithWebhookLogger` to log refusals (bodies and secrets are never logged).

The pieces are public if you have your own server:

- `VerifyChallenge(query url.Values, verifyToken string) (string, error)`: the GET handshake, constant-time compare.
  Errors: `ErrInvalidVerifyToken`, `ErrMissingVerifyToken`, `ErrInvalidVerifyRequest`.
- `VerifySignature(body []byte, header, appSecret string) error`: HMAC-SHA256 over the **raw** body bytes, compared with
  `hmac.Equal`. Errors: `ErrInvalidSignature`, `ErrMissingAppSecret`. Verify before you parse, on the same bytes.
- `ParseWebhook(body []byte) (Webhook, error)`: typed `Webhook` > `Entry` > `Changes` > `Value` with `Metadata`,
  `Contacts`, `Messages` (text, image, document, audio, video, sticker, location, button, interactive, reaction,
  `Context`), `Statuses` (`Conversation`, `Pricing`, `Errors`) and `Errors`. Unknown fields are ignored. Bad input wraps
  `ErrInvalidWebhook`.
- `Webhook.Messages() []InboundMessage` and `Webhook.Statuses() []StatusUpdate`: every message or status of the
  notification with `PhoneNumberID`, `DisplayPhoneNumber` and (messages) `ContactName`. `Content()` returns the text,
  caption, button text or chosen reply title; `Media()` the media of a media message; `Time()` the timestamp.
- `StatusUpdate.Err() *APIError` (and `WebhookError.APIError()`): a failed status as the same `*APIError` the send
  methods return, so `Permanent()`, `Describe()` and `errors.Is(err, whatsapp.ErrOutsideWindow)` work on it.
- `Client.MarkAsRead(ctx, messageID) error`: `POST /{phone-number-id}/messages` with `status: read`.

Reply within a few seconds: Meta retries a notification that is not answered with 200, so queue slow work instead of
doing it in the callback.

## Errors

Every method that talks to the network takes a `context.Context` first.

- Meta refusals are `*APIError` with `Code` (Meta's `error.code`, or the HTTP status when no error object came),
  `SubCode` (`error_subcode`), `Type`, `Description`, `FBTraceID` (`fbtrace_id`) and `HTTPStatus`. An `error` object
  inside a 200 answer is an error too. `Describe()` gives ready English and Turkish texts for rate limit, invalid
  token, invalid number and closed window.
- Match errors with `errors.Is`: a category sentinel (`ErrAuth`, `ErrRateLimited`, `ErrInvalidNumber`,
  `ErrNotOnWhatsApp`, `ErrRecipientNotAllowed`, `ErrOutsideWindow`) or an exact code,
  `errors.Is(err, &whatsapp.APIError{Code: 131030})`. Helpers: `IsRateLimit`, `IsInvalidToken`, `IsInvalidPhoneNumber`,
  `IsPhoneNumberNotOnWhatsApp`, `IsRecipientNotAllowed`, `IsOutsideMessageWindow`.
- Local problems wrap exported sentinels: `ErrInvalidConfig` (with `ErrMissingToken` or `ErrMissingPhoneNumberID`),
  `ErrMissingRecipient`, `ErrEmptyMessage`, `ErrMessageTooLong`, `ErrInvalidTemplate`, `ErrInvalidMedia`. They are
  raised before any request is made. Webhook problems have their own sentinels, see [Webhooks](#webhooks).
- `Permanent() bool` is true for errors that retrying cannot fix: invalid or expired token (190, 401), invalid
  parameters (100, 131008, 131009), permissions (10, 200-299), undeliverable or not allowed recipient (131026,
  131030), closed 24-hour window (131047), 131021, 131031, 131051-131053, template errors (132000-132999) and every
  local error. It is false for rate limits (HTTP 429, 4, 80007, 130429), temporary problems (1, 2, 131000, 131016,
  HTTP 5xx), unknown codes and transport failures. Laravel Go's queue reads this method to stop retrying.

```go
_, err := client.Send(ctx, msg)
var apiErr *whatsapp.APIError
switch {
case errors.Is(err, whatsapp.ErrOutsideWindow):
	// resend as a template
case errors.As(err, &apiErr):
	log.Printf("WhatsApp %d (trace %s): %s", apiErr.Code, apiErr.FBTraceID, apiErr.Description)
}
```

## Testing

The test suite uses `httptest` fake servers only and never calls Meta. Use `WithBaseURL(server.URL)` to point your own
tests at a fake server.

## Scope

Ported from the `laravel-whatsapp` Rust crate: text, template, image, document, audio and video messages by link, raw
requests, and the error handling above. Like the crate it sends phone numbers verbatim (no normalization) and has no
media upload by id. Webhook verification, parsing and `MarkAsRead` (v0.2.0) are additions of the Go module.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-whatsapp): I reply within one working day.

## License

MIT.
