// Package twilio sends Laravel Go notifications as SMS, MMS, WhatsApp messages
// and voice calls through Twilio.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/twilio: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "twilio" (text messages) and "twilio_call" (voice calls) notification
// channels. It is a community package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{twilio.New()},
//
// then reach the client from any context with [From], or send a [Message] or a
// [CallMessage] through the channels by adding it to a notification's Channels.
package twilio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/twilio"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// Names of the notification channels. Queued jobs record them, so they must not change.
const (
	// ChannelName is the channel for text messages (SMS, MMS, WhatsApp).
	ChannelName = "twilio"
	// CallChannelName is the channel for voice calls.
	CallChannelName = "twilio_call"
)

// DefaultIgnoredErrorCodes is the default of TWILIO_IGNORED_ERROR_CODES, the
// same as the PHP package: 21608 (unverified number), 21211 (invalid number),
// 21614 (not a mobile number) and 21408 (region not enabled).
const DefaultIgnoredErrorCodes = "21608,21211,21614,21408"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the Twilio REST client.
	Client = core.Client
	// Message is one text message (SMS, MMS, WhatsApp, content template). It
	// round-trips through JSON and has Validate.
	Message = core.Message
	// CallMessage is one voice call. It round-trips through JSON and has Validate.
	CallMessage = core.CallMessage
	// Resource is Twilio's answer to a created message or call.
	Resource = core.Resource
	// APIError is Twilio refusing a request with an error code.
	APIError = core.APIError
)

// Say returns a [CallMessage] that reads text aloud.
func Say(text string) CallMessage { return core.Say(text) }

// SignatureHeader is the request header that carries the webhook signature.
const SignatureHeader = core.SignatureHeader

// Webhook signature helpers of the core module.
var (
	// Signature computes the X-Twilio-Signature value of a webhook.
	Signature = core.Signature
	// ValidateSignature checks an X-Twilio-Signature value.
	ValidateSignature = core.ValidateSignature
)

// Local errors and category sentinels of the core module, for errors.Is. For
// a specific Twilio code use errors.Is(err, &twilio.APIError{Code: 21211}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingCredentials means the account SID or the credentials are missing.
	ErrMissingCredentials = core.ErrMissingCredentials
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrMissingFrom means no sender and no Messaging Service SID is available.
	ErrMissingFrom = core.ErrMissingFrom
	// ErrEmptyMessage means a text message has no body, media URL or content SID.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrMessageTooLong means the body exceeds the local ceiling.
	ErrMessageTooLong = core.ErrMessageTooLong
	// ErrMissingTwiML means a call has no TwiML URL, inline TwiML or application SID.
	ErrMissingTwiML = core.ErrMissingTwiML
	// ErrTwiMLTooLong means inline TwiML exceeds the local ceiling.
	ErrTwiMLTooLong = core.ErrTwiMLTooLong
	// ErrInvalidSignature means a webhook signature did not match.
	ErrInvalidSignature = core.ErrInvalidSignature
)

// Category sentinels matching groups of Twilio errors.
var (
	// ErrAuth matches HTTP 401 and code 20003.
	ErrAuth = core.ErrAuth
	// ErrRateLimited matches HTTP 429 and code 20429.
	ErrRateLimited = core.ErrRateLimited
	// ErrInvalidNumber matches invalid recipient number codes.
	ErrInvalidNumber = core.ErrInvalidNumber
	// ErrUnverifiedNumber matches code 21608.
	ErrUnverifiedNumber = core.ErrUnverifiedNumber
	// ErrRegionDisabled matches code 21408.
	ErrRegionDisabled = core.ErrRegionDisabled
	// ErrOptedOut matches code 21610.
	ErrOptedOut = core.ErrOptedOut
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// Enabled is false to turn the channels into no-ops (TWILIO_ENABLED). A
	// disabled package does not require credentials.
	Enabled bool
	// IgnoredErrorCodes are the Twilio error codes the channels swallow
	// (TWILIO_IGNORED_ERROR_CODES). A swallowed error is logged at debug level
	// and the notification counts as handled.
	IgnoredErrorCodes []int
	// IgnoreAllErrors swallows every Twilio error (`*` in TWILIO_IGNORED_ERROR_CODES).
	IgnoreAllErrors bool
	// BaseURL overrides the API base URL (TWILIO_API_URL). Tests point it at
	// an httptest server. Empty means the public Twilio API.
	BaseURL string
	// Logging logs one debug line per request through slog.Default
	// (TWILIO_LOGGING). Message bodies are never logged.
	Logging bool
}

// ignores reports whether the channels swallow this Twilio error code.
func (c Config) ignores(code int) bool {
	return c.IgnoreAllErrors || slices.Contains(c.IgnoredErrorCodes, code)
}

// Notifiable is implemented by recipients that can receive Twilio messages. An
// empty number skips both channels for that recipient.
type Notifiable interface {
	// TwilioNumber returns the phone number in E.164 form (+15558675309).
	TwilioNumber() string
}

// state is what Register builds: the settings and the client. The client is nil
// when the package is disabled and has no credentials.
type state struct {
	cfg    Config
	client *core.Client
}

// Package installs Twilio in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the TWILIO_* settings, applies the configure functions,
// builds the client and registers the package service and the notification
// channels. It returns an error, which stops the application from starting,
// when the credentials are missing (unless TWILIO_ENABLED=false) or a setting
// is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	// An invalid value is recorded by the env reader; the framework reports it at startup.
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	client, err := buildClient(cfg)
	if err != nil {
		if cfg.Enabled || !errors.Is(err, core.ErrMissingCredentials) {
			return err
		}
		client = nil
	}
	p.state.Store(&state{cfg: cfg, client: client})

	app.Services(p)
	app.NotificationChannels(
		notification.NewChannel(ChannelName, Notifiable.TwilioNumber, p.send),
		notification.NewChannel(CallChannelName, Notifiable.TwilioNumber, p.call),
	)

	return nil
}

