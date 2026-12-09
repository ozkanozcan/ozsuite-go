# twilio

[Twilio](https://www.twilio.com) REST API client for Go: SMS, MMS, WhatsApp, content templates, voice calls and
webhook signature validation. Standard library only, no framework needed. Part of OzSuite for Go. It is the Go
counterpart of the `laravel-twilio` Rust crate and of the PHP package
[`laravel-notification-channels/twilio`](https://github.com/laravel-notification-channels/twilio).

For Laravel Go notifications use the adapter module, see [laravelgo/twilio](../laravelgo/twilio).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/twilio](../laravelgo/twilio) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/twilio
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := twilio.New(twilio.Config{
	AccountSID: os.Getenv("TWILIO_ACCOUNT_SID"),
	AuthToken:  os.Getenv("TWILIO_AUTH_TOKEN"),
	From:       "+15550001111", // default sender
})
if err != nil {
	return err // wraps twilio.ErrInvalidConfig
}

// SMS
res, err := client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Hello"})
fmt.Println(res.SID, res.Status)

// MMS: media URLs
client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Look", MediaURLs: []string{"https://picsum.photos/300"}})

// WhatsApp: the "whatsapp:" prefix is added to the recipient and the sender
client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Hello", WhatsApp: true, From: "+14155238886"})

// Content template
client.Send(ctx, twilio.Message{To: "+15558675309", ContentSID: "HXXXXXXXX", ContentVariables: map[string]string{"1": "John"}})

// Messaging Service instead of a From number, with a status callback
client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Hi", MessagingServiceSID: "MGXXXXXXXX", StatusCallback: "https://example.com/status"})

// Voice call: TwiML URL, or read a text aloud
call := twilio.Say("Your account was approved")
call.To = "+15558675309"
client.Call(ctx, call)
client.Call(ctx, twilio.CallMessage{To: "+15558675309", URL: "https://example.com/twiml"})

// Verify credentials
account, err := client.FetchAccount(ctx)
```

API key authentication: set `APIKeySID` and `APIKeySecret` (with the `AccountSID`). The API key wins when an auth token is
set as well.

### Config and options

| Field | Meaning |
| --- | --- |
| `AccountSID` | Required. |
| `AuthToken`, or `APIKeySID` plus `APIKeySecret` | One of the two credential pairs is required. Secrets are redacted from `fmt` output and never logged. |
| `From` | Default sender number. |
| `AlphanumericSender` | Sender id used by messages with `UseAlphanumericSender`. |
| `MessagingServiceSID` | Default Messaging Service SID. A message can set its own. |
| `ShortenURLs` | Turns on Twilio's URL shortener. |
| `DebugTo` | Replaces the recipient of every message and call (development). |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` for proxies and tests,
`WithLogger(*slog.Logger)` for one debug line per request (bodies and secrets are never logged).

`Message` fields map to Twilio parameters: `Body`, `From`, `MessagingServiceSID`, `MediaURLs` (`MediaUrl`),
`ContentSID`, `ContentVariables` (sent as JSON), `StatusCallback`, `ApplicationSID`, `ForceDelivery`, `MaxPrice`,
`ProvideFeedback`, `ValidityPeriod`, `Attempt`, `ContentRetention`, `AddressRetention`, `SmartEncoded`,
`PersistentAction`, `ScheduleType`, `SendAt`, `SendAsMMS`, `RiskCheck`. `CallMessage` fields: `URL`, `TwiML`, `From`,
`Method`, `StatusCallback`, `StatusCallbackMethod`, `FallbackURL`, `FallbackMethod`, `ApplicationSID`. Both round-trip
through JSON.

## Webhook signatures

Twilio signs webhook requests with the `X-Twilio-Signature` header (base64 HMAC-SHA1 of the URL plus the sorted POST
parameters, keyed with the auth token).

```go
func handler(w http.ResponseWriter, r *http.Request) {
	// publicURL is the URL configured in the Twilio console, exactly (scheme, host, path, query).
	if err := twilio.ValidateRequest(authToken, publicURL, r); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// r.PostForm holds the parameters (ValidateRequest has parsed the body).
}
```

Lower level: `Signature(token, url, params)` and `ValidateSignature(token, url, params, signature)`. The comparison is
constant time, and the URL is also tried with the default port added or removed. Signatures over a JSON body
(`bodySHA256`) are not covered.

## Errors

Every method that talks to the network takes a `context.Context` first.

- Twilio refusals are `*APIError` with `Code` (Twilio's error code, or the HTTP status when the body has none),
  `Message`, `MoreInfo` (documentation link) and `Status`.
- Match errors with `errors.Is`: a category sentinel (`ErrAuth`, `ErrRateLimited`, `ErrInvalidNumber`,
  `ErrUnverifiedNumber`, `ErrRegionDisabled`, `ErrOptedOut`) or an exact code,
  `errors.Is(err, &twilio.APIError{Code: 21211})`.
- Local problems wrap exported sentinels, raised before any request: `ErrInvalidConfig`, `ErrMissingCredentials`,
  `ErrMissingRecipient`, `ErrMissingFrom`, `ErrEmptyMessage`, `ErrMessageTooLong`, `ErrMissingTwiML`, `ErrTwiMLTooLong`.
- `Permanent() bool` is true for local errors and for HTTP 4xx answers except 408 and 429 (and code 20429), and for a
  2xx answer that cannot be parsed (the message was probably created, a retry would duplicate it). It is false for rate
  limits, 5xx answers and transport failures. Laravel Go's queue reads this method to stop retrying.

```go
_, err := client.Send(ctx, msg)
var apiErr *twilio.APIError
switch {
case errors.Is(err, twilio.ErrUnverifiedNumber):
	// trial account: verify the number first
case errors.As(err, &apiErr):
	log.Printf("Twilio %d: %s (%s)", apiErr.Code, apiErr.Message, apiErr.MoreInfo)
}
```

## Testing

The test suite uses `httptest` fake servers only and never calls Twilio. Use `WithBaseURL(server.URL)` to point your
own tests at a fake server.

## Not covered

Only Messages, Calls and the Account fetch are implemented, as in the Rust crate. Not covered: receiving message
status callbacks as typed values, message and call lookup or listing, Verify, Lookup, subaccounts, and retry logic
(the `Permanent` method tells your queue whether to retry). Not verified against a live Twilio account.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-twilio): I reply within one working day.

## License

MIT.
