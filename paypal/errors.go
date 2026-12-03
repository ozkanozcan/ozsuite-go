package paypal

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors for errors.Is.
var (
	// ErrConfig wraps every configuration error: missing credentials or an unsupported currency.
	ErrConfig = errors.New("paypal: invalid configuration")
	// ErrInvalidArgument wraps errors found before any request is sent, such as a bad amount.
	ErrInvalidArgument = errors.New("paypal: invalid argument")
	// ErrDecode means PayPal answered with a body that could not be decoded.
	ErrDecode = errors.New("paypal: invalid response")

	// ErrUnauthorized matches an APIError with status 401.
	ErrUnauthorized = errors.New("paypal: unauthorized")
	// ErrNotFound matches an APIError with status 404.
	ErrNotFound = errors.New("paypal: not found")
	// ErrUnprocessable matches an APIError with status 422.
	ErrUnprocessable = errors.New("paypal: unprocessable entity")
	// ErrRateLimited matches an APIError with status 429.
	ErrRateLimited = errors.New("paypal: rate limited")
)

func configErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrConfig, fmt.Sprintf(format, args...))
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf(format, args...))
}

func decodeErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrDecode, fmt.Sprintf(format, args...))
}

// APIError is PayPal refusing a request, the counterpart of the PHP PayPalApiException.
type APIError struct {
	// Status is the HTTP status code.
	Status int
	// Name is PayPal's error name, such as UNPROCESSABLE_ENTITY, or HTTP_<status> when there is none.
	Name string
	// Message is PayPal's message.
	Message string
	// DebugID is the id PayPal support asks for (body debug_id, else the PayPal-Debug-Id header).
	DebugID string
	// Raw is the decoded response body (an Object), or the body text when it was not JSON.
	Raw any
}

// Error implements error.
func (e *APIError) Error() string {
	text := fmt.Sprintf("PayPal API error [%d] %s: %s", e.Status, e.Name, e.Message)
	if e.DebugID != "" {
		text += " (debug_id " + e.DebugID + ")"
	}

	return text
}

// Is lets errors.Is match the category sentinels (ErrNotFound, ErrUnprocessable ...)
// and another *APIError by status.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == 401
	case ErrNotFound:
		return e.Status == 404
	case ErrUnprocessable:
		return e.Status == 422
	case ErrRateLimited:
		return e.Status == 429
	}
	if other, ok := target.(*APIError); ok {
		return other.Status == e.Status && (other.Name == "" || other.Name == e.Name)
	}

	return false
}

// Details returns PayPal's details array.
func (e *APIError) Details() []Object {
	raw, _ := e.Raw.(map[string]any)
	list, _ := raw["details"].([]any)
	out := make([]Object, 0, len(list))
	for _, item := range list {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}

	return out
}

// Issue returns the issue code of the first detail, such as INSTRUMENT_DECLINED.
func (e *APIError) Issue() string {
	details := e.Details()
	if len(details) == 0 {
		return ""
	}
	issue, _ := details[0]["issue"].(string)

	return issue
}

// InformationLink returns the documentation link PayPal attaches to the error, if any.
func (e *APIError) InformationLink() string {
	raw, _ := e.Raw.(map[string]any)
	if link, ok := raw["information_link"].(string); ok {
		return link
	}
	links, _ := raw["links"].([]any)
	for _, item := range links {
		link, _ := item.(map[string]any)
		if link["rel"] == "information_link" {
			href, _ := link["href"].(string)

			return href
		}
	}

	return ""
}

func newAPIError(status int, body []byte, headerDebugID string) *APIError {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		raw = string(body)
	}
	obj, _ := raw.(map[string]any)
	text := func(key string) string {
		s, _ := obj[key].(string)

		return s
	}

	name := text("name")
	if name == "" {
		name = text("error")
	}
	if name == "" {
		name = fmt.Sprintf("HTTP_%d", status)
	}
	message := text("message")
	if message == "" {
		message = text("error_description")
	}
	if message == "" {
		if s, ok := raw.(string); ok {
			message = strings.TrimSpace(s)
		}
	}
	if message == "" {
		message = "PayPal returned an error without a message"
	}
	debugID := text("debug_id")
	if debugID == "" {
		debugID = headerDebugID
	}

	return &APIError{Status: status, Name: name, Message: message, DebugID: debugID, Raw: raw}
}

// TransportErrorKind says how a request failed before PayPal answered.
type TransportErrorKind int

const (
	// TransportOther is any other failure.
	TransportOther TransportErrorKind = iota
	// TransportConnect means the connection could not be made, so nothing was sent.
	TransportConnect
	// TransportTimeout means the request timed out after it may have been sent.
	TransportTimeout
)

// TransportError is a request that failed before PayPal answered.
type TransportError struct {
	Kind TransportErrorKind
	Err  error
}

// Error implements error.
func (e *TransportError) Error() string { return "PayPal request failed: " + e.Err.Error() }

// Unwrap returns the underlying error.
func (e *TransportError) Unwrap() error { return e.Err }