// Client returns the Twilio client built by Register, or nil before that (and
// when the package is disabled without credentials).
func (p *Package) Client() *Client {
	if s := p.state.Load(); s != nil {
		return s.client
	}

	return nil
}

// Config returns the settings Register ended up with, or the zero Config
// before that. Secrets are redacted by its String method.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// ValidateRequest checks the X-Twilio-Signature of an incoming Twilio webhook
// request with the configured auth token. publicURL is the URL Twilio was
// told to call. For POST requests it parses the form, so read r.PostForm
// afterwards. It returns [ErrInvalidSignature] on a bad or missing signature,
// and an error wrapping [ErrMissingCredentials] when no auth token is set (an
// API key secret cannot validate webhooks).
func (p *Package) ValidateRequest(r *http.Request, publicURL string) error {
	token := p.Config().AuthToken
	if token == "" {
		return fmt.Errorf("%w: webhook validation needs TWILIO_AUTH_TOKEN", core.ErrMissingCredentials)
	}

	return core.ValidateRequest(token, publicURL, r)
}

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package. The result is nil only when the package is disabled without credentials.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// send delivers one text message to one route. The message's own To wins over
// the notifiable's number.
func (p *Package) send(ctx context.Context, route string, msg Message) error {
	return p.deliver(ctx, route, &msg.To, func(c *core.Client) error {
		_, err := c.Send(ctx, msg)

		return err
	})
}

// call places one voice call to one route. The call's own To wins over the
// notifiable's number.
func (p *Package) call(ctx context.Context, route string, msg CallMessage) error {
	return p.deliver(ctx, route, &msg.To, func(c *core.Client) error {
		_, err := c.Call(ctx, msg)

		return err
	})
}

func (p *Package) deliver(ctx context.Context, route string, to *string, do func(*core.Client) error) error {
	s := p.state.Load()
	if s == nil {
		return errors.New("twilio: the package is not registered")
	}
	if !s.cfg.Enabled {
		return nil
	}
	if s.client == nil {
		return fmt.Errorf("%w (set TWILIO_ACCOUNT_SID and TWILIO_AUTH_TOKEN)", core.ErrMissingCredentials)
	}
	if strings.TrimSpace(*to) == "" {
		*to = route
	}

	err := do(s.client)

	var apiErr *core.APIError
	if errors.As(err, &apiErr) && s.cfg.ignores(apiErr.Code) {
		slog.DebugContext(ctx, "[twilio] ignored Twilio error", "code", apiErr.Code, "message", apiErr.Message)

		return nil
	}

	return err
}

func buildClient(cfg Config) (*core.Client, error) {
	opts := []core.Option{}
	if cfg.BaseURL != "" {
		opts = append(opts, core.WithBaseURL(cfg.BaseURL))
	}
	if cfg.Logging {
		opts = append(opts, core.WithLogger(slog.Default()))
	}

	client, err := core.New(cfg.Config, opts...)
	if err != nil {
		if errors.Is(err, core.ErrMissingCredentials) {
			return nil, fmt.Errorf("%w (set TWILIO_ACCOUNT_SID and TWILIO_AUTH_TOKEN, or TWILIO_USERNAME and TWILIO_PASSWORD, in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

// errorCodes is the parsed TWILIO_IGNORED_ERROR_CODES.
type errorCodes struct {
	codes []int
	all   bool
}

// parseErrorCodes parses a comma separated list such as "21608,21211", where
// "*" means every code.
func parseErrorCodes(list string) (errorCodes, error) {
	var out errorCodes
	for entry := range strings.SplitSeq(list, ",") {
		entry = strings.TrimSpace(entry)
		switch {
		case entry == "":
		case entry == "*":
			out.all = true
		default:
			code, err := strconv.Atoi(entry)
			if err != nil {
				return errorCodes{}, fmt.Errorf("%q is not a Twilio error code or *", entry)
			}
			out.codes = append(out.codes, code)
		}
	}

	return out, nil
}

func configFromEnv(env *config.Env) Config {
	defaults, _ := parseErrorCodes(DefaultIgnoredErrorCodes)
	ignored := env.Value("TWILIO_IGNORED_ERROR_CODES", defaults, parseErrorCodes)

	return Config{
		Config: core.Config{
			AccountSID:          env.String("TWILIO_ACCOUNT_SID", ""),
			AuthToken:           env.String("TWILIO_AUTH_TOKEN", ""),
			APIKeySID:           env.String("TWILIO_USERNAME", ""),
			APIKeySecret:        env.String("TWILIO_PASSWORD", ""),
			From:                env.String("TWILIO_FROM", ""),
			AlphanumericSender:  env.String("TWILIO_ALPHA_SENDER", ""),
			MessagingServiceSID: env.String("TWILIO_SMS_SERVICE_SID", ""),
			ShortenURLs:         env.Bool("TWILIO_SHORTEN_URLS", false),
			DebugTo:             env.String("TWILIO_DEBUG_TO", ""),
			Timeout:             time.Duration(env.Int("TWILIO_TIMEOUT", 30)) * time.Second,
			ConnectTimeout:      time.Duration(env.Int("TWILIO_CONNECT_TIMEOUT", 10)) * time.Second,
			Proxy:               env.String("TWILIO_PROXY", ""),
		},
		Enabled:           env.Bool("TWILIO_ENABLED", true),
		IgnoredErrorCodes: ignored.codes,
		IgnoreAllErrors:   ignored.all,
		BaseURL:           env.String("TWILIO_API_URL", ""),
		Logging:           env.Bool("TWILIO_LOGGING", false),
	}
}
