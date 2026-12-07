package captcha

import (
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// TokenHeader is the request header [Require] reads the token from first.
const TokenHeader = "X-Captcha-Token"

// Require is a route middleware that rejects a request without a valid
// captcha token before it reaches the handler.
//
//	route.Post("/contact", contact.Send).Middleware(captcha.Require{Action: "contact"})
//
// The token is read from the X-Captcha-Token header, then from the body field
// of the configured driver (g-recaptcha-response, cf-turnstile-response or
// h-captcha-response), then from captcha_token. A request that fails the check
// (a missing token, a bad token, a low score) gets a 422. A broken setup gets a
// 500 or 503. For HTML forms that should show a field error, use [Rule]
// instead. Attach it to routes or groups, not to the global stack, because it
// reads the request body.
type Require struct {
	// Action is the action the token must carry (reCAPTCHA v3, Turnstile).
	Action string
	// MinScore is the minimum reCAPTCHA v3 score. Zero means the configured threshold.
	MinScore float64
	// Hostname is the hostname the token must have been solved on.
	Hostname string
	// Hostnames are the hostnames the token may have been solved on, instead
	// of CAPTCHA_HOSTNAME and CAPTCHA_HOSTNAMES. Adds to Hostname when both
	// are set.
	Hostnames []string
}

// tokenInput lists the body fields the middleware looks at.
type tokenInput struct {
	Recaptcha string `json:"g-recaptcha-response"`
	Turnstile string `json:"cf-turnstile-response"`
	HCaptcha  string `json:"h-captcha-response"`
	Generic   string `json:"captcha_token"`
}

// Handle implements web.Middleware.
func (m Require) Handle(r *web.Request, next web.Next) *web.Response {
	client := From(r)

	token := strings.TrimSpace(r.Header.Get(TokenHeader))
	if token == "" {
		var in tokenInput
		_ = r.BindInto(&in) // a body that does not fit is treated as having no token

		switch client.Driver() {
		case DriverTurnstile:
			token = in.Turnstile
		case DriverHCaptcha:
			token = in.HCaptcha
		default:
			token = in.Recaptcha
		}
		if strings.TrimSpace(token) == "" {
			token = in.Generic
		}
	}

	_, err := client.Check(r, Check{Token: token, RemoteIP: r.IP(), Action: m.Action, MinScore: m.MinScore, Hostname: m.Hostname, Hostnames: m.Hostnames})
	switch {
	case err == nil:
		return next(r)
	case IsVerificationFailure(err):
		return web.Fail(&web.Error{Status: http.StatusUnprocessableEntity, Message: FailureMessage, Err: err})
	default:
		return web.Fail(infrastructureError(err))
	}
}
