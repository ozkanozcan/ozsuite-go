package whatsapp

import (
	"errors"
	"fmt"
	"strings"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before WhatsApp is called. Test for them with
// errors.Is. All of them are permanent: sending the same input again cannot
// succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "whatsapp: invalid configuration"
	// ErrMissingToken means the access token is empty (WHATSAPP_ACCESS_TOKEN).
	ErrMissingToken sentinel = "whatsapp: access token is not configured"
	// ErrMissingPhoneNumberID means the phone number id is empty (WHATSAPP_PHONE_NUMBER_ID).
	ErrMissingPhoneNumberID sentinel = "whatsapp: phone number id is not configured"
	// ErrMissingRecipient means no recipient could be resolved: not on the
	// message, not from the route, not in Config.To.
	ErrMissingRecipient sentinel = "whatsapp: no recipient phone number"
	// ErrEmptyMessage means the message has neither text nor a template.
	ErrEmptyMessage sentinel = "whatsapp: the message needs text or a template"
	// ErrMessageTooLong means the text exceeds MaxTextChars.
	ErrMessageTooLong sentinel = "whatsapp: the message text is too long"
	// ErrInvalidTemplate means a template has no name or no language.
	ErrInvalidTemplate sentinel = "whatsapp: a template needs a name and a language code"
	// ErrInvalidMedia means a media message has no link.
	ErrInvalidMedia sentinel = "whatsapp: a media message needs a link"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of Meta error codes; match one exact code by comparing against
// &APIError{Code: 131030} instead.
var (
	// ErrAuth matches HTTP 401 and Meta's OAuth error code 190 (and 401): an invalid or expired token.
	ErrAuth = errors.New("whatsapp: invalid or expired access token")
	// ErrRateLimited matches HTTP 429 and the throttling codes 4, 80007, 130429 and 429.
	ErrRateLimited = errors.New("whatsapp: rate limit reached")
	// ErrInvalidNumber matches code 131009: the recipient parameter was rejected.
	ErrInvalidNumber = errors.New("whatsapp: invalid recipient phone number")
	// ErrNotOnWhatsApp matches code 131026: the message is undeliverable, the recipient is not reachable on WhatsApp.
	ErrNotOnWhatsApp = errors.New("whatsapp: recipient is not on WhatsApp")
	// ErrRecipientNotAllowed matches code 131030: the recipient is not on the allowed list of a test number.
	ErrRecipientNotAllowed = errors.New("whatsapp: recipient is not on the allowed list")
	// ErrOutsideWindow matches code 131047: the 24-hour customer service window has expired; use a template.
	ErrOutsideWindow = errors.New("whatsapp: outside the 24-hour customer service window")
)

// Meta error codes the client knows by name. Any other code is still carried
// by APIError.Code.
const (
	// CodeUnknown is an unknown Meta error (1).
	CodeUnknown = 1
	// CodeServiceUnavailable is a temporary Meta outage (2).
	CodeServiceUnavailable = 2
	// CodeAppRateLimit is the app-level rate limit (4).
	CodeAppRateLimit = 4
	// CodeInvalidParameter is a generic invalid parameter (100).
	CodeInvalidParameter = 100
	// CodeInvalidToken is an invalid or expired OAuth access token (190).
	CodeInvalidToken = 190
	// CodeHTTPUnauthorized is HTTP 401 used as a code when Meta sent none.
	CodeHTTPUnauthorized = 401
	// CodeHTTPTooManyRequests is HTTP 429 used as a code when Meta sent none.
	CodeHTTPTooManyRequests = 429
	// CodeAccountRateLimit is the WhatsApp Business account rate limit (80007).
	CodeAccountRateLimit = 80007
	// CodeGenericUserError is a generic user error (131000).
	CodeGenericUserError = 131000
	// CodeRequiredParameter is a missing required parameter (131008).
	CodeRequiredParameter = 131008
	// CodeInvalidRecipient is an invalid parameter value, used for a bad recipient (131009).
	CodeInvalidRecipient = 131009
	// CodeServiceTemporary is a temporary Cloud API service problem (131016).
	CodeServiceTemporary = 131016
	// CodeUndeliverable is a message that could not be delivered (131026).
	CodeUndeliverable = 131026
	// CodeNotAllowed is a recipient not on a test number's allowed list (131030).
	CodeNotAllowed = 131030
	// CodeOutsideWindow is a free-form message outside the 24-hour window (131047).
	CodeOutsideWindow = 131047
	// CodeThroughput is the Cloud API throughput limit (130429).
	CodeThroughput = 130429
)

// APIError is Meta refusing a request, parsed from the Graph API error object
// (code, message, error_subcode, fbtrace_id) or, when no error object came,
// from the HTTP status.
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrAuth)),
// or with a specific code: errors.Is(err, &APIError{Code: 131030}).
type APIError struct {
	// Code is Meta's error.code, or the HTTP status when Meta sent none.
	Code int
	// SubCode is Meta's error_subcode, 0 when absent.
	SubCode int
	// Type is Meta's error.type, for example "OAuthException".
	Type string
	// Description is Meta's error.message with the access token redacted.
	Description string
	// FBTraceID is Meta's fbtrace_id, useful for support requests.
	FBTraceID string
	// HTTPStatus is the HTTP status of the response, 0 when unknown.
	HTTPStatus int
}

