// Package webpush sends Laravel Go notifications as Web Push messages to
// browsers, with VAPID authentication and encrypted payloads.
//
// It is the Laravel Go adapter of the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/webpush and the counterpart of the PHP
// package laravel-notification-channels/webpush. It reads the VAPID_* and
// WEBPUSH_* settings, registers the push_subscriptions migration, a service,
// the "webpush" and "webpush_declarative" notification channels and the
// webpush:vapid command. It is a community package, not an official Laravel
// package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{webpush.New()},
//
// store the browser's subscription with [UpdatePushSubscription], give the
// notifiable a WebPushRoute method that returns [RouteFor], and add a
// [Message] or a [DeclarativeMessage] to a notification's Channels.
package webpush

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/webpush"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/notification"
	"go.laravel.com/schema"
)

// Names of the notification channels. Queued jobs record them, so they must not change.
const (
	// ChannelName is the channel for [Message].
	ChannelName = "webpush"
	// DeclarativeChannelName is the channel for [DeclarativeMessage]. Laravel Go
	// picks a channel by the message's type, so each message type has its own.
	DeclarativeChannelName = "webpush_declarative"
)

// DefaultTable is the default name of the subscriptions table (WEBPUSH_DB_TABLE).
const DefaultTable = "push_subscriptions"

// EndpointMaxLength is the length of the endpoint column. Microsoft WNS and
// some other push services issue endpoints longer than 500 characters, so the
// PHP package widened the column to 1024 ASCII characters.
const EndpointMaxLength = 1024

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the Web Push client.
	Client = core.Client
	// Message is a notification for a service worker (WebPushMessage in PHP).
	Message = core.Message
	// Action is an action button of a Message.
	Action = core.Action
	// DeclarativeMessage is a Declarative Web Push message (DeclarativeWebPushMessage in PHP).
	DeclarativeMessage = core.DeclarativeMessage
	// DeclarativeAction is an action button of a DeclarativeMessage.
	DeclarativeAction = core.DeclarativeAction
	// Options are the delivery options of a message: TTL, urgency, topic and content type.
	Options = core.Options
	// Urgency is the Urgency header.
	Urgency = core.Urgency
	// Payload is either message type.
	Payload = core.Payload
	// Subscription is a browser's push subscription as the core client sends to it.
	Subscription = core.Subscription
	// Report is the outcome of sending to one subscription.
	Report = core.Report
	// APIError is a push service refusing a message.
	APIError = core.APIError
	// VAPIDKeys is a VAPID key pair.
	VAPIDKeys = core.VAPIDKeys
	// Padding is the automatic padding setting.
	Padding = core.Padding
	// ContentEncoding is the content coding a subscription asks for.
	ContentEncoding = core.ContentEncoding
)

// NewMessage returns an empty message to chain With methods on.
func NewMessage() Message { return core.NewMessage() }

// NewDeclarativeMessage returns an empty declarative message.
func NewDeclarativeMessage() DeclarativeMessage { return core.NewDeclarativeMessage() }

// Urgencies, content codings and local errors of the core module.
const (
	UrgencyVeryLow = core.UrgencyVeryLow
	UrgencyLow     = core.UrgencyLow
	UrgencyNormal  = core.UrgencyNormal
	UrgencyHigh    = core.UrgencyHigh

	AES128GCM = core.AES128GCM
	AESGCM    = core.AESGCM

	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingVAPIDKeys means VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY (or VAPID_PEM_FILE) are not set.
	ErrMissingVAPIDKeys = core.ErrMissingVAPIDKeys
	// ErrInvalidVAPIDKeys means the VAPID keys are unusable.
	ErrInvalidVAPIDKeys = core.ErrInvalidVAPIDKeys
	// ErrInvalidSubject means VAPID_SUBJECT (or APP_URL) is not a URL or a mailto: address.
	ErrInvalidSubject = core.ErrInvalidSubject
	// ErrInvalidSubscription means a stored subscription is unusable.
	ErrInvalidSubscription = core.ErrInvalidSubscription
	// ErrUnsupportedEncoding means a subscription asks for an unknown content
	// coding. Legacy aesgcm subscriptions are accepted and sent as aes128gcm.
	ErrUnsupportedEncoding = core.ErrUnsupportedEncoding
	// ErrPayloadTooLarge means the message does not fit one push record.
	ErrPayloadTooLarge = core.ErrPayloadTooLarge
	// ErrTitleRequired means a declarative message has no title.
	ErrTitleRequired = core.ErrTitleRequired
	// ErrNavigateRequired means a declarative message has no navigate URL.
	ErrNavigateRequired = core.ErrNavigateRequired
)

