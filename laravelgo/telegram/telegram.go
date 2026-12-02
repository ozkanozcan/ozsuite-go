// Package telegram sends Laravel Go notifications as Telegram Bot messages.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/telegram: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "telegram" notification channel. It is a community package, not an official
// Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{telegram.New()},
//
// then reach the client from any context with [From], or send a [Message]
// through the channel by adding it to a notification's Channels.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/telegram"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// ChannelName is the name of the notification channel. Queued jobs record it,
// so it must not change.
const ChannelName = "telegram"

// DefaultRoute is a route a notifiable can return from TelegramChatID to mean
// "use TELEGRAM_CHAT_ID". An empty route skips the channel instead.
const DefaultRoute = "default"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the Telegram Bot API client.
	Client = core.Client
	// Message is one Telegram text message. It round-trips through JSON and has Validate.
	Message = core.Message
	// Button is one inline keyboard button.
	Button = core.Button
	// ParseMode is how Telegram parses the message text.
	ParseMode = core.ParseMode
	// SentMessage is Telegram's answer to an accepted send.
	SentMessage = core.SentMessage
	// BotInfo is the bot user object returned by getMe.
	BotInfo = core.BotInfo
	// APIError is Telegram refusing a request.
	APIError = core.APIError
)

// Parse modes.
const (
	// ParseModeHTML is "HTML" (TELEGRAM_PARSE_MODE=HTML, the default).
	ParseModeHTML = core.ParseModeHTML
	// ParseModeMarkdown is the legacy "Markdown".
	ParseModeMarkdown = core.ParseModeMarkdown
	// ParseModeMarkdownV2 is "MarkdownV2".
	ParseModeMarkdownV2 = core.ParseModeMarkdownV2
)

// Constructors of the core module.
var (
	// NewMessage returns a message with the given text.
	NewMessage = core.NewMessage
	// URLButton returns a button that opens a URL.
	URLButton = core.URLButton
	// CallbackButton returns a button that sends callback data to the bot.
	CallbackButton = core.CallbackButton
)

// Local errors and category sentinels of the core module, for errors.Is. For
// a specific code use errors.Is(err, &telegram.APIError{Code: 403}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingToken means no bot token is configured.
	ErrMissingToken = core.ErrMissingToken
	// ErrMissingChatID means no chat could be resolved for the message.
	ErrMissingChatID = core.ErrMissingChatID
	// ErrEmptyMessage means the message text is empty.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrMessageTooLong means the text exceeds 4096 characters.
	ErrMessageTooLong = core.ErrMessageTooLong
	// ErrInvalidParseMode means an unknown parse mode.
	ErrInvalidParseMode = core.ErrInvalidParseMode
	// ErrInvalidButton means a malformed inline button.
	ErrInvalidButton = core.ErrInvalidButton
)

// Category sentinels matching groups of Telegram error codes.
var (
	// ErrBadRequest matches code 400.
	ErrBadRequest = core.ErrBadRequest
	// ErrUnauthorized matches code 401.
	ErrUnauthorized = core.ErrUnauthorized
	// ErrForbidden matches code 403 (bot blocked).
	ErrForbidden = core.ErrForbidden
	// ErrNotFound matches code 404.
	ErrNotFound = core.ErrNotFound
	// ErrRateLimited matches code 429. See APIError.RetryAfter.
	ErrRateLimited = core.ErrRateLimited
	// ErrServer matches codes 500 and above.
	ErrServer = core.ErrServer
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the API server (TELEGRAM_API_URL), without the token.
	// Tests point it at an httptest server. Empty means the public Telegram server.
	BaseURL string
	// Logging logs one debug line per sent message through slog.Default
	// (TELEGRAM_LOGGING). Message texts are never logged.
	Logging bool
}

// Notifiable is implemented by recipients that can receive Telegram messages.
// An empty chat id skips the channel for that recipient.
type Notifiable interface {
	// TelegramChatID returns the chat: a numeric id, a negative group or
	// channel id ("-1001234567"), or a public @channelname. It is a string so
	// all of them fit. Return [DefaultRoute] to use TELEGRAM_CHAT_ID.
	TelegramChatID() string
}

// Package installs Telegram in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the TELEGRAM_* settings, applies the configure functions,
// builds the client and registers the package service and the "telegram"
// notification channel. It returns an error, which stops the application from
// starting, when the bot token is missing or a setting is invalid. It is safe
// to call more than once.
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
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.TelegramChatID, p.send))

	return nil
}

// Client returns the Telegram client built by Register, or nil before that.
func (p *Package) Client() *Client { return p.client.Load() }

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// send delivers one message to one route. The chat is the message's own To,
// else the notifiable's chat id, else TELEGRAM_CHAT_ID.
func (p *Package) send(ctx context.Context, route string, msg Message) error {
	client := p.Client()
	if client == nil {
		return errors.New("telegram: the package is not registered")
	}
	if route == DefaultRoute {
		route = ""
	}

	_, err := client.Deliver(ctx, route, msg)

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
		if errors.Is(err, core.ErrMissingToken) {
			return nil, fmt.Errorf("%w (set TELEGRAM_BOT_TOKEN in your .env file)", err)
		}

		return nil, err
	}

	return client, nil
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Token:               env.String("TELEGRAM_BOT_TOKEN", ""),
			ChatID:              strings.TrimSpace(env.String("TELEGRAM_CHAT_ID", "")),
			ParseMode:           core.ParseMode(env.String("TELEGRAM_PARSE_MODE", string(core.ParseModeHTML))),
			DisablePreview:      env.Bool("TELEGRAM_DISABLE_PREVIEW", false),
			DisableNotification: env.Bool("TELEGRAM_DISABLE_NOTIFICATION", false),
			Timeout:             time.Duration(env.Int("TELEGRAM_TIMEOUT", 30)) * time.Second,
			ConnectTimeout:      time.Duration(env.Int("TELEGRAM_CONNECT_TIMEOUT", 10)) * time.Second,
			RetryTimes:          env.Int("TELEGRAM_RETRY_TIMES", 3),
			RetrySleep:          time.Duration(env.Int("TELEGRAM_RETRY_SLEEP_MS", 1000)) * time.Millisecond,
			Proxy:               env.String("TELEGRAM_PROXY", ""),
		},
		BaseURL: env.String("TELEGRAM_API_URL", ""),
		Logging: env.Bool("TELEGRAM_LOGGING", false),
	}
}
