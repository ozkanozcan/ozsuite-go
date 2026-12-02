package geoip

import (
	"errors"
	"fmt"
	"net/http"
)

// sentinel is the type of the package's local errors. They are comparable
// constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised without or after a lookup. Test for them with errors.Is.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config,
	// driver configuration or option.
	ErrInvalidConfig sentinel = "geoip: invalid configuration"
	// ErrInvalidIP means the text is not an IPv4 or IPv6 address.
	ErrInvalidIP sentinel = "geoip: invalid IP address"
	// ErrNotFound means a driver does not know the address, or, from the
	// client, that no driver in the chain knows it.
	ErrNotFound sentinel = "geoip: location not found"
	// ErrDatabase means the local MaxMind database could not be read or is
	// not a usable database.
	ErrDatabase sentinel = "geoip: database error"
	// ErrUpdate wraps every failure of the database updater.
	ErrUpdate sentinel = "geoip: database update failed"
)

// Category sentinels for APIError, for use with errors.Is.
var (
	// ErrAuth matches HTTP 401 and 403: the key, token or account was refused.
	ErrAuth = errors.New("geoip: authentication failed")
	// ErrRateLimited matches HTTP 429 and quota errors (HTTP 402): the
	// service refuses more lookups for now.
	ErrRateLimited = errors.New("geoip: rate limit or quota exceeded")
)

// APIError is a web service refusing a lookup, or failing. It never contains
// credentials or the request URL.
type APIError struct {
	// Driver is the name of the driver that was asking.
	Driver string
	// StatusCode is the HTTP status. It is 200 when the service reports a
	// failure inside a successful response, as ip-api does.
	StatusCode int
	// Code is the service's own error code, such as MaxMind's
	// AUTHORIZATION_INVALID. It may be empty.
	Code string
	// Message is the service's explanation. It may be empty.
	Message string
}

// Error implements error.
func (e *APIError) Error() string {
	text := fmt.Sprintf("geoip: %s answered HTTP %d", e.Driver, e.StatusCode)
	if e.Code != "" {
		text += " " + e.Code
	}
	if e.Message != "" {
		text += ": " + e.Message
	}

	return text
}

// Permanent reports whether repeating the same request cannot succeed: the
// service refused it (HTTP below 500) and it was not a timeout or a rate
// limit. Laravel Go's queue reads this method to stop retrying.
func (e *APIError) Permanent() bool {
	switch {
	case e.StatusCode >= http.StatusInternalServerError:
		return false
	case e.StatusCode == http.StatusRequestTimeout, e.StatusCode == http.StatusTooManyRequests:
		return false
	case e.StatusCode == http.StatusPaymentRequired:
		return false
	}

	return true
}

// Is makes errors.Is(err, ErrAuth) and errors.Is(err, ErrRateLimited) work.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
	case ErrRateLimited:
		return e.StatusCode == http.StatusTooManyRequests || e.StatusCode == http.StatusPaymentRequired
	}

	return false
}

// DriverError attaches the name of the failing driver to an error returned
// from a lookup chain. It unwraps to the driver's own error.
type DriverError struct {
	// Driver is the name of the driver.
	Driver string
	// Err is what the driver returned.
	Err error
}

// Error implements error.
func (e *DriverError) Error() string { return fmt.Sprintf("geoip: driver %s: %v", e.Driver, e.Err) }

// Unwrap returns the driver's error.
func (e *DriverError) Unwrap() error { return e.Err }

// Permanent reports whether the underlying error is permanent. Errors that do
// not say so are treated as transient.
func (e *DriverError) Permanent() bool {
	var p interface{ Permanent() bool }

	return errors.As(e.Err, &p) && p.Permanent()
}
