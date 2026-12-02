// Package netgsm sends Laravel Go notifications as SMS through NetGSM.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/netgsm: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "netgsm" notification channel. It is a community package, not an official
// Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{netgsm.New()},
//
// then reach the client from any context with [From], or send a [Message]
// through the channel by adding it to a notification's Channels.
package netgsm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/netgsm"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// ChannelName is the name of the notification channel. Queued jobs record it,
// so it must not change.
const ChannelName = "netgsm"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the NetGSM REST v2 client.
	Client = core.Client
	// Message is one SMS. It round-trips through JSON and has Validate.
	Message = core.Message
	// Options are the per-request send settings embedded in Message.
	Options = core.Options
	// Entry is one recipient and text of an N:N bulk send.
	Entry = core.Entry
	// Encoding is the character set of a message.
	Encoding = core.Encoding
	// SendReceipt is NetGSM's answer to an accepted send.
	SendReceipt = core.SendReceipt
	// Balance is NetGSM's answer to a balance query.
	Balance = core.Balance
	// APIError is NetGSM refusing a request with a response code.
	APIError = core.APIError
)

// Encodings.
const (
	// EncodingTurkish keeps Turkish characters intact (NETGSM_ENCODING=TR).
	EncodingTurkish = core.EncodingTurkish
	// EncodingDefault uses the standard GSM alphabet (NETGSM_ENCODING=DEFAULT).
	EncodingDefault = core.EncodingDefault
)

// Local errors and category sentinels of the core module, for errors.Is. For
// a specific response code use errors.Is(err, &netgsm.APIError{Code: "30"}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingCredentials means usercode or password is empty.
	ErrMissingCredentials = core.ErrMissingCredentials
	// ErrMissingHeader means no sender name was configured or given.
	ErrMissingHeader = core.ErrMissingHeader
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrMessageTooLong means the text exceeds the local ceiling.
	ErrMessageTooLong = core.ErrMessageTooLong
	// ErrNothingToSend means a bulk send had no messages.
	ErrNothingToSend = core.ErrNothingToSend
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone = core.ErrInvalidPhone
	// ErrInvalidEncoding means an unknown encoding.
	ErrInvalidEncoding = core.ErrInvalidEncoding
)

// Category sentinels matching groups of NetGSM response codes.
var (
	// ErrAuth matches code 30.
	ErrAuth = core.ErrAuth
	// ErrInvalidHeader matches codes 40 and 41.
	ErrInvalidHeader = core.ErrInvalidHeader
	// ErrInvalidMessage matches code 20.
	ErrInvalidMessage = core.ErrInvalidMessage
	// ErrInvalidNumber matches rejected recipients on the OTP endpoint.
	ErrInvalidNumber = core.ErrInvalidNumber
	// ErrInvalidParameter matches code 70.
	ErrInvalidParameter = core.ErrInvalidParameter
	// ErrRateLimited matches codes 80 and 85.
	ErrRateLimited = core.ErrRateLimited
	// ErrSystem matches codes 100, 101 and 5000.
	ErrSystem = core.ErrSystem
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the API base URL (NETGSM_API_URL). Tests point it at
	// an httptest server. Empty means the public NetGSM API.
	BaseURL string
	// Logging logs one debug line per send through slog.Default
	// (NETGSM_LOGGING). Message texts are never logged.
	Logging bool
}

// Notifiable is implemented by recipients that can receive SMS. An empty
// number skips the channel for that recipient.
type Notifiable interface {
	// NetGSMNumber returns the phone number in any Turkish format
	// (0532..., +90532..., 532...).
	NetGSMNumber() string
}

// Package installs NetGSM in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the NETGSM_* settings, applies the configure functions,
// builds the client and registers the package service and the "netgsm"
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
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.NetGSMNumber, p.send))

	return nil
}

// Client returns the NetGSM client built by Register, or nil before that.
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
		return errors.New("netgsm: the package is not registered")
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
			return nil, fmt.Errorf("%w (set NETGSM_USERCODE and NETGSM_PASSWORD in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Usercode:    env.String("NETGSM_USERCODE", ""),
			Password:    env.String("NETGSM_PASSWORD", ""),
			Header:      env.String("NETGSM_HEADER", ""),
			Encoding:    env.Value("NETGSM_ENCODING", core.EncodingTurkish, core.ParseEncoding),
			AppName:     env.String("NETGSM_APPNAME", ""),
			IYSFilter:   env.String("NETGSM_IYS_FILTER", ""),
			PartnerCode: env.String("NETGSM_PARTNER_CODE", ""),
			Timeout:     time.Duration(env.Int("NETGSM_TIMEOUT", 30)) * time.Second,

			ConnectTimeout: time.Duration(env.Int("NETGSM_CONNECT_TIMEOUT", 10)) * time.Second,
			Proxy:          env.String("NETGSM_PROXY", ""),
		},
		BaseURL: env.String("NETGSM_API_URL", ""),
		Logging: env.Bool("NETGSM_LOGGING", false),
	}
}
