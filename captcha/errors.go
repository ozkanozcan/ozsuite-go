package captcha

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// sentinel is the type of the package's permanent errors: retrying the same
// input cannot succeed. They are comparable constants, usable with errors.Is.
type sentinel string

func (e sentinel) Error() string   { return string(e) }
func (e sentinel) Permanent() bool { return true }

// transient is the type of errors that may succeed on retry.
type transient string

func (e transient) Error() string   { return string(e) }
func (e transient) Permanent() bool { return false }

// Local errors and category sentinels. Test for them with errors.Is.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "captcha: invalid configuration"
	// ErrMissingSecret means no secret key is configured, so nothing can be verified.
	ErrMissingSecret sentinel = "captcha: the secret key is required"
	// ErrInvalidDriver means the driver is not recaptcha, recaptcha_v3, turnstile or hcaptcha.
	ErrInvalidDriver sentinel = "captcha: unknown driver"
	// ErrMissingToken means the request carried no captcha token.
	ErrMissingToken sentinel = "captcha: the captcha token is missing"
	// ErrMissingScore means the provider's answer had no score although one is required (reCAPTCHA v3).
	ErrMissingScore sentinel = "captcha: the response has no score"
	// ErrRejected matches an *APIError: the provider answered success false.
	ErrRejected sentinel = "captcha: verification rejected by the provider"
	// ErrLowScore matches a *ScoreError: the reCAPTCHA v3 score is below the threshold.
	ErrLowScore sentinel = "captcha: score below the threshold"
	// ErrActionMismatch matches a *MismatchError for the action.
	ErrActionMismatch sentinel = "captcha: action mismatch"
	// ErrHostnameMismatch matches a *MismatchError for the hostname.
	ErrHostnameMismatch sentinel = "captcha: hostname mismatch"
)

// Transport level errors. They are transient: the provider or the network may
// recover.
const (
	// ErrTimeout means the provider did not answer in time.
	ErrTimeout transient = "captcha: the provider timed out"
	// ErrInvalidResponse means the provider answered with something that is not a siteverify response.
	ErrInvalidResponse transient = "captcha: unexpected response from the provider"
)

// ErrorCode is an error code from a provider's error-codes array. Codes come
// from the official documentation of reCAPTCHA, Turnstile and hCaptcha. A code
// that is not listed is kept as it was sent.
type ErrorCode string

// Documented provider error codes.
const (
	// CodeMissingInputSecret: the secret was not sent.
	CodeMissingInputSecret ErrorCode = "missing-input-secret"
	// CodeInvalidInputSecret: the secret is invalid or malformed.
	CodeInvalidInputSecret ErrorCode = "invalid-input-secret"
	// CodeMissingInputResponse: the token was not sent.
	CodeMissingInputResponse ErrorCode = "missing-input-response"
	// CodeInvalidInputResponse: the token is invalid, malformed or expired.
	CodeInvalidInputResponse ErrorCode = "invalid-input-response"
	// CodeBadRequest: the request is invalid or malformed.
	CodeBadRequest ErrorCode = "bad-request"
	// CodeTimeoutOrDuplicate: the token is too old or was already used.
	CodeTimeoutOrDuplicate ErrorCode = "timeout-or-duplicate"
	// CodeInternalError: the provider failed, retry later (Turnstile).
	CodeInternalError ErrorCode = "internal-error"
	// CodeExpiredInputResponse: the token expired (hCaptcha).
	CodeExpiredInputResponse ErrorCode = "expired-input-response"
	// CodeAlreadySeenResponse: the token was already verified (hCaptcha).
	CodeAlreadySeenResponse ErrorCode = "already-seen-response"
	// CodeMissingRemoteIP: the remote IP was not sent (hCaptcha).
	CodeMissingRemoteIP ErrorCode = "missing-remoteip"
	// CodeInvalidRemoteIP: the remote IP is not valid (hCaptcha).
	CodeInvalidRemoteIP ErrorCode = "invalid-remoteip"
	// CodeNotUsingDummyPasscode: a test site key was used without its test secret (hCaptcha).
	CodeNotUsingDummyPasscode ErrorCode = "not-using-dummy-passcode"
	// CodeSitekeySecretMismatch: the site key does not belong to the secret (hCaptcha).
	CodeSitekeySecretMismatch ErrorCode = "sitekey-secret-mismatch"
)

