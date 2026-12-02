package captcha

import (
	"fmt"
	"strings"
)

// Driver selects the provider that verifies the tokens. Its value is the
// string used in CAPTCHA_DRIVER.
type Driver string

// The supported providers.
const (
	// DriverRecaptcha is Google reCAPTCHA v2 (checkbox or invisible).
	DriverRecaptcha Driver = "recaptcha"
	// DriverRecaptchaV3 is Google reCAPTCHA v3 (score based).
	DriverRecaptchaV3 Driver = "recaptcha_v3"
	// DriverTurnstile is Cloudflare Turnstile.
	DriverTurnstile Driver = "turnstile"
	// DriverHCaptcha is hCaptcha.
	DriverHCaptcha Driver = "hcaptcha"
)

// ParseDriver parses a driver name such as "recaptcha_v3". Case and
// surrounding space are ignored, and an empty name means DriverRecaptcha.
// Other names return an error wrapping ErrInvalidDriver.
func ParseDriver(name string) (Driver, error) {
	switch d := Driver(strings.ToLower(strings.TrimSpace(name))); d {
	case "":
		return DriverRecaptcha, nil
	case DriverRecaptcha, DriverRecaptchaV3, DriverTurnstile, DriverHCaptcha:
		return d, nil
	default:
		return "", fmt.Errorf("%w: %q (use recaptcha, recaptcha_v3, turnstile or hcaptcha)", ErrInvalidDriver, name)
	}
}

// Valid reports whether d is one of the supported drivers.
func (d Driver) Valid() bool {
	switch d {
	case DriverRecaptcha, DriverRecaptchaV3, DriverTurnstile, DriverHCaptcha:
		return true
	}

	return false
}

// VerifyURL returns the provider's official siteverify endpoint, or "" for an
// unknown driver.
func (d Driver) VerifyURL() string {
	switch d {
	case DriverRecaptcha, DriverRecaptchaV3:
		return "https://www.google.com/recaptcha/api/siteverify"
	case DriverTurnstile:
		return "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	case DriverHCaptcha:
		return "https://api.hcaptcha.com/siteverify"
	}

	return ""
}

// ResponseField returns the form field the provider's widget submits the
// token in, or "" for an unknown driver.
func (d Driver) ResponseField() string {
	switch d {
	case DriverRecaptcha, DriverRecaptchaV3:
		return "g-recaptcha-response"
	case DriverTurnstile:
		return "cf-turnstile-response"
	case DriverHCaptcha:
		return "h-captcha-response"
	}

	return ""
}

// ScoreBased reports whether answers carry a score that is compared with a
// threshold. Only reCAPTCHA v3 does.
func (d Driver) ScoreBased() bool { return d == DriverRecaptchaV3 }

// echoesAction reports whether the provider returns the action in its answer.
func (d Driver) echoesAction() bool { return d == DriverRecaptchaV3 || d == DriverTurnstile }
