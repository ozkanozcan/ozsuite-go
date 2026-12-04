package openai

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Local errors, for errors.Is.
var (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = errors.New("openai: invalid configuration")
	// ErrMissingAPIKey means no API key is configured (ApiKeyIsMissing in PHP).
	ErrMissingAPIKey = errors.New("the OpenAI API Key is missing, set OPENAI_API_KEY")
	// ErrNoFakeResponse means the fake ran out of queued responses.
	ErrNoFakeResponse = errors.New("openai: no fake response left")
	// ErrFakeShape means the next fake response has the wrong shape for the call.
	ErrFakeShape = errors.New("openai: fake response has the wrong shape")
)

// Category sentinels matching groups of HTTP statuses, for errors.Is.
var (
	// ErrUnauthorized matches status 401.
	ErrUnauthorized = &APIError{Status: http.StatusUnauthorized}
	// ErrNotFound matches status 404.
	ErrNotFound = &APIError{Status: http.StatusNotFound}
	// ErrRateLimited matches status 429.
	ErrRateLimited = &APIError{Status: http.StatusTooManyRequests}
)

// APIError is OpenAI refusing a request. Use errors.Is(err, &APIError{Status: 429})
// or the category sentinels to test the status, and errors.As to read the fields.
type APIError struct {
	// Status is the HTTP status.
	Status int
	// Message is the human readable message.
	Message string
	// Type is the error type, such as invalid_request_error.
	Type string
	// Code is the error code, such as invalid_api_key.
	Code string
	// Param is the offending request parameter, when OpenAI names one.
	Param string
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("OpenAI API error [%d]: %s", e.Status, e.Message)
}

// Is matches an *APIError target with the same status and, when the target
// sets it, the same code.
func (e *APIError) Is(target error) bool {
	t, ok := target.(*APIError)
	if !ok {
		return false
	}

	return t.Status == e.Status && (t.Code == "" || t.Code == e.Code)
}

// newAPIError builds an error from a response body, using the error object when there is one.
func newAPIError(status int, body []byte) *APIError {
	var envelope struct {
		Error *struct {
			Message any `json:"message"`
			Type    any `json:"type"`
			Param   any `json:"param"`
			Code    any `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &envelope) == nil && envelope.Error != nil {
		text := func(v any) string {
			switch v := v.(type) {
			case string:
				return v
			case float64:
				return fmt.Sprint(v)
			}

			return ""
		}
		msg := text(envelope.Error.Message)
		if msg == "" {
			msg = fmt.Sprintf("HTTP status %d", status)
		}

		return &APIError{Status: status, Message: msg, Type: text(envelope.Error.Type), Code: text(envelope.Error.Code), Param: text(envelope.Error.Param)}
	}

	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = fmt.Sprintf("HTTP status %d", status)
	}
	if len(msg) > 500 {
		msg = msg[:500]
	}

	return &APIError{Status: status, Message: msg}
}
