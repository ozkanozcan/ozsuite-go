// Package captcha adds captcha verification to Laravel Go: Google reCAPTCHA v2
// and v3, Cloudflare Turnstile and hCaptcha behind one config switch, with a
// validation rule, a route middleware and view functions for the widget.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/captcha: it reads the settings from the
// environment, builds the client and registers it as a service. It is a
// community package, not an official Laravel package, and the Go counterpart of
// the PHP package anhskohbo/no-captcha.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{captcha.New()},
//
// then put [Rule] on the field that carries the token, show the widget with the
// captchaWidget and captchaScript view functions, or reach the client from any
// context with [From].
package captcha

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/captcha"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Client verifies captcha tokens against the configured provider.
	Client = core.Client
	// Check is one verification with per-call overrides.
	Check = core.Check
	// Verification is what a successful siteverify call returned.
	Verification = core.Verification
	// Driver selects the provider.
	Driver = core.Driver
	// ErrorCode is an error code from a provider's error-codes array.
	ErrorCode = core.ErrorCode
	// APIError is the provider answering success false.
	APIError = core.APIError
	// ScoreError is a reCAPTCHA v3 score below the threshold.
	ScoreError = core.ScoreError
	// MismatchError is a token issued for another action or hostname.
	MismatchError = core.MismatchError
)

// Drivers (CAPTCHA_DRIVER values).
const (
	// DriverRecaptcha is Google reCAPTCHA v2.
	DriverRecaptcha = core.DriverRecaptcha
	// DriverRecaptchaV3 is Google reCAPTCHA v3.
	DriverRecaptchaV3 = core.DriverRecaptchaV3
	// DriverTurnstile is Cloudflare Turnstile.
	DriverTurnstile = core.DriverTurnstile
	// DriverHCaptcha is hCaptcha.
	DriverHCaptcha = core.DriverHCaptcha
)

// Errors of the core module, for errors.Is.
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingSecret means CAPTCHA_SECRET is empty.
	ErrMissingSecret = core.ErrMissingSecret
	// ErrInvalidDriver means an unknown CAPTCHA_DRIVER.
	ErrInvalidDriver = core.ErrInvalidDriver
	// ErrMissingToken means the request carried no captcha token.
	ErrMissingToken = core.ErrMissingToken
	// ErrMissingScore means the answer had no score although one is required.
	ErrMissingScore = core.ErrMissingScore
	// ErrRejected matches an *APIError.
	ErrRejected = core.ErrRejected
	// ErrLowScore matches a *ScoreError.
	ErrLowScore = core.ErrLowScore
	// ErrActionMismatch matches a *MismatchError for the action.
	ErrActionMismatch = core.ErrActionMismatch
	// ErrHostnameMismatch matches a *MismatchError for the hostname.
	ErrHostnameMismatch = core.ErrHostnameMismatch
	// ErrTimeout means the provider did not answer in time.
	ErrTimeout = core.ErrTimeout
	// ErrInvalidResponse means the provider answered with something that is not a siteverify response.
	ErrInvalidResponse = core.ErrInvalidResponse
)

// IsVerificationFailure reports whether err means the visitor failed the check,
// as opposed to the site or the provider being broken.
func IsVerificationFailure(err error) bool { return core.IsVerificationFailure(err) }

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// Logging logs one debug line per failed verification through slog.Default
	// (CAPTCHA_LOGGING). Tokens and secrets are never logged.
	Logging bool
}

// Package installs captcha verification in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the CAPTCHA_* settings, applies the configure functions,
// builds the client and registers the package service, the captchaScript and
// captchaWidget view functions and, unless CAPTCHA_SEND_IP is false, a global
// middleware that remembers the visitor's IP for [Rule]. It returns an error,
// which stops the application from starting, when CAPTCHA_SECRET is missing or
// a setting is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	client, err := buildClient(cfg)
	if err != nil {
		return err
	}
	p.client.Store(client)

	app.Services(p)
	app.ViewFuncs(func(context.Context) template.FuncMap { return p.viewFuncs() })

	if !cfg.OmitRemoteIP {
		app.Middleware(func(m *laravel.Middleware) {
			m.Global.Append(web.MiddlewareFunc(rememberClientIP))
		})
	}

	return nil
}

// Client returns the captcha client built by Register, or nil before that.
func (p *Package) Client() *Client { return p.client.Load() }

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// viewFuncs are the template functions captchaScript and captchaWidget.
func (p *Package) viewFuncs() template.FuncMap {
	return template.FuncMap{
		"captchaScript": func() template.HTML {
			if c := p.Client(); c != nil {
				return c.ScriptTag()
			}

			return ""
		},
		"captchaWidget": func(action ...string) template.HTML {
			c := p.Client()
			if c == nil {
				return ""
			}
			if len(action) > 0 {
				return c.Widget(action[0])
			}

			return c.Widget("")
		},
	}
}

func buildClient(cfg Config) (*core.Client, error) {
	var opts []core.Option
	if cfg.Logging {
		opts = append(opts, core.WithLogger(slog.Default()))
	}

	client, err := core.New(cfg.Config, opts...)
	if err != nil {
		if errors.Is(err, core.ErrMissingSecret) {
			return nil, fmt.Errorf("%w (set CAPTCHA_DRIVER, CAPTCHA_SITE_KEY and CAPTCHA_SECRET in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Driver:         env.Value("CAPTCHA_DRIVER", core.DriverRecaptcha, core.ParseDriver),
			SiteKey:        env.String("CAPTCHA_SITE_KEY", ""),
			Secret:         env.String("CAPTCHA_SECRET", ""),
			ScoreThreshold: env.Value("CAPTCHA_SCORE_THRESHOLD", core.DefaultScoreThreshold, parseFloat),
			ExpectedAction: env.String("CAPTCHA_EXPECTED_ACTION", ""),
			Hostname:       env.String("CAPTCHA_HOSTNAME", ""),
			Hostnames:      env.List("CAPTCHA_HOSTNAMES"),
			OmitRemoteIP:   !env.Bool("CAPTCHA_SEND_IP", true),
			VerifyURL:      env.String("CAPTCHA_VERIFY_URL", ""),
			Timeout:        time.Duration(env.Int("CAPTCHA_TIMEOUT", int(core.DefaultTimeout/time.Second))) * time.Second,
			ConnectTimeout: time.Duration(env.Int("CAPTCHA_CONNECT_TIMEOUT", int(core.DefaultConnectTimeout/time.Second))) * time.Second,
			Language:       env.String("CAPTCHA_LANGUAGE", ""),
			Theme:          env.String("CAPTCHA_THEME", ""),
			Size:           env.String("CAPTCHA_SIZE", ""),
		},
		Logging: env.Bool("CAPTCHA_LOGGING", false),
	}
}

func parseFloat(s string) (float64, error) { return strconv.ParseFloat(s, 64) }