// ErrExpired matches errors of subscriptions the push service reported gone (404 or 410).
var ErrExpired = core.ErrExpired

// Config is the package's settings, read from the environment by Register.
// The embedded core.Config holds the VAPID settings.
type Config struct {
	core.Config

	// Table is the subscriptions table (WEBPUSH_DB_TABLE, default push_subscriptions).
	Table string
	// Connection is the database connection of the table (WEBPUSH_DB_CONNECTION);
	// empty means the default connection.
	Connection string
	// EnvFile is the .env file webpush:vapid writes, <APP_BASE_PATH>/.env by default.
	EnvFile string
}

// NotificationSent is dispatched for every subscription the push service
// accepted a message for (NotificationSent in PHP).
type NotificationSent struct {
	// Channel is "webpush" or "webpush_declarative".
	Channel string
	// Subscription is the stored subscription.
	Subscription PushSubscription
	// Report is the push service's answer.
	Report Report
	// Message is the Message or DeclarativeMessage that was sent.
	Message Payload
}

// NotificationFailed is dispatched for every subscription a message could not
// be delivered to (NotificationFailed in PHP). When Report.Expired() is true
// the subscription was already deleted.
type NotificationFailed struct {
	// Channel is "webpush" or "webpush_declarative".
	Channel string
	// Subscription is the stored subscription.
	Subscription PushSubscription
	// Report is the push service's answer; Report.Err says what went wrong.
	Report Report
	// Message is the Message or DeclarativeMessage that was not delivered.
	Message Payload
}

// state is what Register builds. A client error is kept, not returned, so an
// application without VAPID keys still starts and can run webpush:vapid.
type state struct {
	cfg       Config
	client    *core.Client
	clientErr error
}

// Package installs Web Push in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Register reads the settings, builds the client and registers the service,
// the migration, the notification channels and the webpush:vapid command.
//
// Missing or invalid VAPID settings do not stop the application, as in the
// PHP package: they fail each send with ErrMissingVAPIDKeys,
// ErrInvalidVAPIDKeys or ErrInvalidSubject, and `webpush:vapid` can still run
// to create the keys. An invalid WEBPUSH_AUTOMATIC_PADDING or table name stops
// the application. Register is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env(), app.Config())
	for _, change := range p.configure {
		change(&cfg)
	}
	if cfg.Table == "" {
		cfg.Table = DefaultTable
	}
	if !identifier.MatchString(cfg.Table) {
		return fmt.Errorf("webpush: %q is not a valid table name (WEBPUSH_DB_TABLE)", cfg.Table)
	}
	if cfg.PEMFile != "" && !filepath.IsAbs(cfg.PEMFile) && app.Config() != nil {
		cfg.PEMFile = filepath.Join(app.Config().App.BasePath, cfg.PEMFile)
	}

	s := &state{cfg: cfg}
	s.client, s.clientErr = core.New(cfg.Config)
	p.state.Store(s)

	app.Services(p)
	app.Migrations(Migration(cfg.Table, cfg.Connection))
	app.Commands(&vapidCommand{p: p})
	app.NotificationChannels(
		notification.NewChannel(ChannelName, Notifiable.WebPushRoute, func(ctx context.Context, route Route, msg Message) error {
			return p.send(ctx, ChannelName, route, msg)
		}),
		notification.NewChannel(DeclarativeChannelName, Notifiable.WebPushRoute, func(ctx context.Context, route Route, msg DeclarativeMessage) error {
			return p.send(ctx, DeclarativeChannelName, route, msg)
		}),
	)

	return nil
}

func configFromEnv(env *config.Env, app *config.Config) Config {
	var appURL, base string
	if app != nil {
		appURL, base = app.App.URL, app.App.BasePath
	}

	cfg := Config{
		Config: core.Config{
			Subject:    env.String("VAPID_SUBJECT", appURL),
			PublicKey:  strings.TrimSpace(env.String("VAPID_PUBLIC_KEY", "")),
			PrivateKey: strings.TrimSpace(env.String("VAPID_PRIVATE_KEY", "")),
			PEMFile:    env.String("VAPID_PEM_FILE", ""),
			Padding:    env.Value("WEBPUSH_AUTOMATIC_PADDING", core.PadCompat, core.ParsePadding),
		},
		Table:      strings.TrimSpace(env.String("WEBPUSH_DB_TABLE", DefaultTable)),
		Connection: strings.TrimSpace(env.String("WEBPUSH_DB_CONNECTION", "")),
	}
	if base != "" {
		cfg.EnvFile = filepath.Join(base, ".env")
	}

	return cfg
}

