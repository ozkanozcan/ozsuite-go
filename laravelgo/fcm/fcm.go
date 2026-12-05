// Package fcm sends Laravel Go notifications as Firebase Cloud Messaging push
// messages.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/fcm: it reads the settings from the
// environment, builds the client of each Firebase project, registers them as a
// service and adds the "fcm" (device tokens) and "fcm_topic" (topics and
// conditions) notification channels. When FCM refuses a target, the channels
// dispatch a [NotificationFailed] event, the counterpart of Laravel's
// NotificationFailed event. It is a community package, not an official Laravel
// package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{fcm.New()},
//
// then reach the client from any context with [From], or send a [Message] or a
// [TopicMessage] through the channels by adding it to a notification's Channels.
package fcm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/fcm"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/event"
	"go.laravel.com/notification"
)

// Names of the notification channels. Queued jobs record them, so they must not change.
const (
	// ChannelName is the channel for device tokens, with one request per token.
	ChannelName = "fcm"
	// TopicChannelName is the channel for topics and conditions.
	TopicChannelName = "fcm_topic"
)

// MessageRoute is the route that tells the topic channel to use the Topic or
// Condition set on the message itself. It is not a valid topic name.
const MessageRoute = "@message"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the FCM HTTP v1 client of one Firebase project.
	Client = core.Client
	// Message is one FCM message for device tokens. It round-trips through JSON
	// and has Validate.
	Message = core.Message
	// Notification is the display part of a message: title, body and image.
	Notification = core.Notification
	// Target is the token, topic or condition a message went to.
	Target = core.Target
	// SendReport is the outcome of sending one message to one target.
	SendReport = core.SendReport
	// MulticastReport holds the per-token results of a multicast.
	MulticastReport = core.MulticastReport
	// APIError is FCM refusing a request with an error code.
	APIError = core.APIError
	// AuthError is Google's OAuth2 token endpoint refusing the service account assertion.
	AuthError = core.AuthError
	// ErrorCode is an errorCode of the FCM HTTP v1 API.
	ErrorCode = core.ErrorCode
)

// NewMessage returns an empty message to chain With methods on.
func NewMessage() Message { return core.NewMessage() }

// TopicMessage is a message for the topic channel: it goes to a topic or a
// condition instead of device tokens. Laravel Go picks the channel by the
// message's type, which is why it is a type of its own. Use [ForTopic] to
// build one.
type TopicMessage struct {
	Message
}

// ForTopic returns a [TopicMessage] with the content of msg.
func ForTopic(msg Message) TopicMessage { return TopicMessage{Message: msg} }

// Route joins device tokens into a route for an on-demand notification:
//
//	notification.Routes{fcm.ChannelName: fcm.Route(tokens...)}
func Route(tokens ...string) string { return joinRoute(tokens) }

// Local errors and error codes of the core module, for errors.Is. For a
// specific code use errors.Is(err, &fcm.APIError{Code: fcm.CodeUnregistered}).
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingCredentials means no service account key is configured.
	ErrMissingCredentials = core.ErrMissingCredentials
	// ErrInvalidCredentials means the service account key cannot be read or used to sign.
	ErrInvalidCredentials = core.ErrInvalidCredentials
	// ErrMissingTarget means the message has no token, topic or condition.
	ErrMissingTarget = core.ErrMissingTarget
	// ErrEmptyMessage means the message has no notification, data or custom payload.
	ErrEmptyMessage = core.ErrEmptyMessage

	// CodeUnregistered is UNREGISTERED: the token is dead.
	CodeUnregistered = core.CodeUnregistered
	// CodeInvalidArgument is INVALID_ARGUMENT.
	CodeInvalidArgument = core.CodeInvalidArgument
	// CodeQuotaExceeded is QUOTA_EXCEEDED.
	CodeQuotaExceeded = core.CodeQuotaExceeded
	// CodeUnavailable is UNAVAILABLE.
	CodeUnavailable = core.CodeUnavailable
	// CodeInternal is INTERNAL.
	CodeInternal = core.CodeInternal
)

// Category sentinels matching FCM error codes.
var (
	// ErrUnregistered matches UNREGISTERED.
	ErrUnregistered = core.ErrUnregistered
	// ErrInvalidArgument matches INVALID_ARGUMENT.
	ErrInvalidArgument = core.ErrInvalidArgument
	// ErrQuotaExceeded matches QUOTA_EXCEEDED.
	ErrQuotaExceeded = core.ErrQuotaExceeded
	// ErrUnavailable matches UNAVAILABLE.
	ErrUnavailable = core.ErrUnavailable
	// ErrInternal matches INTERNAL.
	ErrInternal = core.ErrInternal
	// ErrSenderIDMismatch matches SENDER_ID_MISMATCH.
	ErrSenderIDMismatch = core.ErrSenderIDMismatch
	// ErrThirdPartyAuth matches THIRD_PARTY_AUTH_ERROR.
	ErrThirdPartyAuth = core.ErrThirdPartyAuth
	// ErrThirdPartyPermissionDenied matches THIRD_PARTY_PERMISSION_DENIED.
	ErrThirdPartyPermissionDenied = core.ErrThirdPartyPermissionDenied
)

