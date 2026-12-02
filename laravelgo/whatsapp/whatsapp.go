// Package whatsapp sends Laravel Go notifications as WhatsApp messages through
// the WhatsApp Business Cloud API.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/whatsapp: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "whatsapp" notification channel. It is a community package, not an official
// Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{whatsapp.New()},
//
// then reach the client from any context with [From], or send a [Message]
// through the channel by adding it to a notification's Channels.
//
// Incoming notifications (messages and delivery statuses) are handled with
// [WebhookVerify] and [WebhookReceive], which you register on a route yourself.
package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/whatsapp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// ChannelName is the name of the notification channel. Queued jobs record it,
// so it must not change.
const ChannelName = "whatsapp"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the WhatsApp Cloud API client.
	Client = core.Client
	// Message is one WhatsApp message (text or template). It round-trips
	// through JSON and has Validate.
	Message = core.Message
	// Template names an approved template message.
	Template = core.Template
	// Component is one header, body or button object of a template.
	Component = core.Component
	// SendReceipt is Meta's answer to an accepted message.
	SendReceipt = core.SendReceipt
	// APIError is Meta refusing a request.
	APIError = core.APIError
)

// Webhook types of the core module, re-exported for the callback of
// [WebhookReceive].
type (
	// Webhook is a notification Meta posts to the webhook URL.
	Webhook = core.Webhook
	// WebhookEntry is one WhatsApp Business Account's part of a notification.
	WebhookEntry = core.WebhookEntry
	// WebhookChange is one changed field, usually "messages".
	WebhookChange = core.WebhookChange
	// WebhookValue is the payload of a change.
	WebhookValue = core.WebhookValue
	// WebhookMetadata identifies the business phone number of a change.
	WebhookMetadata = core.WebhookMetadata
	// WebhookContact is the profile of a customer.
	WebhookContact = core.WebhookContact
	// WebhookMessage is one inbound message.
	WebhookMessage = core.WebhookMessage
	// WebhookStatus is a delivery update for a message you sent.
	WebhookStatus = core.WebhookStatus
	// WebhookError is an error object of a notification.
	WebhookError = core.WebhookError
	// WebhookConfig holds the secrets of the webhook handler.
	WebhookConfig = core.WebhookConfig
	// WebhookOption customizes the webhook handler.
	WebhookOption = core.WebhookOption
	// InboundMessage is an inbound message with its phone number and contact name.
	InboundMessage = core.InboundMessage
	// StatusUpdate is a delivery update with its phone number.
	StatusUpdate = core.StatusUpdate
	// TextContent is the body of a text message.
	TextContent = core.TextContent
	// MediaContent describes an image, document, audio, video or sticker.
	MediaContent = core.MediaContent
	// LocationContent is a shared location.
	LocationContent = core.LocationContent
	// ButtonContent is a tap on a quick reply button of a template.
	ButtonContent = core.ButtonContent
	// InteractiveContent is a reply to an interactive message.
	InteractiveContent = core.InteractiveContent
	// InteractiveReply is the button or list row the customer chose.
	InteractiveReply = core.InteractiveReply
	// ReactionContent is an emoji reaction to a message.
	ReactionContent = core.ReactionContent
	// MessageContext links a message to another one.
	MessageContext = core.MessageContext
	// Conversation is the conversation a status belongs to.
	Conversation = core.Conversation
	// Pricing is the pricing information of a status.
	Pricing = core.Pricing
)

// SignatureHeader is the request header that carries Meta's HMAC of the body.
const SignatureHeader = core.SignatureHeader

// DefaultMaxWebhookBytes is the largest notification body read by default.
const DefaultMaxWebhookBytes = core.DefaultMaxWebhookBytes

// Delivery states of a [StatusUpdate].
const (
	// StatusSent means the message left WhatsApp's servers.
	StatusSent = core.StatusSent
	// StatusDelivered means the message reached the recipient's device.
	StatusDelivered = core.StatusDelivered
	// StatusRead means the recipient read the message.
	StatusRead = core.StatusRead
	// StatusFailed means the message could not be delivered.
	StatusFailed = core.StatusFailed
)

// ParseWebhook decodes a notification body. See the core module.
func ParseWebhook(body []byte) (Webhook, error) { return core.ParseWebhook(body) }

