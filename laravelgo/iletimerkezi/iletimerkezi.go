// Package iletimerkezi sends Laravel Go notifications as SMS through İleti Merkezi.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/iletimerkezi: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "iletimerkezi" notification channel. It is a community package, not an
// official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{iletimerkezi.New()},
//
// then reach the client from any context with [From], or send a [Message]
// through the channel by adding it to a notification's Channels.
package iletimerkezi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/iletimerkezi"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// ChannelName is the name of the notification channel. Queued jobs record it,
// so it must not change.
const ChannelName = "iletimerkezi"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the İleti Merkezi JSON API client.
	Client = core.Client
	// Message is one SMS. It round-trips through JSON and has Validate.
	Message = core.Message
	// Options are the per-order send settings embedded in Message.
	Options = core.Options
	// Entry is one recipient and text of an N:N bulk send.
	Entry = core.Entry
	// IYSList is the İYS list a commercial message is checked against.
	IYSList = core.IYSList
	// SendReceipt is İleti Merkezi's answer to an accepted send.
	SendReceipt = core.SendReceipt
	// Balance is the account balance.
	Balance = core.Balance
	// APIError is İleti Merkezi refusing a request with a status code.
	APIError = core.APIError
)

// İYS lists.
const (
	// IYSIndividual is the BIREYSEL list (ILETIMERKEZI_IYS_LIST=BIREYSEL), the default.
	IYSIndividual = core.IYSIndividual
	// IYSTradesperson is the TACIR list (ILETIMERKEZI_IYS_LIST=TACIR).
	IYSTradesperson = core.IYSTradesperson
)

// Bool returns a pointer to v, for Options.IYS.
func Bool(v bool) *bool { return core.Bool(v) }

// Local errors and category sentinels of the core module, for errors.Is. For
// a specific status code use errors.Is(err, &iletimerkezi.APIError{Code: "401"}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingCredentials means the key or the hash is empty.
	ErrMissingCredentials = core.ErrMissingCredentials
	// ErrMissingSender means no sender was configured or given.
	ErrMissingSender = core.ErrMissingSender
	// ErrMissingRecipient means the message has no recipient number.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrNothingToSend means a bulk send had no messages.
	ErrNothingToSend = core.ErrNothingToSend
	// ErrInvalidPhone means a number is not a Turkish mobile number.
	ErrInvalidPhone = core.ErrInvalidPhone
	// ErrInvalidIYSList means an unknown İYS list.
	ErrInvalidIYSList = core.ErrInvalidIYSList
)

// Category sentinels matching groups of İleti Merkezi status codes.
var (
	// ErrAuth matches code 401.
	ErrAuth = core.ErrAuth
	// ErrInsufficientBalance matches code 402.
	ErrInsufficientBalance = core.ErrInsufficientBalance
	// ErrInvalidSender matches codes 450, 459 and 460.
	ErrInvalidSender = core.ErrInvalidSender
	// ErrDuplicate matches code 451.
	ErrDuplicate = core.ErrDuplicate
	// ErrInvalidRecipient matches codes 452 and 466.
	ErrInvalidRecipient = core.ErrInvalidRecipient
	// ErrIYS matches codes 468, 469 and 470.
	ErrIYS = core.ErrIYS
	// ErrOrderNotFound matches code 455.
	ErrOrderNotFound = core.ErrOrderNotFound
	// ErrInvalidRequest matches codes 400 and 422.
	ErrInvalidRequest = core.ErrInvalidRequest
	// ErrUnavailable matches code 503.
	ErrUnavailable = core.ErrUnavailable
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the API base URL (ILETIMERKEZI_API_URL). Tests point
	// it at an httptest server. Empty means the public İleti Merkezi API.
	BaseURL string
	// Logging logs one debug line per send through slog.Default
	// (ILETIMERKEZI_LOGGING). Message texts are never logged.
	Logging bool
}

// Notifiable is implemented by recipients that can receive SMS. An empty
// number skips the channel for that recipient.
type Notifiable interface {
	// IletiMerkeziNumber returns the phone number in any Turkish format
	// (0532..., +90532..., 532...).
	IletiMerkeziNumber() string
}

// Package installs İleti Merkezi in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the ILETIMERKEZI_* settings, applies the configure functions,
// builds the client and registers the package service and the "iletimerkezi"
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
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.IletiMerkeziNumber, p.send))

	return nil
}

// Client returns the İleti Merkezi client built by Register, or nil before that.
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
		return errors.New("iletimerkezi: the package is not registered")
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
			return nil, fmt.Errorf("%w (set ILETIMERKEZI_KEY and ILETIMERKEZI_HASH in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Key:        env.String("ILETIMERKEZI_KEY", ""),
			Hash:       env.String("ILETIMERKEZI_HASH", ""),
			Sender:     env.String("ILETIMERKEZI_SENDER", ""),
			DisableIYS: !env.Bool("ILETIMERKEZI_IYS", true),
			IYSList:    env.Value("ILETIMERKEZI_IYS_LIST", core.IYSIndividual, core.ParseIYSList),
			Timeout:    time.Duration(env.Int("ILETIMERKEZI_TIMEOUT", 30)) * time.Second,

			ConnectTimeout: time.Duration(env.Int("ILETIMERKEZI_CONNECT_TIMEOUT", 10)) * time.Second,
			Proxy:          env.String("ILETIMERKEZI_PROXY", ""),
		},
		BaseURL: env.String("ILETIMERKEZI_API_URL", ""),
		Logging: env.Bool("ILETIMERKEZI_LOGGING", false),
	}
}