// NotificationFailed is dispatched once for every target FCM refused, like
// Laravel's NotificationFailed event with its report. Listen for it with
// laravel.Listen to delete dead device tokens:
//
//	laravel.Listen(func(ctx context.Context, e fcm.NotificationFailed) error {
//		if e.Report.HasInvalidToken() {
//			return tokens.Delete(ctx, e.Report.Target.Value)
//		}
//		return nil
//	})
//
// The channel still finishes successfully, as in PHP, so one dead token never
// fails a notification that reached other devices. Laravel Go passes only the
// route and the message to a channel, so the event does not carry the
// notifiable; delete by token.
type NotificationFailed struct {
	// Channel is the channel that sent the message, "fcm" or "fcm_topic".
	Channel string
	// Project is the name of the project the message went through, empty for the default project.
	Project string
	// Report is the failed result for one target.
	Report SendReport
}

// Config is the package's settings, read from the environment by Register. The
// embedded core.Config holds the default project.
type Config struct {
	core.Config

	// Projects are the named projects (FCM_PROJECTS and the FCM_<NAME>_* variables).
	// A message picks one with its Project field. They share the HTTP settings of the default project.
	Projects map[string]core.Config
	// BaseURL overrides the API base URL (FCM_API_URL). Tests point it at an
	// httptest server. Empty means the public FCM API.
	BaseURL string
	// TokenURL overrides the OAuth2 token endpoint (FCM_TOKEN_URL). Empty means
	// the token_uri of each key file.
	TokenURL string
	// Logging logs one debug line per request through slog.Default (FCM_LOGGING).
	// Device tokens and message contents are never logged.
	Logging bool
}

// Notifiable is implemented by recipients that can receive push messages on
// their devices (routeNotificationForFcm in PHP). An empty result skips the
// channel for that recipient.
type Notifiable interface {
	// FCMTokens returns the recipient's device registration tokens. Several
	// tokens are sent as a multicast.
	FCMTokens() []string
}

// TopicNotifiable is implemented by recipients that receive messages through a
// topic. Return [MessageRoute] to use the Topic or Condition of the message,
// and an empty string to skip the channel. For one-off topics use an
// on-demand notification with notification.Routes{fcm.TopicChannelName: "news"}.
type TopicNotifiable interface {
	// FCMTopic returns the topic, [MessageRoute] or "".
	FCMTopic() string
}

// state is what Register builds: the settings and a client per project. The
// default project is stored under the empty name.
type state struct {
	cfg     Config
	clients map[string]*core.Client
}

// Package installs FCM in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the clients are built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the FCM_* settings, applies the configure functions, builds a
// client per project and registers the package service and the notification
// channels. It returns an error, which stops the application from starting,
// when no project has credentials or a setting or key is invalid. It is safe
// to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	// An invalid value is recorded by the env reader; the framework reports it at startup.
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	clients := map[string]*core.Client{}
	if cfg.CredentialsFile != "" || cfg.CredentialsJSON != "" {
		client, err := buildClient(cfg, cfg.Config)
		if err != nil {
			return err
		}
		clients[""] = client
	}
	for name, project := range cfg.Projects {
		client, err := buildClient(cfg, shared(cfg.Config, project))
		if err != nil {
			return fmt.Errorf("fcm project %q: %w", name, err)
		}
		clients[name] = client
	}
	if len(clients) == 0 {
		return fmt.Errorf("%w (set FCM_CREDENTIALS or FCM_CREDENTIALS_JSON in your .env file)", core.ErrMissingCredentials)
	}

	p.state.Store(&state{cfg: cfg, clients: clients})

	app.Services(p)
	app.NotificationChannels(
		notification.NewChannel(ChannelName, func(n Notifiable) string { return joinRoute(n.FCMTokens()) }, p.send),
		notification.NewChannel(TopicChannelName, TopicNotifiable.FCMTopic, p.sendTopic),
	)

	return nil
}

// Client returns the default project's client built by Register, or nil
// before that and when only named projects are configured.
func (p *Package) Client() *Client { return p.Project("") }