// VerifySignature checks an X-Hub-Signature-256 header against the raw body.
func VerifySignature(body []byte, header, appSecret string) error {
	return core.VerifySignature(body, header, appSecret)
}

// VerifyChallenge answers Meta's verification handshake from the query string.
func VerifyChallenge(query url.Values, verifyToken string) (string, error) {
	return core.VerifyChallenge(query, verifyToken)
}

// WithMaxBodyBytes sets the largest notification body [WebhookReceive] reads.
func WithMaxBodyBytes(n int64) WebhookOption { return core.WithMaxBodyBytes(n) }

// WithWebhookLogger makes the webhook handlers log refused requests.
func WithWebhookLogger(l *slog.Logger) WebhookOption { return core.WithWebhookLogger(l) }

// MaxTextChars is WhatsApp's limit for a text message body.
const MaxTextChars = core.MaxTextChars

// NewTextMessage returns a text message with link previews on.
func NewTextMessage(text string) Message { return core.NewTextMessage(text) }

// NewTemplateMessage returns an approved template message.
func NewTemplateMessage(name, language string, components ...Component) Message {
	return core.NewTemplateMessage(name, language, components...)
}

// BodyComponent builds a template body component with text parameters.
func BodyComponent(texts ...string) Component { return core.BodyComponent(texts...) }

// Local errors and category sentinels of the core module, for errors.Is. For a
// specific Meta code use errors.Is(err, &whatsapp.APIError{Code: 131030}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingToken means the access token is empty.
	ErrMissingToken = core.ErrMissingToken
	// ErrMissingPhoneNumberID means the phone number id is empty.
	ErrMissingPhoneNumberID = core.ErrMissingPhoneNumberID
	// ErrMissingRecipient means no recipient could be resolved.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrEmptyMessage means the message has neither text nor a template.
	ErrEmptyMessage = core.ErrEmptyMessage
	// ErrMessageTooLong means the text exceeds MaxTextChars.
	ErrMessageTooLong = core.ErrMessageTooLong
	// ErrInvalidTemplate means a template has no name or no language.
	ErrInvalidTemplate = core.ErrInvalidTemplate
	// ErrInvalidMedia means a media message has no link.
	ErrInvalidMedia = core.ErrInvalidMedia
	// ErrMissingVerifyToken means WHATSAPP_VERIFY_TOKEN is empty.
	ErrMissingVerifyToken = core.ErrMissingVerifyToken
	// ErrInvalidVerifyToken means the handshake token does not match.
	ErrInvalidVerifyToken = core.ErrInvalidVerifyToken
	// ErrInvalidVerifyRequest means the handshake query is malformed.
	ErrInvalidVerifyRequest = core.ErrInvalidVerifyRequest
	// ErrMissingAppSecret means WHATSAPP_APP_SECRET is empty.
	ErrMissingAppSecret = core.ErrMissingAppSecret
	// ErrInvalidSignature means the X-Hub-Signature-256 header is missing or wrong.
	ErrInvalidSignature = core.ErrInvalidSignature
	// ErrInvalidWebhook means the notification body cannot be parsed.
	ErrInvalidWebhook = core.ErrInvalidWebhook
	// ErrMissingMessageID means MarkAsRead was called without a message id.
	ErrMissingMessageID = core.ErrMissingMessageID
)

// Category sentinels matching groups of Meta error codes.
var (
	// ErrAuth matches an invalid or expired token (HTTP 401, codes 190, 401).
	ErrAuth = core.ErrAuth
	// ErrRateLimited matches HTTP 429 and codes 4, 80007, 130429, 429.
	ErrRateLimited = core.ErrRateLimited
	// ErrInvalidNumber matches code 131009.
	ErrInvalidNumber = core.ErrInvalidNumber
	// ErrNotOnWhatsApp matches code 131026.
	ErrNotOnWhatsApp = core.ErrNotOnWhatsApp
	// ErrRecipientNotAllowed matches code 131030.
	ErrRecipientNotAllowed = core.ErrRecipientNotAllowed
	// ErrOutsideWindow matches code 131047.
	ErrOutsideWindow = core.ErrOutsideWindow
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the Graph API base URL with version
	// (WHATSAPP_API_URL). Tests point it at an httptest server. Empty means
	// the public Graph API.
	BaseURL string
	// Logging logs one debug line per send through slog.Default
	// (WHATSAPP_LOGGING). Message texts are never logged.
	Logging bool
	// VerifyToken is the verify token typed in the Meta app dashboard
	// (WHATSAPP_VERIFY_TOKEN). Needed by [WebhookVerify]. Never logged.
	VerifyToken string
	// AppSecret is the Meta app secret that signs notifications
	// (WHATSAPP_APP_SECRET). Needed by [WebhookReceive]. Never logged.
	AppSecret string
}

