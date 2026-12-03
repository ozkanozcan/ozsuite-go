package paypal

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RetryPolicy decides which failures are retried and how long to wait: exponential backoff
// (500 ms, 1 s, 2 s ... up to MaxDelay) for 5xx, 429 and connection errors. POST and PATCH are only
// retried when the request carries an idempotency key, so a retry can never capture or pay twice.
type RetryPolicy struct {
	// MaxRetries is the number of retries after the first attempt (0 disables retries).
	MaxRetries int
	// BaseDelay is the first backoff (default 500 ms).
	BaseDelay time.Duration
	// MaxDelay caps the backoff (default 8 s).
	MaxDelay time.Duration
	// MaxRetryAfter is the longest Retry-After wait that is honored; a longer one fails at once (default 10 s).
	MaxRetryAfter time.Duration
}

// NewRetryPolicy returns the default policy with the given number of retries.
func NewRetryPolicy(maxRetries int) RetryPolicy {
	return RetryPolicy{
		MaxRetries:    maxRetries,
		BaseDelay:     500 * time.Millisecond,
		MaxDelay:      8 * time.Second,
		MaxRetryAfter: 10 * time.Second,
	}
}

// NoRetry returns a policy that never retries.
func NoRetry() RetryPolicy { return NewRetryPolicy(0) }

// IsSafeToRetry reports whether a request can be repeated without side effects: reads, PUT and DELETE,
// requests with an idempotency key, and the token request.
func IsSafeToRetry(method string, hasRequestID bool, path string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	}
	if hasRequestID {
		return true
	}
	path, _, _ = strings.Cut(path, "?")

	return strings.HasSuffix(path, "/v1/oauth2/token")
}

// AfterStatus returns how long to wait before retrying an HTTP error status, or false to give up.
func (p RetryPolicy) AfterStatus(retries int, safe bool, status int, retryAfter string) (time.Duration, bool) {
	if retries >= p.MaxRetries || !safe {
		return 0, false
	}
	if status == http.StatusTooManyRequests {
		wait, ok := ParseRetryAfter(retryAfter)
		switch {
		case !ok:
			return p.Backoff(retries + 1), true
		case wait > p.MaxRetryAfter:
			return 0, false
		default:
			return wait, true
		}
	}
	if status >= 500 {
		return p.Backoff(retries + 1), true
	}

	return 0, false
}

// AfterError returns how long to wait before retrying a transport failure, or false to give up.
// Connection failures are always retried; timeouts only for safe requests.
func (p RetryPolicy) AfterError(retries int, safe bool, kind TransportErrorKind) (time.Duration, bool) {
	if retries >= p.MaxRetries {
		return 0, false
	}
	switch {
	case kind == TransportConnect, kind == TransportTimeout && safe:
		return p.Backoff(retries + 1), true
	}

	return 0, false
}

// Backoff returns the wait before the given retry attempt (1 for the first retry).
func (p RetryPolicy) Backoff(attempt int) time.Duration {
	delay := p.BaseDelay
	for i := 1; i < attempt && delay < p.MaxDelay; i++ {
		delay *= 2
	}

	return min(delay, p.MaxDelay)
}

// ParseRetryAfter reads a Retry-After header: seconds or an HTTP date.
func ParseRetryAfter(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		return time.Duration(max(seconds, 0)) * time.Second, true
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}

	return max(time.Until(at), 0), true
}
