package iletimerkezi

import (
	"errors"
	"fmt"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before İleti Merkezi is called. Test for them with
// errors.Is. All of them are permanent: sending the same input again cannot succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "iletimerkezi: invalid configuration"
	// ErrMissingCredentials means the key or the hash is empty.
	ErrMissingCredentials sentinel = "iletimerkezi: key and hash are required"
	// ErrMissingSender means neither the message nor the Config has a sender.
	ErrMissingSender sentinel = "iletimerkezi: no sender: set Config.Sender or Options.Sender"
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient sentinel = "iletimerkezi: no recipient number"
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage sentinel = "iletimerkezi: the message needs text"
	// ErrNothingToSend means a bulk send was given no messages or numbers.
	ErrNothingToSend sentinel = "iletimerkezi: there is nothing to send"
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone sentinel = "iletimerkezi: invalid Turkish mobile number"
	// ErrInvalidIYSList means an İYS list is neither BIREYSEL nor TACIR.
	ErrInvalidIYSList sentinel = "iletimerkezi: unknown IYS list, use BIREYSEL or TACIR"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of status codes; match one exact code by comparing against
// &APIError{Code: CodeAuth} instead.
var (
	// ErrAuth matches code 401: wrong key or hash, or an unauthorized IP.
	ErrAuth = errors.New("iletimerkezi: authentication failed")
	// ErrInsufficientBalance matches code 402.
	ErrInsufficientBalance = errors.New("iletimerkezi: insufficient balance")
	// ErrInvalidSender matches codes 450, 459 and 460: the sender is not approved, empty or malformed.
	ErrInvalidSender = errors.New("iletimerkezi: invalid sender")
	// ErrDuplicate matches code 451: the same text went to the same recipients within ten minutes.
	ErrDuplicate = errors.New("iletimerkezi: duplicate order")
	// ErrInvalidRecipient matches codes 452 and 466: the recipients are invalid, missing or blocked.
	ErrInvalidRecipient = errors.New("iletimerkezi: invalid recipient")
	// ErrIYS matches codes 468, 469 and 470: the İYS settings are incomplete.
	ErrIYS = errors.New("iletimerkezi: IYS settings error")
	// ErrOrderNotFound matches code 455: the order is unknown or already started.
	ErrOrderNotFound = errors.New("iletimerkezi: order not found")
	// ErrInvalidRequest matches codes 400 and 422: the request or some of its values are invalid.
	ErrInvalidRequest = errors.New("iletimerkezi: invalid request")
	// ErrUnavailable matches code 503: the service is temporarily unavailable, worth retrying.
	ErrUnavailable = errors.New("iletimerkezi: service unavailable")
)

// APIError is İleti Merkezi refusing a request with a status code.
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrAuth)),
// or with a specific code: errors.Is(err, &APIError{Code: CodeAuth}).
type APIError struct {
	// Code is İleti Merkezi's status code, for example "401". When the answer
	// carries none, it is the HTTP status, or CodeUnknown.
	Code string
	// Description is the Turkish text İleti Merkezi sent with the code, possibly empty.
	Description string
	// HTTPStatus is the HTTP status of the response, 0 when unknown.
	HTTPStatus int
}

// Error implements error. The text is the documented English message for the
// code, else İleti Merkezi's own description.
func (e *APIError) Error() string {
	return fmt.Sprintf("iletimerkezi: API error [%s]: %s", e.Code, e.Message())
}

// Message returns the documented English text for the code, else İleti
// Merkezi's description, else a generic text.
func (e *APIError) Message() string {
	if text, ok := Describe(e.Code); ok {
		return text.EN
	}
	if e.Description != "" {
		return e.Description
	}

	return "unknown İleti Merkezi API error"
}

// MessageTR is Message in Turkish (İleti Merkezi's own wording).
func (e *APIError) MessageTR() string {
	if text, ok := Describe(e.Code); ok {
		return text.TR
	}
	if e.Description != "" {
		return e.Description
	}

	return "Bilinmeyen İleti Merkezi API hatası"
}

// Permanent reports whether retrying the same request can never succeed: a
// malformed or invalid request, bad credentials, sender, recipients, İYS
// settings, an unknown order, or a duplicate (the first order went through).
// Insufficient balance or quota, a send date that has not arrived, the 503
// outage, report statuses and unknown codes are transient, because topping up
// or waiting can make the same request succeed.
func (e *APIError) Permanent() bool {
	switch e.Code {
	case CodeBadRequest, CodeAuth, CodeNoSubscription, CodeNoSuchMethod, CodeValidation,
		CodeInvalidSender, CodeDuplicate, CodeInvalidRecipients, CodeOrderTooLarge, CodeEmptyMessage,
		CodeOrderNotFound, CodeInvalidDateFormat, CodeInvalidDateRange, CodeEmptySender, CodeSenderFormat,
		CodeInvalidNumber, CodeMissingDocument, CodeIYSNotSet, CodeIYSListNotSet, CodeIYSBrandNotSet,
		CodeTooManyRecipients:
		return true
	}

	return false
}

// IsAuth reports code 401.
func (e *APIError) IsAuth() bool { return e.Code == CodeAuth }

// IsInsufficientBalance reports code 402.
func (e *APIError) IsInsufficientBalance() bool { return e.Code == CodeInsufficientBalance }

// IsInvalidSender reports code 450.
func (e *APIError) IsInvalidSender() bool { return e.Code == CodeInvalidSender }

// IsDuplicate reports code 451.
func (e *APIError) IsDuplicate() bool { return e.Code == CodeDuplicate }

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.Code == CodeAuth
	case ErrInsufficientBalance:
		return e.Code == CodeInsufficientBalance
	case ErrInvalidSender:
		return e.Code == CodeInvalidSender || e.Code == CodeEmptySender || e.Code == CodeSenderFormat
	case ErrDuplicate:
		return e.Code == CodeDuplicate
	case ErrInvalidRecipient:
		return e.Code == CodeInvalidRecipients || e.Code == CodeInvalidNumber
	case ErrIYS:
		return e.Code == CodeIYSNotSet || e.Code == CodeIYSListNotSet || e.Code == CodeIYSBrandNotSet
	case ErrOrderNotFound:
		return e.Code == CodeOrderNotFound
	case ErrInvalidRequest:
		return e.Code == CodeBadRequest || e.Code == CodeValidation
	case ErrUnavailable:
		return e.Code == CodeUnavailable
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != "" {
		return other.Code == e.Code
	}

	return false
}
