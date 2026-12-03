// Package paypal adds the PayPal REST API to a Laravel Go application: a configured client registered
// as a service, and a webhook route handler that verifies PayPal's signature and dispatches a
// [WebhookEvent].
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/paypal, the Laravel Go counterpart of the PHP package
// srmklive/paypal (blendbyte/laravel-paypal). It is a community package, not an official Laravel
// package, and it is not affiliated with or endorsed by PayPal, Inc.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{paypal.New()},
//
// then reach the client from any context with [From] (the counterpart of the PayPal facade), mount
// [Webhook] as a route and listen for [WebhookEvent] with laravel.Listen.
package paypal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/paypal"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/event"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package. Every other type and
// function of the core module is available by importing github.com/ozkanozcan/ozsuite-go/paypal.
type (
	// Client is the PayPal REST client.
	Client = core.Client
	// Object is a JSON object.
	Object = core.Object
	// Money is a PayPal money object: a currency code and a decimal string.
	Money = core.Money
	// Order is an Orders v2 order.
	Order = core.Order
	// Capture is a captured payment.
	Capture = core.Capture
	// Authorization is an authorized payment.
	Authorization = core.Authorization
	// Refund is a refunded capture.
	Refund = core.Refund
	// Subscription is a Subscriptions v1 subscription.
	Subscription = core.Subscription
	// Link is a HATEOAS link.
	Link = core.Link
	// CreateOrderRequest is the body of Orders v2 create.
	CreateOrderRequest = core.CreateOrderRequest
	// PurchaseUnitRequest is one purchase unit of an order request.
	PurchaseUnitRequest = core.PurchaseUnitRequest
	// ExperienceContext is the buyer experience shared by the payment methods.
	ExperienceContext = core.ExperienceContext
	// StoredCredential is a stored_credential object.
	StoredCredential = core.StoredCredential
	// PaymentSource builds the payment_source of orders and vault tokens.
	PaymentSource = core.PaymentSource
	// BillingPlanBuilder builds a billing plan.
	BillingPlanBuilder = core.BillingPlanBuilder
	// SubscriptionBuilder sets up a product, a plan and a subscription.
	SubscriptionBuilder = core.SubscriptionBuilder
	// PlanPricingUpdate changes the prices of a plan.
	PlanPricingUpdate = core.PlanPricingUpdate
	// InvoiceSearchFilters builds the invoice search body.
	InvoiceSearchFilters = core.InvoiceSearchFilters
	// InvoiceMessage is the message of send, remind and cancel invoice calls.
	InvoiceMessage = core.InvoiceMessage
	// MerchantApplication describes a merchant application to register.
	MerchantApplication = core.MerchantApplication
	// EvidenceFile is a file uploaded as dispute evidence.
	EvidenceFile = core.EvidenceFile
	// Query is a set of query-string filters for list calls.
	Query = core.Query
	// APIError is PayPal refusing a request.
	APIError = core.APIError
	// AccessToken is an OAuth2 access token.
	AccessToken = core.AccessToken
	// WebhookEvent is an incoming webhook event. The webhook route dispatches it, so listen for it with laravel.Listen.
	WebhookEvent = core.WebhookEvent
	// WebhookHeaders are the signature headers of a webhook request.
	WebhookHeaders = core.WebhookHeaders
	// IPNStatus is PayPal's answer to an IPN verification.
	IPNStatus = core.IPNStatus
	// RetryPolicy decides which failures are retried.
	RetryPolicy = core.RetryPolicy
)