// String redacts the access token, the verify token and the app secret.
func (c Config) String() string {
	return fmt.Sprintf("%s webhook:%s", c.Config.String(), core.WebhookConfig{VerifyToken: c.VerifyToken, AppSecret: c.AppSecret})
}

// GoString makes %#v redact the secrets too.
func (c Config) GoString() string { return c.String() }

// Notifiable is implemented by recipients that can receive WhatsApp messages.
// An empty number skips the channel for that recipient.
type Notifiable interface {
	// WhatsAppNumber returns the phone number in E.164 format, for example
	// +905551234567. It is sent to WhatsApp as given.
	WhatsAppNumber() string
}

// Package installs WhatsApp in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
	webhook   atomic.Pointer[core.WebhookConfig]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the WHATSAPP_* settings, applies the configure functions,
// builds the client and registers the package service and the "whatsapp"
// notification channel. It returns an error, which stops the application from
// starting, when the access token or phone number id is missing or a setting
// is invalid. It is safe to call more than once.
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
	p.webhook.Store(&core.WebhookConfig{VerifyToken: cfg.VerifyToken, AppSecret: cfg.AppSecret})

	app.Services(p)
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.WhatsAppNumber, p.send))

	return nil
}

// Client returns the WhatsApp client built by Register, or nil before that.
func (p *Package) Client() *Client { return p.client.Load() }

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// send delivers one message to one route. The message's own To wins over the
// notifiable's number, which wins over WHATSAPP_TO.
func (p *Package) send(ctx context.Context, route string, msg Message) error {
	client := p.Client()
	if client == nil {
		return errors.New("whatsapp: the package is not registered")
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
		switch {
		case errors.Is(err, core.ErrMissingToken):
			return nil, fmt.Errorf("%w (set WHATSAPP_ACCESS_TOKEN in your .env file)", err)
		case errors.Is(err, core.ErrMissingPhoneNumberID):
			return nil, fmt.Errorf("%w (set WHATSAPP_PHONE_NUMBER_ID in your .env file; find it in Meta Developers > WhatsApp > API Setup)", err)
		}

		return nil, err
	}

	return client, nil
}

func configFromEnv(env *config.Env) Config {
	// WHATSAPP_RETRY_TIMES=0 means "no retries"; in core.Config that is a
	// negative value, because zero selects the default.
	retries := env.Int("WHATSAPP_RETRY_TIMES", core.DefaultRetryTimes)
	if retries <= 0 {
		retries = -1
	}

	return Config{
		Config: core.Config{
			PhoneNumberID:  strings.TrimSpace(env.String("WHATSAPP_PHONE_NUMBER_ID", "")),
			AccessToken:    strings.TrimSpace(env.String("WHATSAPP_ACCESS_TOKEN", "")),
			To:             strings.TrimSpace(env.String("WHATSAPP_TO", "")),
			Timeout:        time.Duration(env.Int("WHATSAPP_TIMEOUT", 30)) * time.Second,
			ConnectTimeout: time.Duration(env.Int("WHATSAPP_CONNECT_TIMEOUT", 10)) * time.Second,
			RetryTimes:     retries,
			RetrySleep:     time.Duration(env.Int("WHATSAPP_RETRY_SLEEP_MS", 1000)) * time.Millisecond,
			Proxy:          env.String("WHATSAPP_PROXY", ""),
		},
		BaseURL:     env.String("WHATSAPP_API_URL", ""),
		Logging:     env.Bool("WHATSAPP_LOGGING", false),
		VerifyToken: strings.TrimSpace(env.String("WHATSAPP_VERIFY_TOKEN", "")),
		AppSecret:   strings.TrimSpace(env.String("WHATSAPP_APP_SECRET", "")),
	}
}
