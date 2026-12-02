package netgsm

import (
	"errors"
	"fmt"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before NetGSM is called. Test for them with errors.Is.
// All of them are permanent: sending the same input again cannot succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "netgsm: invalid configuration"
	// ErrMissingCredentials means the usercode or password is empty.
	ErrMissingCredentials sentinel = "netgsm: usercode and password are required"
	// ErrMissingHeader means neither the message nor the Config has a sender name (msgheader).
	ErrMissingHeader sentinel = "netgsm: no message header (sender name): set Config.Header or Options.Header"
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient sentinel = "netgsm: no recipient number"
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage sentinel = "netgsm: the message needs text"
	// ErrMessageTooLong means the text exceeds MaxTextChars.
	ErrMessageTooLong sentinel = "netgsm: the message text is too long"
	// ErrNothingToSend means a bulk send was given no messages or numbers.
	ErrNothingToSend sentinel = "netgsm: there is nothing to send"
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone sentinel = "netgsm: invalid Turkish mobile number"
	// ErrInvalidEncoding means an encoding is neither TR nor DEFAULT.
	ErrInvalidEncoding sentinel = "netgsm: unknown encoding, use TR or DEFAULT"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of NetGSM response codes; match one exact code by comparing against
// &APIError{Code: CodeAuth} instead.
var (
	// ErrAuth matches code 30: wrong usercode or password, no API access, or an unauthorized IP.
	ErrAuth = errors.New("netgsm: authentication failed")
	// ErrInvalidHeader matches codes 40 and 41 on send and OTP: the sender name is not defined or not valid.
	ErrInvalidHeader = errors.New("netgsm: invalid message header")
	// ErrInvalidMessage matches code 20: the text has a problem or is too long.
	ErrInvalidMessage = errors.New("netgsm: invalid message text")
	// ErrInvalidNumber matches codes 50, 51 and 52 on the OTP endpoint: the recipient was rejected.
	ErrInvalidNumber = errors.New("netgsm: invalid recipient number")
	// ErrInvalidParameter matches code 70: a parameter is wrong or a required field is missing.
	ErrInvalidParameter = errors.New("netgsm: invalid request parameters")
	// ErrRateLimited matches codes 80 and 85 on send: a sending limit was hit.
	ErrRateLimited = errors.New("netgsm: sending limit exceeded")
	// ErrSystem matches codes 100, 101 and 5000: a NetGSM-side failure, worth retrying.
	ErrSystem = errors.New("netgsm: NetGSM system error")
)

// Endpoint identifies which NetGSM endpoint produced a response code. The
// same code can mean different things on different endpoints (50 and 60).
type Endpoint string

// The endpoints the client talks to.
const (
	// EndpointSend is POST /sms/rest/v2/send.
	EndpointSend Endpoint = "send"
	// EndpointOTP is POST /sms/rest/v2/otp.
	EndpointOTP Endpoint = "otp"
	// EndpointCancel is POST /sms/rest/v2/cancel.
	EndpointCancel Endpoint = "cancel"
	// EndpointBalance is POST /balance.
	EndpointBalance Endpoint = "balance"
)

// NetGSM response codes. Codes 00, 01 and 02 are successes and never appear in
// an APIError; the others are the documented error codes.
const (
	// CodeOK is success.
	CodeOK = "00"
	// CodeStartDateCorrected is accepted: the start date was invalid and the system date was used.
	CodeStartDateCorrected = "01"
	// CodeStopDateCorrected is accepted: the stop date was invalid and a system date was used.
	CodeStopDateCorrected = "02"
	// CodeInvalidMessage: the text has a problem or exceeds the maximum length (send, OTP).
	CodeInvalidMessage = "20"
	// CodeAuth: wrong usercode or password, no API access, or an unauthorized IP.
	CodeAuth = "30"
	// CodeHeaderNotDefined: the sender name is not defined for the account (send, OTP).
	CodeHeaderNotDefined = "40"
	// CodeHeaderInvalid: the sender name is not valid (OTP).
	CodeHeaderInvalid = "41"
	// CodeIYSNotAvailable: IYS-controlled sending is unavailable for the account (send); a rejected recipient on OTP.
	CodeIYSNotAvailable = "50"
	// CodeIYSBrandNotFound: no IYS brand information found (send); a rejected recipient on OTP.
	CodeIYSBrandNotFound = "51"
	// CodeRecipientRejected: the recipient was rejected (OTP).
	CodeRecipientRejected = "52"
	// CodeNotFound: no OTP credit (OTP), job id not found (cancel), or no records (balance).
	CodeNotFound = "60"
	// CodeInvalidRequest: a parameter is wrong or a required field is missing.
	CodeInvalidRequest = "70"
	// CodeRateLimit: the sending limit was exceeded (send).
	CodeRateLimit = "80"
	// CodeDuplicateLimit: more than 20 jobs for the same number within a minute (send).
	CodeDuplicateLimit = "85"
	// CodeSystemError is a NetGSM system error.
	CodeSystemError = "100"
	// CodeSystemError2 is a NetGSM system error.
	CodeSystemError2 = "101"
	// CodeUndefined is an undefined NetGSM error. The client also uses it when a response carries no code.
	CodeUndefined = "5000"
)

// APIError is NetGSM refusing a request with a response code.
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrAuth)),
// or with a specific code: errors.Is(err, &APIError{Code: CodeAuth}).
// A target whose Endpoint is set must match the endpoint as well.
type APIError struct {
	// Endpoint is the endpoint that answered.
	Endpoint Endpoint
	// Code is NetGSM's response code, for example "30".
	Code string
	// Description is the text NetGSM sent with the code, possibly empty.
	Description string
	// HTTPStatus is the HTTP status of the response, 0 when unknown.
	HTTPStatus int
}

