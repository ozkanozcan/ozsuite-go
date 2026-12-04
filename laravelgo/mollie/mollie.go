// Package mollie adds Mollie to a Laravel Go application: a configured client registered as a
// service, a webhook route handler that validates Mollie's signature and dispatches a [Event], a
// legacy webhook handler, and the mollie:setup-webhook command.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/mollie, the Laravel Go counterpart of the PHP package
// mollie/laravel-mollie. It is a community package, not an official Laravel package, and it is not
// affiliated with or endorsed by Mollie B.V.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{mollie.New()},
//
// then reach the client from any context with [From] (the counterpart of the Mollie facade), mount
// [Webhook] as a route and listen for [Event] with laravel.Listen.
package mollie

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/mollie"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/event"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package. Every other type and
// function of the core module is available by importing github.com/ozkanozcan/ozsuite-go/mollie.
type (
	// Client is the Mollie API client.
	Client = core.Client
	// Amount is a money amount: a currency code and a decimal string.
	Amount = core.Amount
	// Payment is a payment.
	Payment = core.Payment
	// Refund is a refund.
	Refund = core.Refund
	// Customer is a customer.
	Customer = core.Customer
	// Mandate is a mandate.
	Mandate = core.Mandate
	// Subscription is a subscription.
	Subscription = core.Subscription
	// Page is one page of a list.
	Page[T any] = core.Page[T]
	// Query is a set of query-string parameters.
	Query = core.Query
	// CreatePayment is the body of payment creation.
	CreatePayment = core.CreatePayment
	// CreateRefund is the body of refund creation.
	CreateRefund = core.CreateRefund
	// CreateCustomer is the body of customer creation.
	CreateCustomer = core.CreateCustomer
	// CreateSubscription is the body of subscription creation.
	CreateSubscription = core.CreateSubscription
	// CreateWebhook is the body of webhook creation.
	CreateWebhook = core.CreateWebhook
	// APIError is Mollie refusing a request.
	APIError = core.APIError
	// RetryPolicy decides which failures are retried.
	RetryPolicy = core.RetryPolicy
	// Connect is a Mollie Connect (OAuth) app.
	Connect = core.Connect
	// OAuthToken is an OAuth token pair.
	OAuthToken = core.OAuthToken
	// SignatureValidator validates webhook signatures.
	SignatureValidator = core.SignatureValidator
	// Event is an incoming next-gen webhook event. The webhook route dispatches it, so listen for it with laravel.Listen.
	Event = core.Event
)

// Constructors and helpers of the core module.
var (
	// NewAmount returns an amount from a currency and a decimal string.
	NewAmount = core.NewAmount
	// AmountFromMinor builds an amount from minor units (cents).
	AmountFromMinor = core.AmountFromMinor
	// NewQuery returns an empty query.
	NewQuery = core.NewQuery
	// NewRecurringPayment returns a payment charged to a customer's mandate.
	NewRecurringPayment = core.NewRecurringPayment
	// NewConnect returns a Mollie Connect app.
	NewConnect = core.NewConnect
	// NewSignatureValidator returns a webhook signature validator.
	NewSignatureValidator = core.NewSignatureValidator
	// Sign returns the X-Mollie-Signature value of a body.
	Sign = core.Sign
	// EventTypes lists every webhook event type.
	EventTypes = core.EventTypes
)

// Error sentinels of the core module, for errors.Is.
var (
	// ErrConfig wraps every configuration error.
	ErrConfig = core.ErrConfig
	// ErrInvalidArgument wraps errors found before any request is sent.
	ErrInvalidArgument = core.ErrInvalidArgument
	// ErrUnauthorized matches an API error with status 401.
	ErrUnauthorized = core.ErrUnauthorized
	// ErrNotFound matches an API error with status 404.
	ErrNotFound = core.ErrNotFound
	// ErrValidation matches an API error with status 422.
	ErrValidation = core.ErrValidation
	// ErrRateLimited matches an API error with status 429.
	ErrRateLimited = core.ErrRateLimited
)

// LegacyPaymentWebhook is dispatched for a legacy webhook (id=tr_...): the payment, fetched from Mollie.
type LegacyPaymentWebhook struct {
	// Payment is the payment as Mollie reports it now.
	Payment *core.Payment
}

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// WebhooksEnabled and WebhooksPath mirror mollie.webhooks.enabled and mollie.webhooks.path. Laravel Go
	// packages do not register routes, so they are advisory: mount [Webhook] yourself. WebhooksPath is the
	// default URL path of mollie:setup-webhook.
	WebhooksEnabled bool
	WebhooksPath    string
	// ClientID, ClientSecret and RedirectURI configure Mollie Connect (services.mollie).
	ClientID, ClientSecret, RedirectURI string
	// HTTPClient replaces the default HTTP client of the core module (instrumentation, proxies, tests).
	HTTPClient core.Doer
	// Logging logs retries at debug level through slog.Default (MOLLIE_LOGGING). Keys and bodies are never logged.
	Logging bool
}

