package fcm

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before FCM is called. Test for them with errors.Is.
// All of them are permanent: sending the same input again cannot succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "fcm: invalid configuration"
	// ErrMissingCredentials means no service account key is configured.
	ErrMissingCredentials sentinel = "fcm: set a service account key file or its JSON"
	// ErrInvalidCredentials means the service account key cannot be read or used to sign.
	ErrInvalidCredentials sentinel = "fcm: invalid service account key"
	// ErrMissingTarget means the message has no token, topic or condition.
	ErrMissingTarget sentinel = "fcm: the message needs a token, topic or condition"
	// ErrEmptyMessage means the message has no notification, data or custom payload.
	ErrEmptyMessage sentinel = "fcm: the message needs a notification, data or a custom payload"
)

// ErrorCode is an `errorCode` of the FCM HTTP v1 API (google.firebase.fcm.v1.ErrorCode).
type ErrorCode string

// The error codes of the FCM HTTP v1 API.
const (
	// CodeUnspecified is UNSPECIFIED_ERROR: no more information is available.
	CodeUnspecified ErrorCode = "UNSPECIFIED_ERROR"
	// CodeInvalidArgument is INVALID_ARGUMENT (HTTP 400): the request parameters were invalid.
	CodeInvalidArgument ErrorCode = "INVALID_ARGUMENT"
	// CodeUnregistered is UNREGISTERED (HTTP 404): the app instance is no longer registered, so the token is dead.
	CodeUnregistered ErrorCode = "UNREGISTERED"
	// CodeSenderIDMismatch is SENDER_ID_MISMATCH (HTTP 403): the token belongs to another sender.
	CodeSenderIDMismatch ErrorCode = "SENDER_ID_MISMATCH"
	// CodeQuotaExceeded is QUOTA_EXCEEDED (HTTP 429): a sending limit was exceeded.
	CodeQuotaExceeded ErrorCode = "QUOTA_EXCEEDED"
	// CodeUnavailable is UNAVAILABLE (HTTP 503): the server is overloaded.
	CodeUnavailable ErrorCode = "UNAVAILABLE"
	// CodeInternal is INTERNAL (HTTP 500): an unknown internal error.
	CodeInternal ErrorCode = "INTERNAL"
	// CodeThirdPartyAuthError is THIRD_PARTY_AUTH_ERROR (HTTP 401): the APNs certificate or web push key is invalid.
	CodeThirdPartyAuthError ErrorCode = "THIRD_PARTY_AUTH_ERROR"
	// CodeThirdPartyPermissionDenied is THIRD_PARTY_PERMISSION_DENIED (HTTP 403): the push service denied the sender.
	CodeThirdPartyPermissionDenied ErrorCode = "THIRD_PARTY_PERMISSION_DENIED"
)

// Category sentinels for APIError, for use with errors.Is. Each matches the
// FCM error code of the same name.
var (
	// ErrUnregistered matches UNREGISTERED: the token is dead, delete it.
	ErrUnregistered = errors.New("fcm: the registration token is no longer valid")
	// ErrInvalidArgument matches INVALID_ARGUMENT.
	ErrInvalidArgument = errors.New("fcm: invalid argument")
	// ErrQuotaExceeded matches QUOTA_EXCEEDED.
	ErrQuotaExceeded = errors.New("fcm: quota exceeded")
	// ErrUnavailable matches UNAVAILABLE.
	ErrUnavailable = errors.New("fcm: service unavailable")
	// ErrInternal matches INTERNAL.
	ErrInternal = errors.New("fcm: internal error")
	// ErrSenderIDMismatch matches SENDER_ID_MISMATCH.
	ErrSenderIDMismatch = errors.New("fcm: sender id mismatch")
	// ErrThirdPartyAuth matches THIRD_PARTY_AUTH_ERROR.
	ErrThirdPartyAuth = errors.New("fcm: third party authentication error")
	// ErrThirdPartyPermissionDenied matches THIRD_PARTY_PERMISSION_DENIED.
	ErrThirdPartyPermissionDenied = errors.New("fcm: third party permission denied")
)

