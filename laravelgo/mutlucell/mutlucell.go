// Package mutlucell sends Laravel Go notifications as SMS through Mutlucell.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/mutlucell: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "mutlucell" notification channel. It is a community package, not an
// official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{mutlucell.New()},
//
// then reach the client from any context with [From], or send a [Message]
// through the channel by adding it to a notification's Channels.
package mutlucell

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/mutlucell"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// ChannelName is the name of the notification channel. Queued jobs record it,
// so it must not change.
const ChannelName = "mutlucell"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the Mutlucell XML gateway client.
	Client = core.Client
	// Message is one SMS. It round-trips through JSON and has Validate.
	Message = core.Message
	// Options are the per-request send settings embedded in Message.
	Options = core.Options
	// Entry is one recipient and text of an N:N bulk send.
	Entry = core.Entry
	// Charset is the character set of a message.
	Charset = core.Charset
	// SendReceipt is Mutlucell's answer to an accepted send.
	SendReceipt = core.SendReceipt
	// Balance is the remaining credit of the account.
	Balance = core.Balance
	// DeliveryStatus is the delivery state of one number in a package report.
	DeliveryStatus = core.DeliveryStatus
	// BlacklistResult is the result of a blacklist change.
	BlacklistResult = core.BlacklistResult
	// APIError is Mutlucell refusing a request with an error code.
	APIError = core.APIError
)

// Charsets.
const (
	// CharsetTurkish keeps Turkish characters intact (MUTLUCELL_CHARSET=turkish).
	CharsetTurkish = core.CharsetTurkish
	// CharsetDefault converts Turkish characters to English letters (MUTLUCELL_CHARSET=default).
	CharsetDefault = core.CharsetDefault
	// CharsetUnicode is for other scripts (MUTLUCELL_CHARSET=unicode).
	CharsetUnicode = core.CharsetUnicode
)

// Local errors of the core module, for errors.Is. For a specific response
// code use errors.Is(err, &mutlucell.APIError{Code: "23"}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingCredentials means username or password is empty.
	ErrMissingCredentials = core.ErrMissingCredentials
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrNothingToSend means a bulk send or blacklist call had nothing in it.
	ErrNothingToSend = core.ErrNothingToSend
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone = core.ErrInvalidPhone
	// ErrInvalidCharset means an unknown charset.
	ErrInvalidCharset = core.ErrInvalidCharset
	// ErrInvalidOriginator means an originator is too long or not ASCII.
	ErrInvalidOriginator = core.ErrInvalidOriginator
	// ErrPayloadTooLarge means the XML request would exceed 8 MB.
	ErrPayloadTooLarge = core.ErrPayloadTooLarge
	// ErrUnexpectedResponse means Mutlucell sent an answer the core cannot read.
	ErrUnexpectedResponse = core.ErrUnexpectedResponse
)

// Category sentinels matching groups of Mutlucell response codes.
var (
	// ErrAuth matches codes 23, 30 and 34.
	ErrAuth = core.ErrAuth
	// ErrOriginatorNotOwned matches code 21.
	ErrOriginatorNotOwned = core.ErrOriginatorNotOwned
	// ErrInsufficientCredit matches code 22.
	ErrInsufficientCredit = core.ErrInsufficientCredit
	// ErrInvalidRequest matches code 20.
	ErrInvalidRequest = core.ErrInvalidRequest
	// ErrUnavailable matches codes 24 and 25.
	ErrUnavailable = core.ErrUnavailable
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the API base URL (MUTLUCELL_API_URL). Tests point it
	// at an httptest server. Empty means the public Mutlucell gateway.
	BaseURL string
	// Logging logs one debug line per send through slog.Default
	// (MUTLUCELL_LOGGING). Message texts and the password are never logged.
	Logging bool
}

// Notifiable is implemented by recipients that can receive SMS. An empty
// number skips the channel for that recipient.
type Notifiable interface {
	// MutlucellNumber returns the phone number in any Turkish format
	// (0532..., +90532..., 532...).
	MutlucellNumber() string
}

// Package installs Mutlucell in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the MUTLUCELL_* settings, applies the configure functions,
// builds the client and registers the package service and the "mutlucell"
// notification channel. It returns an error, which stops the application from
// starting, when the credentials are missing or a setting is invalid. It is
// safe to call more than once.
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
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.MutlucellNumber, p.send))

	return nil
}

// Client returns the Mutlucell client built by Register, or nil before that.
func (p *Package) Client() *Client { return p.client.Load() }

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// send delivers one message to one route. The message's own To wins over the
// notifiable's number.
func (p *Package) send(ctx context.Context, route string, msg Message) error {
	client := p.Client()
	if client == nil {
		return errors.New("mutlucell: the package is not registered")
	}
	if strings.TrimSpace(msg.To) == "" {
		msg.To = route
	}

	_, err := client.Send(ctx, msg)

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
			return nil, fmt.Errorf("%w (set MUTLUCELL_USERNAME and MUTLUCELL_PASSWORD in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

func parseCharset(value string) (core.Charset, error) {
	charset, err := core.ParseCharset(value)
	if err != nil {
		return "", errors.New("isn't turkish, default or unicode")
	}

	return charset, nil
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Username:              env.String("MUTLUCELL_USERNAME", ""),
			Password:              env.String("MUTLUCELL_PASSWORD", ""),
			Originator:            env.String("MUTLUCELL_ORIGINATOR", ""),
			Charset:               env.Value("MUTLUCELL_CHARSET", core.CharsetTurkish, parseCharset),
			AppendUnsubscribeLink: env.Bool("MUTLUCELL_APPEND_UNSUBSCRIBE_LINK", false),
			BrandCode:             env.String("MUTLUCELL_BRAND_CODE", ""),
			Timeout:               time.Duration(env.Int("MUTLUCELL_TIMEOUT", 30)) * time.Second,
			ConnectTimeout:        time.Duration(env.Int("MUTLUCELL_CONNECT_TIMEOUT", 10)) * time.Second,
			Proxy:                 env.String("MUTLUCELL_PROXY", ""),
		},
		BaseURL: env.String("MUTLUCELL_API_URL", ""),
		Logging: env.Bool("MUTLUCELL_LOGGING", false),
	}
}