// Error implements error.
func (e *APIError) Error() string {
	text := e.Description
	if text == "" {
		text = "unknown WhatsApp API error"
	}
	msg := fmt.Sprintf("whatsapp: API error [%d]: %s", e.Code, text)
	if e.SubCode != 0 {
		msg += fmt.Sprintf(" (subcode %d)", e.SubCode)
	}
	if e.FBTraceID != "" {
		msg += " (fbtrace_id " + e.FBTraceID + ")"
	}

	return msg
}

// Text is an error described in English and Turkish.
type Text struct {
	// EN is the English text.
	EN string
	// TR is the Turkish text.
	TR string
}

// Describe returns a ready-made English and Turkish text for the error
// categories that need user action, and false for other codes.
func (e *APIError) Describe() (Text, bool) {
	switch {
	case e.IsRateLimit():
		return Text{
			EN: "WhatsApp API rate limit reached. Please wait before sending more messages.",
			TR: "WhatsApp API hız limiti aşıldı. Lütfen daha fazla mesaj göndermeden önce bekleyin.",
		}, true
	case e.IsInvalidToken():
		return Text{
			EN: "The WhatsApp access token is invalid or has expired. Generate a new token from Meta Business Manager.",
			TR: "WhatsApp erişim tokeni geçersiz veya süresi dolmuş. Meta Business Manager üzerinden yeni bir token oluşturun.",
		}, true
	case e.IsInvalidPhoneNumber():
		return Text{
			EN: "The recipient phone number is not a valid WhatsApp number.",
			TR: "Alıcı numarası geçerli bir WhatsApp numarası değil.",
		}, true
	case e.IsOutsideMessageWindow():
		return Text{
			EN: "Message cannot be sent: the 24-hour customer service window has expired. Use a template message instead.",
			TR: "Mesaj gönderilemedi: 24 saatlik müşteri hizmet penceresi dolmuş. Bunun yerine bir şablon mesajı kullanın.",
		}, true
	}

	return Text{}, false
}

// IsRateLimit reports HTTP 429 and the throttling codes 429, 130429
// (throughput), 80007 (account rate limit) and 4 (app rate limit).
func (e *APIError) IsRateLimit() bool {
	switch e.Code {
	case CodeHTTPTooManyRequests, CodeThroughput, CodeAccountRateLimit, CodeAppRateLimit:
		return true
	}

	return e.HTTPStatus == 429
}

// IsInvalidToken reports HTTP 401 and the codes 401 and 190.
func (e *APIError) IsInvalidToken() bool {
	return e.Code == CodeHTTPUnauthorized || e.Code == CodeInvalidToken || e.HTTPStatus == 401
}

// IsInvalidPhoneNumber reports code 131009 (invalid parameter value).
func (e *APIError) IsInvalidPhoneNumber() bool { return e.Code == CodeInvalidRecipient }

// IsPhoneNumberNotOnWhatsApp reports code 131026 (message undeliverable).
func (e *APIError) IsPhoneNumberNotOnWhatsApp() bool { return e.Code == CodeUndeliverable }

// IsRecipientNotAllowed reports code 131030 (not on the test number's allowed list).
func (e *APIError) IsRecipientNotAllowed() bool { return e.Code == CodeNotAllowed }

// IsOutsideMessageWindow reports code 131047 (more than 24 hours since the
// recipient last wrote; use a template).
func (e *APIError) IsOutsideMessageWindow() bool { return e.Code == CodeOutsideWindow }

// Permanent reports whether retrying the same request can never succeed.
//
// Permanent: an invalid or expired token, invalid parameters (100, 131008,
// 131009), permission errors (10, 200-299), an undeliverable or not allowed
// recipient (131026, 131030), a closed customer service window (131047),
// unsupported or expired media messages (131051, 131052, 131053), a locked
// account (131031), and template errors (132000-132999). Not permanent: rate
// limits (HTTP 429, 4, 80007, 130429), temporary Meta problems (1, 2, 131000,
// 131016, HTTP 5xx), and unknown codes.
func (e *APIError) Permanent() bool {
	if e.IsRateLimit() {
		return false
	}
	if e.IsInvalidToken() {
		return true
	}

	switch e.Code {
	case CodeInvalidParameter, 10, CodeRequiredParameter, CodeInvalidRecipient,
		131021, CodeUndeliverable, CodeNotAllowed, 131031, CodeOutsideWindow,
		131051, 131052, 131053:
		return true
	}
	if e.Code >= 200 && e.Code <= 299 {
		return true
	}
	if e.Code >= 132000 && e.Code <= 132999 {
		return true
	}

	return false
}

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.IsInvalidToken()
	case ErrRateLimited:
		return e.IsRateLimit()
	case ErrInvalidNumber:
		return e.IsInvalidPhoneNumber()
	case ErrNotOnWhatsApp:
		return e.IsPhoneNumberNotOnWhatsApp()
	case ErrRecipientNotAllowed:
		return e.IsRecipientNotAllowed()
	case ErrOutsideWindow:
		return e.IsOutsideMessageWindow()
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != 0 {
		return other.Code == e.Code
	}

	return false
}

func redact(text, token string) string {
	if token == "" {
		return text
	}

	return strings.ReplaceAll(text, token, "[REDACTED]")
}