// String returns the code as the provider spells it.
func (c ErrorCode) String() string { return string(c) }

// IsConfigurationError reports whether the code points at the site's own setup
// (secret, site key, request shape) rather than at the visitor's token.
func (c ErrorCode) IsConfigurationError() bool {
	switch c {
	case CodeMissingInputSecret, CodeInvalidInputSecret, CodeBadRequest,
		CodeNotUsingDummyPasscode, CodeSitekeySecretMismatch:
		return true
	}

	return false
}

// APIError is the provider answering success false.
//
// Match it with errors.As, or with errors.Is(err, ErrRejected). Use
// IsVerificationFailure to tell a failed visitor from a broken setup.
type APIError struct {
	// Codes are the provider's error-codes, possibly empty.
	Codes []ErrorCode
	// HTTPStatus is the HTTP status of the response.
	HTTPStatus int
}

// Error implements error. It never contains the secret.
func (e *APIError) Error() string {
	if len(e.Codes) == 0 {
		return "captcha: verification failed: no error codes"
	}
	codes := make([]string, len(e.Codes))
	for i, code := range e.Codes {
		codes[i] = string(code)
	}

	return "captcha: verification failed: " + strings.Join(codes, ", ")
}

// Has reports whether the provider sent the code.
func (e *APIError) Has(code ErrorCode) bool { return slices.Contains(e.Codes, code) }

// IsConfigurationError reports whether any code points at the site's own setup.
func (e *APIError) IsConfigurationError() bool {
	return slices.ContainsFunc(e.Codes, ErrorCode.IsConfigurationError)
}

// Permanent reports whether retrying cannot succeed. Only the transient
// internal-error code is worth retrying; a token is single use, so a retry of a
// rejected token fails again.
func (e *APIError) Permanent() bool { return !e.Has(CodeInternalError) }

// Is matches ErrRejected.
func (e *APIError) Is(target error) bool { return target == ErrRejected }

// ScoreError is a reCAPTCHA v3 score below the threshold.
type ScoreError struct {
	// Score is the score the provider returned.
	Score float64
	// Threshold is the minimum score that was required.
	Threshold float64
}

// Error implements error.
func (e *ScoreError) Error() string {
	return fmt.Sprintf("captcha: score %g is below the threshold %g", e.Score, e.Threshold)
}

// Permanent is always true: the same token scores the same.
func (e *ScoreError) Permanent() bool { return true }

// Is matches ErrLowScore.
func (e *ScoreError) Is(target error) bool { return target == ErrLowScore }

// MismatchError is a token issued for another action or hostname than the
// expected one.
type MismatchError struct {
	// Field is "action" or "hostname".
	Field string
	// Expected is the value the site expected.
	Expected string
	// Actual is the value in the provider's answer, possibly empty.
	Actual string
}

// Error implements error.
func (e *MismatchError) Error() string {
	return fmt.Sprintf("captcha: %s mismatch: expected %q, got %q", e.Field, e.Expected, e.Actual)
}

// Permanent is always true: the same token carries the same action and hostname.
func (e *MismatchError) Permanent() bool { return true }

// Is matches ErrActionMismatch or ErrHostnameMismatch, by Field.
func (e *MismatchError) Is(target error) bool {
	switch target {
	case ErrActionMismatch:
		return e.Field == "action"
	case ErrHostnameMismatch:
		return e.Field == "hostname"
	}

	return false
}

// IsVerificationFailure reports whether err means the visitor failed the check
// (a missing, bad, replayed or low scoring token, or a wrong action or
// hostname), as opposed to the site or the provider being broken. Reject the
// request on these; treat every other error as a setup or availability problem
// that is not the visitor's fault.
func IsVerificationFailure(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{ErrMissingToken, ErrLowScore, ErrMissingScore, ErrActionMismatch, ErrHostnameMismatch} {
		if errors.Is(err, target) {
			return true
		}
	}

	var api *APIError
	if errors.As(err, &api) {
		return !api.IsConfigurationError() && !api.Has(CodeInternalError)
	}

	return false
}
