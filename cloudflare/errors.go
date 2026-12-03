package cloudflare

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidRange means an entry, or a line of Cloudflare's answer, is
	// neither an IP address nor a CIDR range.
	ErrInvalidRange = errors.New("cloudflare: invalid range")
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = errors.New("cloudflare: invalid config")
	// ErrLoad wraps every failure to load the lists from Cloudflare, like the
	// "Failed to load trust proxies from Cloudflare server." exception of the
	// PHP package. The cause is reachable with errors.Is and errors.As.
	ErrLoad = errors.New("cloudflare: failed to load trust proxies from Cloudflare server")
)

// StatusError is Cloudflare answering with a status other than 2xx. It matches
// ErrLoad with errors.Is.
type StatusError struct {
	// URL is the URL that was requested.
	URL string
	// Status is the HTTP status code of the answer.
	Status int
}

// Error implements error.
func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: %s answered HTTP %d", ErrLoad.Error(), e.URL, e.Status)
}

// Is reports whether target is ErrLoad.
func (e *StatusError) Is(target error) bool { return target == ErrLoad }