// Constructors and helpers of the core module.
var (
	// NewMoney formats a decimal string for a currency.
	NewMoney = core.NewMoney
	// MoneyFromMinor builds money from minor units (cents).
	MoneyFromMinor = core.MoneyFromMinor
	// FormatAmount formats a decimal string for a currency.
	FormatAmount = core.FormatAmount
	// NewPurchaseUnit returns a purchase unit for an amount.
	NewPurchaseUnit = core.NewPurchaseUnit
	// CaptureOrderRequest returns an order request with the CAPTURE intent.
	CaptureOrderRequest = core.CaptureOrderRequest
	// AuthorizeOrderRequest returns an order request with the AUTHORIZE intent.
	AuthorizeOrderRequest = core.AuthorizeOrderRequest
	// NewExperienceContext returns an empty experience context.
	NewExperienceContext = core.NewExperienceContext
	// NewStoredCredential returns a stored credential.
	NewStoredCredential = core.NewStoredCredential
	// NewPaymentSource returns an empty payment source.
	NewPaymentSource = core.NewPaymentSource
	// NewBillingPlanBuilder returns a billing plan builder.
	NewBillingPlanBuilder = core.NewBillingPlanBuilder
	// NewSubscriptionBuilder returns a subscription builder.
	NewSubscriptionBuilder = core.NewSubscriptionBuilder
	// NewPlanPricingUpdate returns a pricing update for a plan.
	NewPlanPricingUpdate = core.NewPlanPricingUpdate
	// NewInvoiceSearchFilters returns an empty invoice filter set.
	NewInvoiceSearchFilters = core.NewInvoiceSearchFilters
	// NewInvoiceMessage returns an invoice message for the recipient.
	NewInvoiceMessage = core.NewInvoiceMessage
	// EvidenceFromPaths reads dispute evidence files from disk.
	EvidenceFromPaths = core.EvidenceFromPaths
	// ParseIPNMessage splits an IPN body into its fields.
	ParseIPNMessage = core.ParseIPNMessage
	// GenerateIdempotencyKey returns a random UUID v4 for PayPal-Request-Id.
	GenerateIdempotencyKey = core.GenerateIdempotencyKey
	// NoRetry returns a retry policy that never retries.
	NoRetry = core.NoRetry
	// NewRetryPolicy returns the default retry policy with the given number of retries.
	NewRetryPolicy = core.NewRetryPolicy
)

// Error sentinels of the core module, for errors.Is. An *APIError carries PayPal's name, message,
// debug id and issue.
var (
	// ErrConfig wraps every configuration error.
	ErrConfig = core.ErrConfig
	// ErrInvalidArgument wraps errors found before any request is sent, such as a bad amount.
	ErrInvalidArgument = core.ErrInvalidArgument
	// ErrDecode means PayPal answered with a body that could not be decoded.
	ErrDecode = core.ErrDecode
	// ErrUnauthorized matches an API error with status 401.
	ErrUnauthorized = core.ErrUnauthorized
	// ErrNotFound matches an API error with status 404.
	ErrNotFound = core.ErrNotFound
	// ErrUnprocessable matches an API error with status 422.
	ErrUnprocessable = core.ErrUnprocessable
	// ErrRateLimited matches an API error with status 429.
	ErrRateLimited = core.ErrRateLimited
)

// Webhook verification modes of PAYPAL_WEBHOOK_VERIFICATION.
const (
	// VerificationAPI verifies through PayPal's verify-webhook-signature endpoint (the default).
	VerificationAPI = "api"
	// VerificationLocal verifies with PayPal's signing certificate, without calling the verify endpoint.
	VerificationLocal = "local"
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// WebhookVerification is VerificationAPI or VerificationLocal (PAYPAL_WEBHOOK_VERIFICATION). Anything
	// but "local" verifies through the API.
	WebhookVerification string
	// HTTPClient replaces the default HTTP client of the core module (instrumentation, proxies, tests).
	// It is not read from the environment; Timeout, ConnectTimeout and SkipTLSVerify only apply to the default one.
	HTTPClient core.Doer
	// Logging logs retries at debug level through slog.Default (PAYPAL_LOGGING). Tokens and bodies are never logged.
	Logging bool
}

// Package installs PayPal in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	client    atomic.Pointer[core.Client]
	settings  atomic.Pointer[Config]
}

// New returns the package. Each configure function changes the settings that Register read from the
// environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the PAYPAL_* settings, applies the configure functions, builds the client and
// registers the package service. It returns an error, which stops the application from starting,
// when the active mode has no client id or secret or a setting is invalid. It is safe to call more than once.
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
		if errors.Is(err, core.ErrConfig) && strings.Contains(err.Error(), "missing") {
			prefix := "PAYPAL_SANDBOX"
			if cfg.Mode == core.ModeLive {
				prefix = "PAYPAL_LIVE"
			}

			return fmt.Errorf("%w (set %s_CLIENT_ID and %s_CLIENT_SECRET in your .env file)", err, prefix, prefix)
		}

		return err
	}
	p.client.Store(client)
	p.settings.Store(&cfg)

	app.Services(p)

	return nil
}

// Client returns the PayPal client built by Register, or nil before that. It is shared by the whole
// application: one connection pool and one cached access token.
func (p *Package) Client() *Client { return p.client.Load() }

// Config returns the settings Register used, or the zero value before that.
func (p *Package) Config() Config {
	if cfg := p.settings.Load(); cfg != nil {
		return *cfg
	}

	return Config{}
}

