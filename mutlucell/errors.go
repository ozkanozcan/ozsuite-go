package mutlucell

import (
	"errors"
	"fmt"
)

// sentinel is the type of the package's local errors. They are comparable
// constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before Mutlucell is called, except ErrUnexpectedResponse.
// Test for them with errors.Is. All of them are permanent: sending the same
// input again cannot succeed. ErrUnexpectedResponse is permanent too, because
// the request was accepted and a retry could send the message twice.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "mutlucell: invalid configuration"
	// ErrMissingCredentials means the username or password is empty.
	ErrMissingCredentials sentinel = "mutlucell: username and password are required"
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient sentinel = "mutlucell: no recipient number"
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage sentinel = "mutlucell: the message needs text"
	// ErrNothingToSend means a send or blacklist call was given no numbers or messages.
	ErrNothingToSend sentinel = "mutlucell: there is nothing to send: the recipient or message list is empty"
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone sentinel = "mutlucell: invalid Turkish mobile number"
	// ErrInvalidCharset means a charset is none of turkish, default and unicode.
	ErrInvalidCharset sentinel = "mutlucell: unknown charset, use turkish, default or unicode"
	// ErrInvalidOriginator means an originator is longer than 11 characters or not ASCII.
	ErrInvalidOriginator sentinel = "mutlucell: an originator is at most 11 characters and contains no Turkish or other non-ASCII characters"
	// ErrPayloadTooLarge means the XML request would exceed the documented 8 MB limit.
	ErrPayloadTooLarge sentinel = "mutlucell: the XML request would be larger than the documented 8 MB limit"
	// ErrUnexpectedResponse means Mutlucell answered successfully but in a
	// shape this module cannot read. The error text carries the start of the answer.
	ErrUnexpectedResponse sentinel = "mutlucell: Mutlucell sent an answer this module cannot read"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of Mutlucell response codes; match one exact code by comparing against
// &APIError{Code: CodeAuth} instead.
var (
	// ErrAuth matches codes 23, 30 and 34: wrong credentials, an inactive account or no API access.
	ErrAuth = errors.New("mutlucell: authentication failed")
	// ErrOriginatorNotOwned matches code 21: the account does not own the originator.
	ErrOriginatorNotOwned = errors.New("mutlucell: originator not owned by the account")
	// ErrInsufficientCredit matches code 22: the credit is not enough.
	ErrInsufficientCredit = errors.New("mutlucell: insufficient credit")
	// ErrInvalidRequest matches code 20: the posted XML is missing or malformed.
	ErrInvalidRequest = errors.New("mutlucell: invalid request")
	// ErrUnavailable matches codes 24 and 25: another operation is active or the SMSC is stopped. Retry shortly.
	ErrUnavailable = errors.New("mutlucell: temporarily unavailable")
)

// Endpoint identifies which Mutlucell endpoint produced a response.
type Endpoint string

// The endpoints the client talks to. All are POST requests with an XML body
// under /smsgw-ws/.
const (
	// EndpointSend is /smsgw-ws/sndblkex.
	EndpointSend Endpoint = "send"
	// EndpointCancel is /smsgw-ws/cnclblkex.
	EndpointCancel Endpoint = "cancel"
	// EndpointBalance is /smsgw-ws/gtcrdtex.
	EndpointBalance Endpoint = "balance"
	// EndpointOriginators is /smsgw-ws/gtorgex.
	EndpointOriginators Endpoint = "originators"
	// EndpointReport is /smsgw-ws/gtblkrprtex.
	EndpointReport Endpoint = "report"
	// EndpointBlacklist is /smsgw-ws/gtblklst.
	EndpointBlacklist Endpoint = "blacklist"
	// EndpointBlacklistAdd is /smsgw-ws/addblklst.
	EndpointBlacklistAdd Endpoint = "blacklist-add"
	// EndpointBlacklistDelete is /smsgw-ws/dltblklst.
	EndpointBlacklistDelete Endpoint = "blacklist-delete"
)

