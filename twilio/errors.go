package twilio

import (
	"errors"
	"fmt"
)

// sentinel is the type of the package's local (pre-request) errors. They are
// comparable constants and never succeed on retry, so Permanent reports true.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// Local errors, raised before Twilio is called. Test for them with errors.Is.
// All of them are permanent: sending the same input again cannot succeed.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "twilio: invalid configuration"
	// ErrMissingCredentials means the Account SID, or both an auth token and an API key pair, are missing.
	ErrMissingCredentials sentinel = "twilio: set the account SID and either an auth token or an API key SID and secret"
	// ErrMissingRecipient means the message has no recipient number and no debug number is configured.
	ErrMissingRecipient sentinel = "twilio: no recipient number"
	// ErrMissingFrom means neither the message, the Config nor a Messaging Service SID provides a sender.
	ErrMissingFrom sentinel = "twilio: no sender: set From, a Messaging Service SID or Config.From"
	// ErrEmptyMessage means a text message has no body, media URL or content SID.
	ErrEmptyMessage sentinel = "twilio: the message needs a body, a media URL or a content SID"
	// ErrMessageTooLong means the body exceeds MaxBodyChars.
	ErrMessageTooLong sentinel = "twilio: the message body is too long"
	// ErrMissingTwiML means a call has no TwiML URL, inline TwiML or application SID.
	ErrMissingTwiML sentinel = "twilio: the call needs a TwiML URL, inline TwiML or an application SID"
	// ErrTwiMLTooLong means inline TwiML exceeds MaxTwiMLChars.
	ErrTwiMLTooLong sentinel = "twilio: the inline TwiML is too long"
	// ErrInvalidSignature means a webhook signature did not match.
	ErrInvalidSignature sentinel = "twilio: invalid webhook signature"
)

// Category sentinels for APIError, for use with errors.Is. Each matches a
// group of Twilio errors; match one exact Twilio code with
// errors.Is(err, &APIError{Code: 21211}).
var (
	// ErrAuth matches HTTP 401 and code 20003: wrong account SID, auth token or API key.
	ErrAuth = errors.New("twilio: authentication failed")
	// ErrRateLimited matches HTTP 429 and code 20429: too many requests.
	ErrRateLimited = errors.New("twilio: rate limited")
	// ErrInvalidNumber matches codes 21211, 21214, 21217, 21401 and 21614: the recipient is not a valid (mobile) number.
	ErrInvalidNumber = errors.New("twilio: invalid recipient number")
	// ErrUnverifiedNumber matches code 21608: a trial account may only send to verified numbers.
	ErrUnverifiedNumber = errors.New("twilio: recipient number is not verified for this account")
	// ErrRegionDisabled matches code 21408: the account may not send to that region.
	ErrRegionDisabled = errors.New("twilio: sending to this region is not enabled")
	// ErrOptedOut matches code 21610: the recipient replied STOP.
	ErrOptedOut = errors.New("twilio: recipient opted out")
)

// Twilio error codes the package knows by name. See https://www.twilio.com/docs/api/errors.
const (
	// CodeAuth is "Authenticate" (20003).
	CodeAuth = 20003
	// CodeTooManyRequests is "Too many requests" (20429).
	CodeTooManyRequests = 20429
	// CodeInvalidTo is "Invalid 'To' Phone Number" (21211).
	CodeInvalidTo = 21211
	// CodeInvalidToCall is "'To' number is not a valid phone number" (21214).
	CodeInvalidToCall = 21214
	// CodeNotReachable is "'To' phone number cannot be reached" (21217).
	CodeNotReachable = 21217
	// CodeRegionDisabled is "Permission to send an SMS has not been enabled for the region" (21408).
	CodeRegionDisabled = 21408
	// CodeInvalidFrom is "Invalid 'From' phone number" (21212).
	CodeInvalidFrom = 21212
	// CodeUnverifiedTo is "The number is unverified" for trial accounts (21608).
	CodeUnverifiedTo = 21608
	// CodeUnsubscribed is "Message cannot be sent to the 'To' number because the recipient replied STOP" (21610).
	CodeUnsubscribed = 21610
	// CodeNotMobile is "'To' number is not a valid mobile number" (21614).
	CodeNotMobile = 21614
)

// APIError is Twilio refusing a request. It carries the fields of Twilio's
// error JSON: code, message, more_info and status.
//
// Match it with errors.As, with a category sentinel (errors.Is(err, ErrAuth)),
// or with a specific code: errors.Is(err, &APIError{Code: 21211}).
type APIError struct {
	// Code is Twilio's error code, or the HTTP status when the body carried none.
	Code int
	// Message is Twilio's message, or a generic text when the body carried none.
	Message string
	// MoreInfo is the documentation link Twilio sent for the code, possibly empty.
	MoreInfo string
	// Status is the HTTP status of the response.
	Status int
}

// Error implements error.
func (e *APIError) Error() string {
	text := fmt.Sprintf("twilio: API error [%d]: %s", e.Code, e.Message)
	if e.Status != 0 && e.Status != e.Code {
		text += fmt.Sprintf(" (HTTP %d)", e.Status)
	}

	return text
}

// Permanent reports whether retrying the same request can never succeed.
// That is every client error (HTTP 4xx) except 408 and 429, which are
// transient, and a 2xx answer that could not be read: the message was most
// likely created, so a retry would send it twice. Server errors (5xx) and
// rate limits are transient.
func (e *APIError) Permanent() bool {
	if e.Code == CodeTooManyRequests {
		return false
	}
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

// IsAuth reports HTTP 401 or code 20003.
func (e *APIError) IsAuth() bool { return e.Status == 401 || e.Code == CodeAuth }

// IsRateLimit reports HTTP 429 or code 20429.
func (e *APIError) IsRateLimit() bool { return e.Status == 429 || e.Code == CodeTooManyRequests }

// Is supports errors.Is against category sentinels and against *APIError
// targets (matching Code).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuth:
		return e.IsAuth()
	case ErrRateLimited:
		return e.IsRateLimit()
	case ErrInvalidNumber:
		switch e.Code {
		case CodeInvalidTo, CodeInvalidToCall, CodeNotReachable, 21401, CodeNotMobile:
			return true
		}

		return false
	case ErrUnverifiedNumber:
		return e.Code == CodeUnverifiedTo
	case ErrRegionDisabled:
		return e.Code == CodeRegionDisabled
	case ErrOptedOut:
		return e.Code == CodeUnsubscribed
	}

	var other *APIError
	if errors.As(target, &other) && other != nil && other.Code != 0 {
		return other.Code == e.Code
	}

	return false
}