// Package installs Mollie in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
	settings  atomic.Pointer[Config]
}

// New returns the package. Each configure function changes the settings that Register read from the
// environment, before the client is built.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the MOLLIE_* settings, applies the configure functions, builds the client and
// registers the package service and the mollie:setup-webhook command. It returns an error, which stops
// the application from starting, when MOLLIE_KEY is not set. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	opts := []core.Option{}
	if cfg.Logging {
		opts = append(opts, core.WithLogger(slog.Default()))
	}
	if cfg.HTTPClient != nil {
		opts = append(opts, core.WithHTTPClient(cfg.HTTPClient))
	}
	client, err := core.New(cfg.Config, opts...)
	if err != nil {
		if errors.Is(err, core.ErrConfig) && strings.Contains(err.Error(), "MOLLIE_KEY") {
			return fmt.Errorf("%w (set MOLLIE_KEY in your .env file)", err)
		}

		return err
	}
	p.client.Store(client)
	p.settings.Store(&cfg)

	app.Services(p)
	app.Commands(&setupWebhookCommand{pkg: p})

	return nil
}

// Client returns the Mollie client built by Register, or nil before that. It is shared by the whole
// application: one connection pool.
func (p *Package) Client() *Client { return p.client.Load() }

// Config returns the settings Register used, or the zero value before that.
func (p *Package) Config() Config {
	if cfg := p.settings.Load(); cfg != nil {
		return *cfg
	}

	return Config{}
}

// Connect returns the Mollie Connect app of MOLLIE_CLIENT_ID, MOLLIE_CLIENT_SECRET and
// MOLLIE_REDIRECT_URI, or nil when the id or secret is missing.
func (p *Package) Connect() *Connect {
	cfg := p.Config()
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil
	}

	return core.NewConnect(cfg.ClientID, cfg.ClientSecret, cfg.RedirectURI)
}

// From returns the client of the application that ctx carries (the counterpart of the Mollie facade).
// Like laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client { return laravel.ServicesOf[*Package](ctx).Client() }

// WebhookOption customizes Webhook.
type WebhookOption func(*webhookOptions)

type webhookOptions struct {
	maxBody    int64
	dispatcher func(ctx context.Context, e Event) error
}

// WithMaxBodyBytes sets the largest accepted webhook body (default 1 MiB).
func WithMaxBodyBytes(n int64) WebhookOption { return func(o *webhookOptions) { o.maxBody = n } }

// WithDispatcher replaces the default dispatcher, which dispatches the [Event] to laravel.Listen
// listeners (mollie.webhooks.dispatcher in the PHP package). Its error makes the route answer 500, so
// Mollie retries.
func WithDispatcher(fn func(ctx context.Context, e Event) error) WebhookOption {
	return func(o *webhookOptions) { o.dispatcher = fn }
}

// Webhook returns a route handler for Mollie's signed webhook calls. It validates X-Mollie-Signature
// against MOLLIE_WEBHOOK_SIGNING_SECRETS and dispatches an [Event], which listeners receive through
// laravel.Listen. It answers 405 to anything but POST, 413 for a body over 1 MiB, 500 when no signing
// secret is configured or a listener failed (Mollie then retries, so make listeners idempotent;
// Event.ID is unique), 401 for a missing or invalid signature, 400 for a body that is not a JSON object
// and 200 otherwise.
//
// Register the route in routes/api.go, or in a Bare route function, which have no CSRF check: Mollie
// sends no CSRF token. The package does not register a route itself. Like laravel.ServicesOf, it
// panics when the application did not install the package.
func Webhook(opts ...WebhookOption) func(r *web.Request) *web.Response {
	var options webhookOptions
	for _, opt := range opts {
		opt(&options)
	}
	dispatch := options.dispatcher
	if dispatch == nil {
		dispatch = func(ctx context.Context, e Event) error { return event.Dispatch(ctx, e) }
	}

	return func(r *web.Request) *web.Response {
		p := laravel.ServicesOf[*Package](r)
		handler := &core.WebhookHandler{
			Validator:    core.NewSignatureValidator(p.Config().SigningSecrets...),
			MaxBodyBytes: options.maxBody,
			Handle:       dispatch,
		}

		return web.WrapHandler(handler)(r)
	}
}