// Mutlucell error codes. Mutlucell answers an error as a bare number instead
// of the "$..." success form.
const (
	// CodeInvalidRequest: the posted XML is missing or malformed (also returned
	// when an account without short code activation uses shortCodeKeyword).
	CodeInvalidRequest = "20"
	// CodeInvalidOriginator: the account does not own the originator.
	CodeInvalidOriginator = "21"
	// CodeInsufficientCredit: the credit is not enough.
	CodeInsufficientCredit = "22"
	// CodeAuth: the username or password is wrong.
	CodeAuth = "23"
	// CodeBusy: another operation of the account is active.
	CodeBusy = "24"
	// CodeSMSCStopped: the SMSC is stopped; try again in 1-2 minutes.
	CodeSMSCStopped = "25"
	// CodeCancelFailed: cancelling a scheduled package failed.
	CodeCancelFailed = "27"
	// CodeNotActivated: the account has not been activated.
	CodeNotActivated = "30"
	// CodeAPIClosed: the account is closed to API access.
	CodeAPIClosed = "34"
)

// APIError is Mutlucell refusing a request with an error code.
//
// Anything that is not a success answer, such as an HTML error page from a
// proxy, becomes an error whose Code is "http_<status>".
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrAuth)),
// or with a specific code: errors.Is(err, &APIError{Code: CodeAuth}).
// A target whose Endpoint is set must match the endpoint as well.
type APIError struct {
	// Endpoint is the endpoint that answered.
	Endpoint Endpoint
	// Code is Mutlucell's error code, for example "23", or "http_<status>".
	Code string
	// HTTPStatus is the HTTP status of the response, 0 when unknown.
	HTTPStatus int
}

// Error implements error. The text is the documented English message for the code.
func (e *APIError) Error() string {
	return fmt.Sprintf("mutlucell: API error [%s]: %s", e.Code, e.Message())
}

// Message returns the documented English text for the code, else a generic text.
func (e *APIError) Message() string {
	if text, ok := Describe(e.Code); ok {
		return text.EN
	}

	return "unknown Mutlucell API error"
}

// MessageTR is Message in Turkish.
func (e *APIError) MessageTR() string {
	if text, ok := Describe(e.Code); ok {
		return text.TR
	}

	return "Bilinmeyen Mutlucell API hatası"
}

// Permanent reports whether retrying the same request can never succeed:
// authentication, a foreign originator, a malformed request, a failed
// cancellation, or no credit (retrying cannot add credit). Codes 24 and 25,
// unknown codes and HTTP failures are transient.
func (e *APIError) Permanent() bool {
	switch e.Code {
	case CodeInvalidRequest, CodeInvalidOriginator, CodeInsufficientCredit, CodeAuth,
		CodeCancelFailed, CodeNotActivated, CodeAPIClosed:
		return true
	}

	return false
}

// IsAuth reports codes 23, 30 and 34.
func (e *APIError) IsAuth() bool {
	return e.Code == CodeAuth || e.Code == CodeNotActivated || e.Code == CodeAPIClosed
}

// IsInvalidOriginator reports code 21.
func (e *APIError) IsInvalidOriginator() bool { return e.Code == CodeInvalidOriginator }

// IsInsufficientCredit reports code 22.
func (e *APIError) IsInsufficientCredit() bool { return e.Code == CodeInsufficientCredit }

// IsRetryable reports codes 24 and 25: retry shortly.
func (e *APIError) IsRetryable() bool { return e.Code == CodeBusy || e.Code == CodeSMSCStopped }

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code, and Endpoint when the target sets it).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.IsAuth()
	case ErrOriginatorNotOwned:
		return e.IsInvalidOriginator()
	case ErrInsufficientCredit:
		return e.IsInsufficientCredit()
	case ErrInvalidRequest:
		return e.Code == CodeInvalidRequest
	case ErrUnavailable:
		return e.IsRetryable()
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != "" {
		return other.Code == e.Code && (other.Endpoint == "" || other.Endpoint == e.Endpoint)
	}

	return false
}
