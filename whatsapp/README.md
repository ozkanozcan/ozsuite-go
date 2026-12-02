# whatsapp

[WhatsApp Business Cloud API](https://developers.facebook.com/docs/whatsapp/cloud-api) (Meta Graph API) client for Go.
Standard library only, no framework needed. Part of OzSuite for Go. It is the Go counterpart of the
`laravel-whatsapp` Rust crate.

For Laravel Go notifications use the adapter module, see [laravelgo/whatsapp](../laravelgo/whatsapp).
This is a community package, not an official Laravel package.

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
  raised before any request is made.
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
requests, and the error handling above. Like the crate it sends phone numbers verbatim (no normalization), has no media
upload by id, and has no webhook helpers.

## License

MIT.