// Error implements error. The text is the documented English message for the
// code, else NetGSM's own description.
func (e *APIError) Error() string {
	return fmt.Sprintf("netgsm: API error [%s]: %s", e.Code, e.Message())
}

// Message returns the documented English text for the code on this endpoint,
// else NetGSM's description, else a generic text.
func (e *APIError) Message() string {
	if text, ok := Describe(e.Endpoint, e.Code); ok {
		return text.EN
	}
	if e.Description != "" {
		return e.Description
	}

	return "unknown NetGSM API error"
}

// MessageTR is Message in Turkish.
func (e *APIError) MessageTR() string {
	if text, ok := Describe(e.Endpoint, e.Code); ok {
		return text.TR
	}
	if e.Description != "" {
		return e.Description
	}

	return "Bilinmeyen NetGSM API hatası"
}

// Permanent reports whether retrying the same request can never succeed:
// authentication, invalid text, header, number or parameters, a missing job id
// or credit. Rate limits, NetGSM system errors and unknown codes are transient.
func (e *APIError) Permanent() bool {
	switch e.Code {
	case CodeInvalidMessage, CodeAuth, CodeHeaderNotDefined, CodeHeaderInvalid,
		CodeIYSNotAvailable, CodeIYSBrandNotFound, CodeRecipientRejected,
		CodeNotFound, CodeInvalidRequest:
		return true
	}

	return false
}

// IsAuth reports code 30.
func (e *APIError) IsAuth() bool { return e.Code == CodeAuth }

// IsInvalidHeader reports codes 40 and 41 on the send and OTP endpoints.
func (e *APIError) IsInvalidHeader() bool {
	return (e.Code == CodeHeaderNotDefined || e.Code == CodeHeaderInvalid) &&
		(e.Endpoint == EndpointSend || e.Endpoint == EndpointOTP)
}

// IsRateLimit reports codes 80 and 85 on the send endpoint.
func (e *APIError) IsRateLimit() bool {
	return e.Endpoint == EndpointSend && (e.Code == CodeRateLimit || e.Code == CodeDuplicateLimit)
}

// IsParameterError reports code 70.
func (e *APIError) IsParameterError() bool { return e.Code == CodeInvalidRequest }

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code, and Endpoint when the target sets it).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.IsAuth()
	case ErrInvalidHeader:
		return e.IsInvalidHeader()
	case ErrInvalidMessage:
		return e.Code == CodeInvalidMessage
	case ErrInvalidNumber:
		return e.Endpoint == EndpointOTP &&
			(e.Code == CodeIYSNotAvailable || e.Code == CodeIYSBrandNotFound || e.Code == CodeRecipientRejected)
	case ErrInvalidParameter:
		return e.IsParameterError()
	case ErrRateLimited:
		return e.IsRateLimit()
	case ErrSystem:
		return e.Code == CodeSystemError || e.Code == CodeSystemError2 || e.Code == CodeUndefined
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != "" {
		return other.Code == e.Code && (other.Endpoint == "" || other.Endpoint == e.Endpoint)
	}

	return false
}