var categories = map[ErrorCode]error{
	CodeUnregistered:               ErrUnregistered,
	CodeInvalidArgument:            ErrInvalidArgument,
	CodeQuotaExceeded:              ErrQuotaExceeded,
	CodeUnavailable:                ErrUnavailable,
	CodeInternal:                   ErrInternal,
	CodeSenderIDMismatch:           ErrSenderIDMismatch,
	CodeThirdPartyAuthError:        ErrThirdPartyAuth,
	CodeThirdPartyPermissionDenied: ErrThirdPartyPermissionDenied,
}

// APIError is FCM refusing a request. It carries the fields of the Google API
// error JSON: the FCM error code, message, canonical status and the request
// fields a BadRequest detail blamed.
//
// Match it with errors.As, with a category sentinel (errors.Is(err,
// ErrUnregistered)), or with a code: errors.Is(err, &APIError{Code: CodeUnregistered}).
type APIError struct {
	// Status is the HTTP status of the response.
	Status int
	// Code is the FCM error code, or CodeUnspecified when the answer named none.
	Code ErrorCode
	// Message is Google's message, or the start of the body when it was not JSON.
	Message string
	// GoogleStatus is the canonical status, such as NOT_FOUND. It may be empty.
	GoogleStatus string
	// Fields lists the request fields a google.rpc.BadRequest detail blamed,
	// such as message.token.
	Fields []string
	// RetryAfter is the delay of the Retry-After header, zero when absent.
	RetryAfter time.Duration
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("fcm: API error [%d %s]: %s", e.Status, e.Code, e.Message)
}

// Permanent reports whether retrying the same request can never succeed.
// That is every client error (HTTP 4xx) except 408 and 429, which are
// transient, and a 2xx answer that could not be read: the message was most
// likely accepted, so a retry would send it twice. Server errors (5xx) and
// quota errors are transient.
func (e *APIError) Permanent() bool {
	switch {
	case e.Status >= 200 && e.Status < 300:
		return true
	case e.Status == 408 || e.Status == 429:
		return false
	case e.Status >= 400 && e.Status < 500:
		return true
	}

	return false
}

// IsInvalidToken reports that the token is unusable and safe to delete: FCM
// answered UNREGISTERED, or INVALID_ARGUMENT blaming message.token. A payload
// problem is INVALID_ARGUMENT too, but does not blame the token.
func (e *APIError) IsInvalidToken() bool {
	return e.Code == CodeUnregistered || (e.Code == CodeInvalidArgument && slices.Contains(e.Fields, "message.token"))
}

// Retryable reports UNAVAILABLE, INTERNAL and QUOTA_EXCEEDED: sending the same message again later may succeed.
func (e *APIError) Retryable() bool {
	return e.Code == CodeUnavailable || e.Code == CodeInternal || e.Code == CodeQuotaExceeded
}

// Is supports errors.Is against the category sentinels and against *APIError
// targets (matching Code).
func (e *APIError) Is(target error) bool {
	for code, category := range categories {
		if target == category {
			return e.Code == code
		}
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != "" {
		return other.Code == e.Code
	}

	return false
}

// AuthError is Google's OAuth2 token endpoint refusing the service account
// assertion, for example with invalid_grant.
type AuthError struct {
	// Status is the HTTP status of the response.
	Status int
	// Code is the OAuth2 error, such as invalid_grant. It may be empty.
	Code string
	// Description is the error_description Google sent. It may be empty.
	Description string
}

// Error implements error.
func (e *AuthError) Error() string {
	text := fmt.Sprintf("fcm: authentication failed (HTTP %d)", e.Status)
	if e.Code != "" {
		text += ": " + e.Code
	}
	if e.Description != "" {
		text += ": " + e.Description
	}

	return text
}

// Permanent reports whether retrying can never succeed: a 4xx answer other
// than 408 and 429 means the key is wrong.
func (e *AuthError) Permanent() bool {
	return e.Status >= 400 && e.Status < 500 && e.Status != 408 && e.Status != 429
}
