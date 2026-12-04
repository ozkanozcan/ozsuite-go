package geocoder

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// sentinel is the type of the package's local errors. They are comparable
// constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors. Test for them with errors.Is.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad
	// configuration: a missing key, an unknown provider, a bad URL.
	ErrInvalidConfig sentinel = "geocoder: invalid configuration"
	// ErrInvalidArgument means a coordinate, query or argument is not valid.
	ErrInvalidArgument sentinel = "geocoder: invalid argument"
	// ErrUnsupported means the provider cannot answer this kind of query, for
	// example an address sent to an IP address provider.
	ErrUnsupported sentinel = "geocoder: operation not supported by the provider"
	// ErrProviderNotFound means no provider with that name is registered.
	ErrProviderNotFound sentinel = "geocoder: provider is not registered"
	// ErrNoProvider means the geocoder has no provider to ask.
	ErrNoProvider sentinel = "geocoder: no provider is registered"
	// ErrInvalidDumper means the dumper name is not a supported format.
	ErrInvalidDumper sentinel = "geocoder: invalid dumper"
)

// Category sentinels for APIError, for use with errors.Is.
var (
	// ErrAuth matches HTTP 401 and 403 and a provider's "request denied"
	// answers: the key or token was refused.
	ErrAuth = errors.New("geocoder: authentication failed")
	// ErrRateLimited matches HTTP 402 and 429 and a provider's quota
	// answers: the provider refuses more requests for now.
	ErrRateLimited = errors.New("geocoder: rate limit or quota exceeded")
)

// APIError is a provider refusing a request, or failing. It never contains
// credentials or the request URL.
type APIError struct {
	// Provider is the name of the provider that was asked.
	Provider string
	// StatusCode is the HTTP status. It is 200 when the provider reports the
	// failure inside a successful response, as Google does.
	StatusCode int
	// Code is the provider's own status code, such as REQUEST_DENIED. It may
	// be empty.
	Code string
	// Message is the provider's explanation. It may be empty.
	Message string

	kind apiKind
}

type apiKind int

const (
	kindOther apiKind = iota
	kindAuth
	kindQuota
)

// Error implements error.
func (e *APIError) Error() string {
	text := fmt.Sprintf("geocoder: %s answered HTTP %d", e.Provider, e.StatusCode)
	if e.Code != "" {
		text += " " + e.Code
	}
	if e.Message != "" {
		text += ": " + e.Message
	}

	return text
}

// Permanent reports whether repeating the same request cannot succeed: the
// provider refused it (HTTP below 500) and it was not a timeout or a rate
// limit. Laravel Go's queue reads this method to stop retrying.
func (e *APIError) Permanent() bool {
	if e.kind == kindQuota {
		return false
	}
	switch {
	case e.StatusCode >= http.StatusInternalServerError:
		return false
	case e.StatusCode == http.StatusRequestTimeout, e.StatusCode == http.StatusTooManyRequests, e.StatusCode == http.StatusPaymentRequired:
		return false
	}

	return true
}

// Is makes errors.Is(err, ErrAuth) and errors.Is(err, ErrRateLimited) work.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.kind == kindAuth || e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
	case ErrRateLimited:
		return e.kind == kindQuota || e.StatusCode == http.StatusTooManyRequests || e.StatusCode == http.StatusPaymentRequired
	}

	return false
}

// ProviderError attaches the name of a failing provider to the error of a
// chain. It unwraps to the provider's own error.
type ProviderError struct {
	// Provider is the name of the provider.
	Provider string
	// Err is what the provider returned.
	Err error
}

// Error implements error.
func (e *ProviderError) Error() string {
	return fmt.Sprintf("geocoder: provider %s: %v", e.Provider, e.Err)
}

// Unwrap returns the provider's error.
func (e *ProviderError) Unwrap() error { return e.Err }

// ChainError is returned by a Chain when every provider failed and none
// answered, not even with an empty list. It unwraps to the individual
// *ProviderError values, so errors.Is(err, ErrAuth) works on it.
type ChainError struct {
	// Failures lists what each provider returned.
	Failures []*ProviderError
}

// Error implements error.
func (e *ChainError) Error() string {
	parts := make([]string, len(e.Failures))
	for i, f := range e.Failures {
		parts[i] = f.Provider + ": " + f.Err.Error()
	}

	return "geocoder: every provider in the chain failed: " + strings.Join(parts, "; ")
}

// Unwrap returns the failures, for errors.Is and errors.As.
func (e *ChainError) Unwrap() []error {
	out := make([]error, len(e.Failures))
	for i, f := range e.Failures {
		out[i] = f
	}

	return out
}