// LegacyWebhook returns a route handler for Mollie's legacy webhooks (id=tr_...). They are unsigned,
// so it reads the id, fetches the payment from Mollie and dispatches a [LegacyPaymentWebhook]. It
// answers 405, 413, 400 for a body without an id, 404 for an unknown payment, 500 when Mollie or a
// listener fails, and 200 otherwise.
func LegacyWebhook(opts ...WebhookOption) func(r *web.Request) *web.Response {
	var options webhookOptions
	for _, opt := range opts {
		opt(&options)
	}

	return func(r *web.Request) *web.Response {
		p := laravel.ServicesOf[*Package](r)

		return web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodPost {
				w.Header().Set("Allow", http.MethodPost)
				http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)

				return
			}
			limit := options.maxBody
			if limit <= 0 {
				limit = core.DefaultMaxWebhookBody
			}
			body, err := io.ReadAll(io.LimitReader(req.Body, limit+1))
			switch {
			case err != nil:
				http.Error(w, "bad request", http.StatusBadRequest)

				return
			case int64(len(body)) > limit:
				http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)

				return
			}
			if _, err := core.ParseLegacyWebhook(body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)

				return
			}
			payment, err := p.Client().PaymentFromWebhook(req.Context(), body)
			switch {
			case errors.Is(err, core.ErrNotFound):
				http.Error(w, "unknown payment", http.StatusNotFound)

				return
			case err != nil:
				slog.Error("[Mollie] could not fetch the payment of a legacy webhook", "error", err)
				http.Error(w, "could not fetch the payment", http.StatusInternalServerError)

				return
			}
			if err := event.Dispatch(req.Context(), LegacyPaymentWebhook{Payment: payment}); err != nil {
				slog.Error("[Mollie] webhook listener failed", "error", err)
				http.Error(w, "webhook listener failed", http.StatusInternalServerError)

				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "[]")
		}))(r)
	}
}

func configFromEnv(env *config.Env) Config {
	policy := core.DefaultRetryPolicy()
	policy.MaxRetries = env.Int("MOLLIE_RETRY_MAX_RETRIES", 5)
	policy.Delay = time.Duration(env.Int("MOLLIE_RETRY_DELAY_MS", 1000)) * time.Millisecond
	if strings.EqualFold(strings.TrimSpace(env.String("MOLLIE_RETRY_STRATEGY", "linear")), "exponential") {
		policy.Strategy = core.Exponential
		policy.Multiplier = env.Value("MOLLIE_RETRY_EXPONENTIAL_MULTIPLIER", 2.0, func(v string) (float64, error) {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return 0, errors.New("isn't a number")
			}

			return f, nil
		})
		policy.MaxDelay = time.Duration(env.Int("MOLLIE_RETRY_EXPONENTIAL_MAX_DELAY_MS", 30000)) * time.Millisecond
		policy.MaxRetryAfter = policy.MaxDelay
		policy.Jitter = env.Bool("MOLLIE_RETRY_EXPONENTIAL_JITTER", true)
	}
	cfg := core.Config{
		Key:                strings.TrimSpace(env.String("MOLLIE_KEY", "")),
		APIURL:             env.String("MOLLIE_API_URL", ""),
		DisableIdempotency: !env.Bool("MOLLIE_IDEMPOTENCY", true),
		Retry:              &policy,
		Timeout:            time.Duration(env.Int("MOLLIE_TIMEOUT", 30)) * time.Second,
		ConnectTimeout:     time.Duration(env.Int("MOLLIE_CONNECT_TIMEOUT", 10)) * time.Second,
		SigningSecrets:     env.List("MOLLIE_WEBHOOK_SIGNING_SECRETS"),
	}
	if _, set := env.Lookup("MOLLIE_TESTMODE"); set {
		testmode := env.Bool("MOLLIE_TESTMODE", false)
		cfg.Testmode = &testmode
	}

	return Config{
		Config:          cfg,
		WebhooksEnabled: env.Bool("MOLLIE_WEBHOOKS_ENABLED", false),
		WebhooksPath:    env.String("MOLLIE_WEBHOOKS_PATH", "/webhooks/mollie"),
		ClientID:        env.String("MOLLIE_CLIENT_ID", ""),
		ClientSecret:    env.String("MOLLIE_CLIENT_SECRET", ""),
		RedirectURI:     env.String("MOLLIE_REDIRECT_URI", ""),
		Logging:         env.Bool("MOLLIE_LOGGING", false),
	}
}
