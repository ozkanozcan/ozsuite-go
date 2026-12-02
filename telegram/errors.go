package telegram

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before Telegram is called. Test for them with
// errors.Is. All of them are permanent: sending the same input again cannot succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "telegram: invalid configuration"
	// ErrMissingToken means no bot token is configured.
	ErrMissingToken sentinel = "telegram: bot token is not configured, set TELEGRAM_BOT_TOKEN in your .env file"
	// ErrMissingChatID means no chat id was given, not on the message, not from
	// the notifiable and not in the configuration.
	ErrMissingChatID sentinel = "telegram: no chat id provided, give the message a recipient or set TELEGRAM_CHAT_ID in your .env file"
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage sentinel = "telegram: the message needs text"
	// ErrMessageTooLong means the text exceeds MaxTextChars.
	ErrMessageTooLong sentinel = "telegram: the message text is too long"
	// ErrInvalidParseMode means a parse mode is not HTML, Markdown or MarkdownV2.
	ErrInvalidParseMode sentinel = "telegram: unknown parse mode, use HTML, Markdown or MarkdownV2"
	// ErrInvalidButton means an inline button has no text, or neither or both of url and callback data.
	ErrInvalidButton sentinel = "telegram: an inline button needs text and exactly one of url or callback data"
	// ErrMissingMedia means a photo or document reference is empty.
	ErrMissingMedia sentinel = "telegram: the photo or document needs a URL or file id"
	// ErrMissingMethod means a raw request was made without a method name.
	ErrMissingMethod sentinel = "telegram: no Bot API method name"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of Telegram error codes; match one exact code by comparing against
// &APIError{Code: 400} instead.
var (
	// ErrBadRequest matches code 400: Telegram rejected the request, for example chat not found.
	ErrBadRequest = errors.New("telegram: bad request")
	// ErrUnauthorized matches code 401: the bot token is wrong or revoked.
	ErrUnauthorized = errors.New("telegram: unauthorized")
	// ErrForbidden matches code 403: the bot was blocked by the user or lacks rights in the chat.
	ErrForbidden = errors.New("telegram: forbidden")
	// ErrNotFound matches code 404.
	ErrNotFound = errors.New("telegram: not found")
	// ErrRateLimited matches code 429: too many requests. See APIError.RetryAfter.
	ErrRateLimited = errors.New("telegram: rate limited")
	// ErrServer matches codes 500 and above: a Telegram-side failure, worth retrying.
	ErrServer = errors.New("telegram: server error")
)

// APIError is Telegram refusing a request: ok false, a non-2xx status, or an
// answer that is not a Bot API response at all.
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrForbidden)),
// or with a specific code: errors.Is(err, &APIError{Code: 403}).
type APIError struct {
	// Method is the Bot API method that failed, for example "sendMessage".
	Method string
	// Code is Telegram's error_code, or the HTTP status when Telegram sent none.
	Code int
	// Description is Telegram's description with the bot token removed.
	Description string
	// HTTPStatus is the HTTP status of the response.
	HTTPStatus int
	// RetryAfter is how long Telegram asked us to wait (parameters.retry_after),
	// zero when it did not say.
	RetryAfter time.Duration
	// MigrateToChatID is parameters.migrate_to_chat_id: the group became a
	// supergroup with this id. Zero when absent.
	MigrateToChatID int64
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("telegram: API error [%d]: %s", e.Code, e.Description)
}

// Permanent reports whether retrying the same request can never succeed:
// every client error except 429 and 408. Rate limits, server errors and
// unknown codes are transient.
func (e *APIError) Permanent() bool {
	return e.Code >= 400 && e.Code < 500 && e.Code != http.StatusTooManyRequests && e.Code != http.StatusRequestTimeout
}

// IsRateLimit reports code 429.
func (e *APIError) IsRateLimit() bool { return e.Code == http.StatusTooManyRequests }

// IsBotBlocked reports code 403: the user blocked the bot, or the bot lacks rights in the chat.
func (e *APIError) IsBotBlocked() bool { return e.Code == http.StatusForbidden }

// IsBadRequest reports code 400.
func (e *APIError) IsBadRequest() bool { return e.Code == http.StatusBadRequest }

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code, and Method when the target sets it).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrBadRequest:
		return e.Code == http.StatusBadRequest
	case ErrUnauthorized:
		return e.Code == http.StatusUnauthorized
	case ErrForbidden:
		return e.Code == http.StatusForbidden
	case ErrNotFound:
		return e.Code == http.StatusNotFound
	case ErrRateLimited:
		return e.Code == http.StatusTooManyRequests
	case ErrServer:
		return e.Code >= 500
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != 0 {
		return other.Code == e.Code && (other.Method == "" || other.Method == e.Method)
	}

	return false
}
