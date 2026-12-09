package webpush

import (
	"errors"
	"fmt"
	"net/url"
	"time"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before a push service is called. Test for them with
// errors.Is. All of them are permanent: sending the same input again cannot
// succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "webpush: invalid configuration"
	// ErrMissingVAPIDKeys means no VAPID key pair is configured.
	ErrMissingVAPIDKeys sentinel = "webpush: set the VAPID public and private keys or a PEM file"
	// ErrInvalidVAPIDKeys means the VAPID keys cannot be decoded or do not form a P-256 key pair.
	ErrInvalidVAPIDKeys sentinel = "webpush: invalid VAPID keys"
	// ErrInvalidSubject means the VAPID subject is neither an http(s) URL nor a mailto: address.
	ErrInvalidSubject sentinel = "webpush: the VAPID subject must be an http(s) URL or a mailto: address"
	// ErrInvalidSubscription means the endpoint or the keys of a subscription are unusable.
	ErrInvalidSubscription sentinel = "webpush: invalid subscription"
	// ErrUnsupportedEncoding means the subscription asks for an unknown content
	// coding. aes128gcm and the legacy aesgcm (sent as aes128gcm) are accepted.
	ErrUnsupportedEncoding sentinel = "webpush: unsupported content encoding (only aes128gcm and aesgcm are accepted)"
	// ErrPayloadTooLarge means the payload is longer than MaxPayloadLength bytes.
	ErrPayloadTooLarge sentinel = "webpush: the payload must not be longer than 4078 bytes"
	// ErrInvalidOptions means the TTL, urgency or topic of a message is invalid.
	ErrInvalidOptions sentinel = "webpush: invalid message options"
	// ErrTitleRequired means a declarative message has no title.
	ErrTitleRequired sentinel = "webpush: a declarative message needs a title"
	// ErrNavigateRequired means a declarative message has no navigate URL.
	ErrNavigateRequired sentinel = "webpush: a declarative message needs a navigate URL"
)

// ErrExpired matches an *APIError whose status (404 or 410) says the
// subscription is gone and should be deleted:
//
//	if errors.Is(err, webpush.ErrExpired) { /* delete the subscription */ }
var ErrExpired = errors.New("webpush: the subscription has expired or was unsubscribed")

// APIError is a push service refusing a message with a non-2xx status.
type APIError struct {
	// Status is the HTTP status of the response.
	Status int
	// Origin is the scheme and host of the endpoint. The full endpoint is a
	// secret capability URL, so it is left out of errors.
	Origin string
	// Body is the start of the response body (at most 512 bytes).
	Body string
	// RetryAfter is the delay of the Retry-After header, zero when absent.
	RetryAfter time.Duration
}

// Error implements error.
func (e *APIError) Error() string {
	text := fmt.Sprintf("webpush: push service %s answered HTTP %d", e.Origin, e.Status)
	if e.Body != "" {
		text += ": " + e.Body
	}

	return text
}

// Expired reports a 404 or 410 answer: the subscription no longer exists.
func (e *APIError) Expired() bool { return e.Status == 404 || e.Status == 410 }

// Permanent reports whether retrying the same request can never succeed: every
// client error (HTTP 4xx) except 408 and 429. Server errors are transient.
func (e *APIError) Permanent() bool {
	return e.Status >= 400 && e.Status < 500 && e.Status != 408 && e.Status != 429
}

// Is makes errors.Is(err, ErrExpired) true for expired subscriptions.
func (e *APIError) Is(target error) bool { return target == ErrExpired && e.Expired() }

// scrubURL drops the endpoint from transport errors, because the endpoint is
// a secret capability URL.
func scrubURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("webpush: %s: %w", urlErr.Op, urlErr.Err)
	}

	return err
}
