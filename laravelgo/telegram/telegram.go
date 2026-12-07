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
// through the channel by adding it to a notification's Channels. To receive
// updates, set TELEGRAM_WEBHOOK_SECRET and register [Webhook] as a route.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/telegram"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
	"go.laravel.com/web"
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
	// Update is one incoming update received through the webhook.
	Update = core.Update
	// UpdateKind names which field of an Update is set.
	UpdateKind = core.UpdateKind
	// IncomingMessage is a message received from Telegram (the outgoing one is Message).
	IncomingMessage = core.IncomingMessage
	// User is a Telegram user or bot.
	User = core.User
	// Chat is a private chat, group, supergroup or channel.
	Chat = core.Chat
	// MessageEntity is a piece of special text, such as a bot command.
	MessageEntity = core.MessageEntity
	// PhotoSize is one size of a received photo.
	PhotoSize = core.PhotoSize
	// Document is a received file.
	Document = core.Document
	// CallbackQuery is the press of an inline callback button.
	CallbackQuery = core.CallbackQuery
	// ChatMemberUpdated is a change of a chat member's status.
	ChatMemberUpdated = core.ChatMemberUpdated
	// ChatMember is a member's user and status.
	ChatMember = core.ChatMember
	// WebhookConfig is the setWebhook request.
	WebhookConfig = core.WebhookConfig
	// WebhookInfo is the getWebhookInfo answer.
	WebhookInfo = core.WebhookInfo
	// CallbackAnswer is the answerCallbackQuery request.
	CallbackAnswer = core.CallbackAnswer
	// WebhookOption customizes Webhook.
	WebhookOption = core.WebhookOption
	// APIResponse is the whole Bot API answer returned by Client.RequestRaw.
	APIResponse = core.APIResponse
	// ResponseParameters is the parameters object of a failed Bot API answer.
	ResponseParameters = core.ResponseParameters
)

// Update kinds.
const (
	// UpdateUnknown is an update type the package does not model.
	UpdateUnknown = core.UpdateUnknown
	// UpdateMessage is a new message.
	UpdateMessage = core.UpdateMessage
	// UpdateEditedMessage is an edited message.
	UpdateEditedMessage = core.UpdateEditedMessage
	// UpdateChannelPost is a new channel post.
	UpdateChannelPost = core.UpdateChannelPost
	// UpdateEditedChannelPost is an edited channel post.
	UpdateEditedChannelPost = core.UpdateEditedChannelPost
	// UpdateCallbackQuery is an inline callback button press.
	UpdateCallbackQuery = core.UpdateCallbackQuery
	// UpdateMyChatMember is a change of the bot's own membership of a chat.
	UpdateMyChatMember = core.UpdateMyChatMember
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
	// WithMaxBodyBytes sets the largest accepted webhook body (default 1 MiB).
	WithMaxBodyBytes = core.WithMaxBodyBytes
	// WithInvalidSecretStatus sets the status for a missing or wrong secret token (default 401; 400 to 599 only).
	WithInvalidSecretStatus = core.WithInvalidSecretStatus
	// WithInvalidSecretJSON answers a missing or wrong secret token with a JSON body.
	WithInvalidSecretJSON = core.WithInvalidSecretJSON
	// WithOKJSON gives the 200 answers a JSON body.
	WithOKJSON = core.WithOKJSON
	// WithAcknowledgeFailures answers 200 once the secret is right, whatever happens next (logged, not retried).
	WithAcknowledgeFailures = core.WithAcknowledgeFailures
	// WithWebhookLogger sets the logger for failures that WithAcknowledgeFailures swallows (default slog.Default).
	WithWebhookLogger = core.WithWebhookLogger
	// VerifySecretToken checks a request's secret token header in constant time.
	VerifySecretToken = core.VerifySecretToken
	// ParseUpdate decodes one update from a reader, with a size limit.
	ParseUpdate = core.ParseUpdate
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
	// ErrMissingSecret means TELEGRAM_WEBHOOK_SECRET is not set, so the webhook refuses to run.
	ErrMissingSecret = core.ErrMissingSecret
	// ErrInvalidSecretToken means the secret token header is missing or wrong.
	ErrInvalidSecretToken = core.ErrInvalidSecretToken
	// ErrInvalidSecret means a secret token Telegram would refuse.
	ErrInvalidSecret = core.ErrInvalidSecret
	// ErrMissingWebhookURL means SetWebhook was called without a URL.
	ErrMissingWebhookURL = core.ErrMissingWebhookURL
	// ErrMissingCallbackID means AnswerCallbackQuery had no callback query id.
	ErrMissingCallbackID = core.ErrMissingCallbackID
	// ErrInvalidUpdate means a body that is not a Telegram update.
	ErrInvalidUpdate = core.ErrInvalidUpdate
	// ErrBodyTooLarge means an update body over the size limit.
	ErrBodyTooLarge = core.ErrBodyTooLarge
)

