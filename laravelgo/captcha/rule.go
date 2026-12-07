package captcha

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// FailureMessage is the validation message of a failed captcha check. Replace
// it on a field with rule.Message.
const FailureMessage = "The captcha verification failed. Please try again."

// Rule is a validation rule: the field's value is the captcha token. Put it on
// the field that carries the token; the widget submits it as
// g-recaptcha-response, cf-turnstile-response or h-captcha-response.
//
//	type Login struct {
//		Email   string `json:"email"`
//		Captcha string `json:"cf-turnstile-response"`
//	}
//
//	func (f *Login) Rules() validation.Rules {
//		return validation.For(f,
//			rule.Field(&f.Email, rule.Required, rule.Email),
//			rule.Field(&f.Captcha, captcha.Rule{Action: "login"}),
//		)
//	}
//
// The rule also runs on a missing or blank token, so rule.Required is optional.
// A failed check is a field error (422). A broken setup (wrong secret,
// provider down, timeout) is returned as a *web.Error with status 500 or 503,
// so it reaches the error handler instead of blaming the visitor. The rule
// panics, like [From], when the package is not installed.
//
// The visitor's IP is sent to the provider when the package's global
// middleware remembered it (see [ClientIP]).
type Rule struct {
	// Action is the action the token must carry (reCAPTCHA v3, Turnstile),
	// instead of CAPTCHA_EXPECTED_ACTION.
	Action string
	// MinScore is the minimum reCAPTCHA v3 score for this field, instead of
	// CAPTCHA_SCORE_THRESHOLD. Zero means the configured threshold.
	MinScore float64
	// Hostname is the hostname the token must have been solved on, instead of
	// CAPTCHA_HOSTNAME and CAPTCHA_HOSTNAMES.
	Hostname string
	// Hostnames are the hostnames the token may have been solved on, instead
	// of CAPTCHA_HOSTNAME and CAPTCHA_HOSTNAMES. Adds to Hostname when both
	// are set.
	Hostnames []string
}

// Implicit makes the rule run on a missing, blank or null field too.
func (Rule) Implicit() bool { return true }

// Validate implements validation.Rule.
func (r Rule) Validate(ctx context.Context, field validation.Field) error {
	_, err := From(ctx).Check(ctx, Check{Token: field.String(), RemoteIP: ClientIP(ctx), Action: r.Action, MinScore: r.MinScore, Hostname: r.Hostname, Hostnames: r.Hostnames})
	if err == nil {
		return nil
	}
	if IsVerificationFailure(err) {
		return field.Fail(FailureMessage)
	}

	return infrastructureError(err)
}

// infrastructureError turns a failure that is not the visitor's fault into an
// error with an HTTP status: 503 when the provider is unreachable or failing,
// 500 when the site is misconfigured. A cancelled request is returned as it is
// so the framework treats it as a client disconnect.
func infrastructureError(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}

	status := http.StatusServiceUnavailable
	var api *APIError
	if (errors.As(err, &api) && api.IsConfigurationError()) || errors.Is(err, ErrInvalidConfig) {
		status = http.StatusInternalServerError
	}

	return &web.Error{Status: status, Err: err}
}