// From returns the client of the application that ctx carries (the counterpart of the PayPal facade).
// Like laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

// WebhookOption customizes Webhook.
type WebhookOption func(*webhookOptions)

type webhookOptions struct {
	maxBody int64
	handle  func(ctx context.Context, e WebhookEvent) error
}

// WithMaxBodyBytes sets the largest accepted webhook body (default 1 MiB).
func WithMaxBodyBytes(n int64) WebhookOption { return func(o *webhookOptions) { o.maxBody = n } }

// WithHandler also calls fn with every verified event, after the event is dispatched. Its error
// makes the route answer 500, like a failing listener.
func WithHandler(fn func(ctx context.Context, e WebhookEvent) error) WebhookOption {
	return func(o *webhookOptions) { o.handle = fn }
}

// Webhook returns a route handler for PayPal's webhook calls. It verifies the signature with
// PAYPAL_WEBHOOK_ID (through PayPal's API, or locally with PAYPAL_WEBHOOK_VERIFICATION=local) and
// dispatches a [WebhookEvent], which listeners receive through laravel.Listen. It answers 405 to
// anything but POST, 413 for a body over 1 MiB, 400 for a body that is not a JSON object or has no
// signature headers, 401 when the signature is rejected, 500 when no webhook id is configured, the
// verification call failed or a listener returned an error (PayPal then redelivers the event, so make
// listeners idempotent; WebhookEvent.ID is unique) and 200 otherwise.
//
// Register the route in routes/api.go, or in a Bare route function, which have no CSRF check: PayPal
// sends no CSRF token. The package does not register a route itself. Like laravel.ServicesOf, it
// panics when the application did not install the package.
func Webhook(opts ...WebhookOption) func(r *web.Request) *web.Response {
	var options webhookOptions
	for _, opt := range opts {
		opt(&options)
	}

	return func(r *web.Request) *web.Response {
		p := laravel.ServicesOf[*Package](r)
		cfg := p.Config()
		handler := &core.WebhookHandler{
			Client:       p.Client(),
			WebhookID:    cfg.WebhookID,
			Local:        strings.EqualFold(strings.TrimSpace(cfg.WebhookVerification), VerificationLocal),
			MaxBodyBytes: options.maxBody,
			Handle: func(ctx context.Context, e WebhookEvent) error {
				if err := event.Dispatch(ctx, e); err != nil {
					return err
				}
				if options.handle != nil {
					return options.handle(ctx, e)
				}

				return nil
			},
		}

		return web.WrapHandler(handler)(r)
	}
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			Mode: core.ParseMode(env.String("PAYPAL_MODE", "sandbox")),
			Sandbox: core.Credentials{
				ClientID:     env.String("PAYPAL_SANDBOX_CLIENT_ID", ""),
				ClientSecret: env.String("PAYPAL_SANDBOX_CLIENT_SECRET", ""),
				AppID:        orDefault(env.String("PAYPAL_SANDBOX_APP_ID", core.SandboxAppID), core.SandboxAppID),
			},
			Live: core.Credentials{
				ClientID:     env.String("PAYPAL_LIVE_CLIENT_ID", ""),
				ClientSecret: env.String("PAYPAL_LIVE_CLIENT_SECRET", ""),
				AppID:        env.String("PAYPAL_LIVE_APP_ID", ""),
			},
			PaymentAction:  core.NormalizePaymentAction(env.String("PAYPAL_PAYMENT_ACTION", "Sale")),
			Currency:       env.String("PAYPAL_CURRENCY", "USD"),
			NotifyURL:      env.String("PAYPAL_NOTIFY_URL", ""),
			Locale:         orDefault(env.String("PAYPAL_LOCALE", "en_US"), "en_US"),
			SkipTLSVerify:  !env.Bool("PAYPAL_VALIDATE_SSL", true),
			Timeout:        time.Duration(env.Int("PAYPAL_TIMEOUT", 30)) * time.Second,
			ConnectTimeout: time.Duration(env.Int("PAYPAL_CONNECT_TIMEOUT", 10)) * time.Second,
			MaxRetries:     env.Int("PAYPAL_MAX_RETRIES", 2),
			WebhookID:      env.String("PAYPAL_WEBHOOK_ID", ""),
			APIURL:         env.String("PAYPAL_API_URL", ""),
		},
		WebhookVerification: env.String("PAYPAL_WEBHOOK_VERIFICATION", VerificationAPI),
		Logging:             env.Bool("PAYPAL_LOGGING", false),
	}
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}