// SecretTokenHeader is the request header carrying the webhook secret token.
const SecretTokenHeader = core.SecretTokenHeader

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
	// WebhookSecret is the secret token Telegram sends with every webhook
	// update (TELEGRAM_WEBHOOK_SECRET). Webhook refuses to serve without it.
	// Pass the same value in WebhookConfig.SecretToken to SetWebhook.
	WebhookSecret string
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
	secret    atomic.Pointer[string]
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
	if cfg.WebhookSecret != "" {
		if err := (core.WebhookConfig{URL: "-", SecretToken: cfg.WebhookSecret}).Validate(); err != nil {
			return fmt.Errorf("%w: TELEGRAM_WEBHOOK_SECRET: %w", core.ErrInvalidConfig, err)
		}
	}
	p.client.Store(client)
	p.secret.Store(&cfg.WebhookSecret)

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

// WebhookSecret returns the secret token read from TELEGRAM_WEBHOOK_SECRET, or
// "" when none is set or before Register.
func (p *Package) WebhookSecret() string {
	if s := p.secret.Load(); s != nil {
		return *s
	}

	return ""
}

// Webhook returns a route handler for Telegram's webhook calls, using the
// secret from TELEGRAM_WEBHOOK_SECRET. It answers 405 to anything but POST, 401
// for a missing or wrong secret token header, 413 for an oversize body, 400 for
// a body that is not an update, 500 when fn returns an error (Telegram then
// redelivers the update, so make fn idempotent) and 200 otherwise. fn gets the
// request context, so [From] works inside it.
//
// Without a secret every request gets 500 and fn is never called. Register the
// route in routes/api.go, or in a Bare route function, which have no CSRF check;
// the package does not register a route itself. Like laravel.ServicesOf, it
// panics when the application did not install the package.
//
// The answers are configurable with [WithInvalidSecretStatus],
// [WithInvalidSecretJSON], [WithOKJSON] and [WithAcknowledgeFailures]; see the
// core module's NewWebhookHandler. A panic in fn is not recovered.
//
// Laravel Go reads and parses a JSON request body before a route function runs,
// so with a route registered by a verb method (route.Post) a body that is not
// JSON gets the framework's 400 before the secret token is looked at. To check
// the secret first, mount [WebhookHandler] with route.Handle instead.
func Webhook(fn func(ctx context.Context, u Update) error, opts ...WebhookOption) func(r *web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		secret := laravel.ServicesOf[*Package](r).WebhookSecret()

		return web.WrapHandler(core.NewWebhookHandler(secret, fn, opts...))(r)
	}
}

// WebhookHandler is Webhook as a standard http.Handler, for routing.Router.Handle.
// Laravel Go does not parse the body of such a route, so the secret token is
// checked before the body is read: a caller without the secret gets the secret
// answer (401 or WithInvalidSecretStatus) whatever it sends.
//
//	route.Handle("POST /telegram/webhook", telegram.WebhookHandler(bot.HandleUpdate))
//
// It behaves like Webhook otherwise, panics the same way when the application
// did not install the package, and answers 405 to a method the pattern lets through.
func WebhookHandler(fn func(ctx context.Context, u Update) error, opts ...WebhookOption) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := laravel.ServicesOf[*Package](r.Context()).WebhookSecret()

		core.NewWebhookHandler(secret, fn, opts...).ServeHTTP(w, r)
	})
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

		WebhookSecret: env.String("TELEGRAM_WEBHOOK_SECRET", ""),
	}
}
