package mollie

import (
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Strategy is how the delay grows between attempts.
type Strategy string

const (
	// Linear waits attempt * Delay (the PHP default, delayIncreaseMs).
	Linear Strategy = "linear"
	// Exponential waits Delay * Multiplier^(attempt-1), capped at MaxDelay.
	Exponential Strategy = "exponential"
)

// RetryPolicy decides which failures are retried and how long to wait, like the PHP SDK's
// LinearRetryStrategy and ExponentialRetryStrategy. Connection errors and HTTP 429 are retried; a
// timeout only when the request is safe to repeat. A POST is safe only with an Idempotency-Key, which
// the client adds to every POST by default. A Retry-After above MaxRetryAfter is not waited for.
type RetryPolicy struct {
	// MaxRetries is the number of retries after the first attempt (0 disables retries).
	MaxRetries int
	// Delay is the base delay (MOLLIE_RETRY_DELAY_MS).
	Delay time.Duration
	// Strategy is Linear (default) or Exponential.
	Strategy Strategy
	// Multiplier is the exponential growth factor (default 2).
	Multiplier float64
	// MaxDelay caps the exponential delay (default 30 s).
	MaxDelay time.Duration
	// Jitter randomises exponential delays between 50% and 100%.
	Jitter bool
	// MaxRetryAfter is the longest Retry-After honoured (default 30 s).
	MaxRetryAfter time.Duration
}

// DefaultRetryPolicy is the PHP default: linear, 5 retries, 1 second.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{MaxRetries: 5, Delay: time.Second, Strategy: Linear, Multiplier: 2, MaxDelay: 30 * time.Second, MaxRetryAfter: 30 * time.Second}
}

// ExponentialRetryPolicy returns the exponential strategy with the PHP defaults (multiplier 2, 30 s cap, jitter).
func ExponentialRetryPolicy(maxRetries int, delay time.Duration) RetryPolicy {
	p := DefaultRetryPolicy()
	p.MaxRetries, p.Delay, p.Strategy, p.Jitter = maxRetries, delay, Exponential, true

	return p
}

// NoRetry returns a policy that never retries.
func NoRetry() RetryPolicy {
	p := DefaultRetryPolicy()
	p.MaxRetries = 0

	return p
}

// IsSafeToRetry reports whether a request can be repeated without side effects.
func IsSafeToRetry(method string, hasIdempotencyKey bool) bool {
	return !strings.EqualFold(method, http.MethodPost) || hasIdempotencyKey
}

// Backoff returns the delay before the attempt-th retry (1-based).
func (p RetryPolicy) Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if p.Strategy != Exponential {
		return p.Delay * time.Duration(attempt)
	}
	multiplier := p.Multiplier
	if multiplier < 1 {
		multiplier = 1
	}
	maxDelay := p.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 30 * time.Second
	}
	seconds := math.Min(p.Delay.Seconds()*math.Pow(multiplier, float64(attempt-1)), maxDelay.Seconds())
	if p.Jitter {
		seconds *= 0.5 + 0.5*rand.Float64()
	}

	return time.Duration(seconds * float64(time.Second))
}

// AfterStatus returns how long to wait before retrying an HTTP error status, or false to give up.
func (p RetryPolicy) AfterStatus(retries int, safe bool, status int, retryAfter string) (time.Duration, bool) {
	if retries >= p.MaxRetries || !safe || status != http.StatusTooManyRequests {
		return 0, false
	}
	wait, ok := ParseRetryAfter(retryAfter)
	if !ok {
		return p.Backoff(retries + 1), true
	}
	limit := p.MaxRetryAfter
	if limit <= 0 {
		limit = 30 * time.Second
	}
	if wait > limit {
		return 0, false
	}

	return wait, true
}

// AfterError returns how long to wait before retrying a transport error. connect says the request
// never reached Mollie (always safe); timeouts are retried only for safe requests.
func (p RetryPolicy) AfterError(retries int, safe, connect bool) (time.Duration, bool) {
	if retries >= p.MaxRetries || (!connect && !safe) {
		return 0, false
	}

	return p.Backoff(retries + 1), true
}

// ParseRetryAfter reads a Retry-After value given in seconds or as an HTTP date.
func ParseRetryAfter(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(max(seconds, 0)) * time.Second, true
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(time.Until(at), 0), true
	}

	return 0, false
}