// From returns the package installed in ctx's application. Like
// laravel.ServicesOf it panics when the application did not list the package.
func From(ctx context.Context) *Package { return laravel.ServicesOf[*Package](ctx) }

// Config returns the settings Register ended up with, or the zero Config
// before that. Its String method redacts the private key.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// Client returns the Web Push client, or the error that kept Register from
// building it, such as ErrMissingVAPIDKeys.
func (p *Package) Client() (*Client, error) {
	s := p.state.Load()
	if s == nil {
		return nil, errors.New("webpush: the package is not registered")
	}
	if s.clientErr != nil {
		return nil, fmt.Errorf("%w (check VAPID_SUBJECT, VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, or run webpush:vapid)", s.clientErr)
	}

	return s.client, nil
}

// PublicKey returns the VAPID public key for the browser's
// applicationServerKey, or "" when no usable key is configured.
func (p *Package) PublicKey() string {
	if client, err := p.Client(); err == nil {
		return client.Keys().PublicKey()
	}

	return ""
}

// conn returns ctx bound to the configured connection.
func (s *state) conn(ctx context.Context) context.Context {
	if s.cfg.Connection != "" {
		return db.Connection(ctx, s.cfg.Connection)
	}

	return ctx
}

// send delivers one message to every subscription of the route. A failing
// subscription never fails the delivery: it dispatches NotificationFailed,
// and an expired one is deleted. Only a missing client or a database error
// fails the send.
func (p *Package) send(ctx context.Context, channel string, route Route, msg Payload) error {
	s := p.state.Load()
	if s == nil {
		return errors.New("webpush: the package is not registered")
	}

	subs, err := subscriptionsOf(ctx, s, route)
	if err != nil || len(subs) == 0 {
		return err
	}
	client, err := p.Client()
	if err != nil {
		return err
	}
	payload, err := msg.Payload()
	if err != nil {
		return err
	}

	targets := make([]core.Subscription, len(subs))
	for i, sub := range subs {
		targets[i] = sub.Subscription()
	}

	for i, report := range client.SendMany(ctx, targets, payload, msg.PushOptions()) {
		if report.Success() {
			p.dispatch(ctx, NotificationSent{Channel: channel, Subscription: subs[i], Report: *report, Message: msg})
			continue
		}
		if report.Expired() {
			if _, err := db.Table(s.cfg.Table).WhereEq("id", subs[i].ID).Delete(s.conn(ctx)); err != nil {
				slog.WarnContext(ctx, "[webpush] could not delete an expired subscription", "id", subs[i].ID, "error", err)
			}
		}
		p.dispatch(ctx, NotificationFailed{Channel: channel, Subscription: subs[i], Report: *report, Message: msg})
	}

	return nil
}

// dispatch fires an event. A failing listener is logged and never fails the
// delivery, because a queued retry would send to the other browsers again.
func (p *Package) dispatch(ctx context.Context, e any) {
	if err := event.Dispatch(ctx, e); err != nil {
		slog.WarnContext(ctx, "[webpush] an event listener failed", "event", fmt.Sprintf("%T", e), "error", err)
	}
}

// Migration returns the migration that creates the subscriptions table, the
// same layout as the PHP package: id, subscribable_type and subscribable_id
// (indexed), endpoint (unique, 1024 ASCII characters), public_key, auth_token,
// content_encoding and timestamps. Register adds it with the configured table;
// call it yourself only when you register migrations by hand.
func Migration(table, connection string) db.Migration {
	if table == "" {
		table = DefaultTable
	}

	return db.Migration{Name: "2026_12_09_000000_create_push_subscriptions_table", Run: func(ctx context.Context) error {
		if connection != "" {
			ctx = db.Connection(ctx, connection)
		}

		return schema.Create(ctx, table, func(t *db.Blueprint) {
			t.ID()
			t.Morphs("subscribable")
			t.String("endpoint").Length(EndpointMaxLength).Charset("ascii").Unique()
			t.String("public_key").Nullable()
			t.String("auth_token").Nullable()
			t.String("content_encoding").Nullable()
			t.Timestamps()
		})
	}}
}