// Project returns the client of a named project, or of the default project
// for the empty name. It returns nil when there is none.
func (p *Package) Project(name string) *Client {
	if s := p.state.Load(); s != nil {
		return s.clients[name]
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

// From returns the default client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package. The result is nil only when just named projects are configured.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// FromProject returns the client of a named project, or nil when there is none.
func FromProject(ctx context.Context, name string) *Client {
	return laravel.ServicesOf[*Package](ctx).Project(name)
}

func (p *Package) client(name string) (*core.Client, error) {
	s := p.state.Load()
	if s == nil {
		return nil, errors.New("fcm: the package is not registered")
	}
	client := s.clients[name]
	switch {
	case client == nil && name == "":
		return nil, fmt.Errorf("%w (set FCM_CREDENTIALS or FCM_CREDENTIALS_JSON)", core.ErrMissingCredentials)
	case client == nil:
		return nil, fmt.Errorf("%w: the FCM project %q is not configured", core.ErrInvalidConfig, name)
	}

	return client, nil
}

// send delivers one message to the device tokens of one route, one request per token.
func (p *Package) send(ctx context.Context, route string, msg Message) error {
	tokens := splitRoute(route)
	if len(tokens) == 0 {
		return nil
	}

	client, err := p.client(msg.Project)
	if err != nil {
		return err
	}
	report, err := client.SendMulticast(ctx, msg, tokens)
	if err != nil {
		return err
	}

	for _, failed := range report.Failures() {
		p.failed(ctx, ChannelName, msg.Project, failed)
	}

	return nil
}

// sendTopic delivers one message to a topic or a condition. The route wins over
// the message's own target.
func (p *Package) sendTopic(ctx context.Context, route string, msg TopicMessage) error {
	var target Target
	switch {
	case route != MessageRoute:
		target = Target{Kind: core.KindTopic, Value: route}
	case msg.Topic != "":
		target = Target{Kind: core.KindTopic, Value: msg.Topic}
	case msg.Condition != "":
		target = Target{Kind: core.KindCondition, Value: msg.Condition}
	default:
		return nil
	}

	client, err := p.client(msg.Project)
	if err != nil {
		return err
	}
	report, err := client.SendTo(ctx, msg.Message, target)
	if err != nil {
		return err
	}
	if report.Failure() {
		p.failed(ctx, TopicChannelName, msg.Project, report)
	}

	return nil
}

// failed dispatches the failure event. A failing listener is logged and never
// fails the delivery, because a queued retry would send to the other devices again.
func (p *Package) failed(ctx context.Context, channel, project string, report SendReport) {
	if err := event.Dispatch(ctx, NotificationFailed{Channel: channel, Project: project, Report: report}); err != nil {
		slog.WarnContext(ctx, "[fcm] a NotificationFailed listener failed", "error", err)
	}
}

func buildClient(cfg Config, project core.Config) (*core.Client, error) {
	opts := []core.Option{}
	if cfg.BaseURL != "" {
		opts = append(opts, core.WithBaseURL(cfg.BaseURL))
	}
	if cfg.TokenURL != "" {
		opts = append(opts, core.WithTokenURL(cfg.TokenURL))
	}
	if cfg.Logging {
		opts = append(opts, core.WithLogger(slog.Default()))
	}

	return core.New(project, opts...)
}

// shared gives a named project the HTTP settings of the default project.
func shared(base, project core.Config) core.Config {
	project.Timeout, project.ConnectTimeout, project.Proxy, project.MaxConcurrency =
		base.Timeout, base.ConnectTimeout, base.Proxy, base.MaxConcurrency

	return project
}

// The route of the token channel is a string, because routes must be
// comparable; tokens never contain a newline.
const routeSeparator = "\n"

func joinRoute(tokens []string) string {
	tokens = slices.DeleteFunc(slices.Clone(tokens), func(token string) bool { return strings.TrimSpace(token) == "" })

	return strings.Join(tokens, routeSeparator)
}

func splitRoute(route string) []string {
	var tokens []string
	for token := range strings.SplitSeq(route, routeSeparator) {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}

	return tokens
}

// envKey turns a project name into the NAME of its FCM_<NAME>_* variables.
func envKey(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		}

		return '_'
	}, name)
}

func configFromEnv(env *config.Env) Config {
	first := func(names ...string) string {
		for _, name := range names {
			if value := env.String(name, ""); value != "" {
				return value
			}
		}

		return ""
	}

	cfg := Config{
		Config: core.Config{
			ProjectID:       first("FCM_PROJECT_ID", "FIREBASE_PROJECT"),
			CredentialsFile: first("FCM_CREDENTIALS", "FIREBASE_CREDENTIALS"),
			CredentialsJSON: env.String("FCM_CREDENTIALS_JSON", ""),
			Timeout:         time.Duration(env.Int("FCM_TIMEOUT", 30)) * time.Second,
			ConnectTimeout:  time.Duration(env.Int("FCM_CONNECT_TIMEOUT", 10)) * time.Second,
			Proxy:           env.String("FCM_PROXY", ""),
			MaxConcurrency:  env.Int("FCM_MAX_CONCURRENCY", core.DefaultMaxConcurrency),
		},
		BaseURL:  env.String("FCM_API_URL", ""),
		TokenURL: env.String("FCM_TOKEN_URL", ""),
		Logging:  env.Bool("FCM_LOGGING", false),
	}

	for name := range strings.SplitSeq(env.String("FCM_PROJECTS", ""), ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if cfg.Projects == nil {
			cfg.Projects = map[string]core.Config{}
		}

		key := "FCM_" + envKey(name) + "_"
		cfg.Projects[name] = core.Config{
			ProjectID:       env.String(key+"PROJECT_ID", ""),
			CredentialsFile: env.String(key+"CREDENTIALS", ""),
			CredentialsJSON: env.String(key+"CREDENTIALS_JSON", ""),
		}
	}

	return cfg
}
