package mollie

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel errors for errors.Is.
var (
	// ErrConfig wraps every configuration error.
	ErrConfig = errors.New("mollie: invalid configuration")
	// ErrInvalidArgument wraps errors found before any request is sent.
	ErrInvalidArgument = errors.New("mollie: invalid argument")
	// ErrDecode means Mollie answered with a body that could not be decoded.
	ErrDecode = errors.New("mollie: invalid response")
	// ErrInvalidSignature means a webhook signature is missing, malformed or does not match.
	ErrInvalidSignature = errors.New("mollie: invalid webhook signature")

	// ErrUnauthorized matches an APIError with status 401.
	ErrUnauthorized = errors.New("mollie: unauthorized")
	// ErrNotFound matches an APIError with status 404.
	ErrNotFound = errors.New("mollie: not found")
	// ErrValidation matches an APIError with status 422.
	ErrValidation = errors.New("mollie: unprocessable entity")
	// ErrRateLimited matches an APIError with status 429.
	ErrRateLimited = errors.New("mollie: rate limited")
)

func configErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrConfig, fmt.Sprintf(format, args...))
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf(format, args...))
}

// APIError is Mollie refusing a request, the counterpart of the PHP SDK's ApiException,
// ValidationException and TooManyRequestsException.
type APIError struct {
	// Status is the HTTP status code.
	Status int
	// Title is Mollie's title, such as "Unprocessable Entity", or the OAuth error code.
	Title string
	// Detail is Mollie's human-readable detail.
	Detail string
	// Field is the request field behind a 422.
	Field string
	// Documentation is the documentation link of the error.
	Documentation string
	// RetryAfter is how long a 429 asks the client to wait (zero when absent).
	RetryAfter time.Duration
	// Raw is the decoded response body, or the body text when it was not JSON.
	Raw any
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("Mollie API error [%d] %s: %s", e.Status, e.Title, e.Detail)
}

// Is lets errors.Is match the category sentinels and another *APIError by status.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == 401
	case ErrNotFound:
		return e.Status == 404
	case ErrValidation:
		return e.Status == 422
	case ErrRateLimited:
		return e.Status == 429
	}
	if other, ok := target.(*APIError); ok {
		return other.Status == e.Status
	}

	return false
}

func newAPIError(status int, body []byte, retryAfter string) *APIError {
	e := &APIError{Status: status}
	var raw map[string]any
	if json.Unmarshal(body, &raw) == nil && raw != nil {
		e.Raw = raw
		str := func(key string) string { s, _ := raw[key].(string); return s }
		e.Title = firstNonEmpty(str("title"), str("error"))
		e.Detail = firstNonEmpty(str("detail"), str("error_description"))
		e.Field = str("field")
		if links, ok := raw["_links"].(map[string]any); ok {
			if doc, ok := links["documentation"].(map[string]any); ok {
				e.Documentation, _ = doc["href"].(string)
			}
		}
	} else {
		e.Raw = strings.TrimSpace(string(body))
		e.Detail, _ = e.Raw.(string)
	}
	if e.Title == "" {
		e.Title = fmt.Sprintf("HTTP %d", status)
	}
	if e.Detail == "" {
		e.Detail = "Mollie returned an error without a detail"
	}
	if wait, ok := ParseRetryAfter(retryAfter); ok {
		e.RetryAfter = wait
	}

	return e
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
