package sendgrid

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before SendGrid is called. Test for them with
// errors.Is. All of them are permanent: sending the same input again cannot
// succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "sendgrid: invalid configuration"
	// ErrMissingAPIKey means no API key is configured.
	ErrMissingAPIKey sentinel = "sendgrid: no API key is configured (set SENDGRID_API_KEY)"
	// ErrMissingFrom means the mail has no sender address.
	ErrMissingFrom sentinel = "sendgrid: the email needs a sender (from) address"
	// ErrMissingRecipient means the mail has no "to" recipient.
	ErrMissingRecipient sentinel = "sendgrid: the email needs at least one \"to\" recipient"
	// ErrMissingContent means the mail has neither a body nor a template id.
	ErrMissingContent sentinel = "sendgrid: the email needs a text or HTML body, or a SendGrid template id"
	// ErrInvalidAttachment means an attachment has no content or no filename.
	ErrInvalidAttachment sentinel = "sendgrid: an attachment needs content and a filename"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of HTTP statuses.
var (
	// ErrAuth matches 401 and 403: the API key is wrong, revoked or lacks the "Mail Send" permission.
	ErrAuth = errors.New("sendgrid: authentication failed")
	// ErrBadRequest matches 400, 413 and 422: SendGrid rejected the payload.
	ErrBadRequest = errors.New("sendgrid: the request was rejected")
	// ErrRateLimited matches 429: a sending or request limit was hit.
	ErrRateLimited = errors.New("sendgrid: rate limit exceeded")
	// ErrServer matches 5xx: a SendGrid-side failure, worth retrying.
	ErrServer = errors.New("sendgrid: SendGrid server error")
)

// APIErrorItem is one entry of the "errors" array in a SendGrid error body.
type APIErrorItem struct {
	// Message says what went wrong.
	Message string `json:"message"`
	// Field is the offending request field, when SendGrid names one.
	Field string `json:"field,omitempty"`
	// Help is SendGrid's pointer to its documentation, possibly empty.
	Help string `json:"help,omitempty"`
}

// APIError is SendGrid answering a request with a non-2xx status.
//
// Match it with errors.As, or with a category sentinel such as
// errors.Is(err, ErrAuth). It never contains the API key.
type APIError struct {
	// Status is the HTTP status code.
	Status int
	// Errors is the parsed "errors" array, empty when the body was not SendGrid's JSON.
	Errors []APIErrorItem
	// Body is the start of the raw response body (at most 500 characters).
	Body string
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("sendgrid: SendGrid rejected the email with HTTP %d: %s", e.Status, e.Message())
}

// Message is a one-line description: the messages SendGrid sent, or the start
// of the raw body, or the HTTP status text.
func (e *APIError) Message() string {
	if len(e.Errors) == 0 {
		if body := strings.TrimSpace(e.Body); body != "" {
			return body
		}

		return http.StatusText(e.Status)
	}

	parts := make([]string, len(e.Errors))
	for i, item := range e.Errors {
		parts[i] = item.Message
		if item.Field != "" {
			parts[i] += " (" + item.Field + ")"
		}
	}

	return strings.Join(parts, "; ")
}

// Permanent reports whether sending the same request again cannot succeed: a
// 4xx status other than 408, 409 and 429. Laravel Go's queue stops retrying a
// queued email when it is true.
func (e *APIError) Permanent() bool {
	if e.Status < 400 || e.Status >= 500 {
		return false
	}

	switch e.Status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests:
		return false
	}

	return true
}

// Is supports errors.Is against the category sentinels.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ErrBadRequest:
		return e.Status == http.StatusBadRequest || e.Status == http.StatusRequestEntityTooLarge ||
			e.Status == http.StatusUnprocessableEntity
	case ErrRateLimited:
		return e.Status == http.StatusTooManyRequests
	case ErrServer:
		return e.Status >= 500
	}

	return false
}
