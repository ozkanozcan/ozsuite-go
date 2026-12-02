// Package sendgrid sends Laravel Go mail through SendGrid's v3 Mail Send API.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/sendgrid: it reads the settings from the
// environment, builds the client, registers it as a service and adds the
// "sendgrid" mailer, a mail.Transport. It is a community package, not an
// official Laravel package, and the Go counterpart of the PHP package
// s-ichikawa/laravel-sendgrid-driver.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{sendgrid.New()},
//
// then set MAIL_MAILER=sendgrid, or send through it per email with
// mail.Use("sendgrid"). Per-email SendGrid fields (templates, categories,
// custom args, sandbox mode) go in mail.Message.Options as [Options].
package sendgrid

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/sendgrid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// MailerName is the name of the mailer, the value of MAIL_MAILER that selects
// SendGrid.
const MailerName = "sendgrid"

// OptionName is the name under which Options round-trip through JSON in
// queued emails. It must not change.
const OptionName = "sendgrid.options"

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the SendGrid v3 Mail Send client.
	Client = core.Client
	// Mail is one email for the Mail Send API.
	Mail = core.Mail
	// Address is an email address with an optional name.
	Address = core.Address
	// Attachment is a file or inline image of a Mail.
	Attachment = core.Attachment
	// ASM is the unsubscribe group setting.
	ASM = core.ASM
	// Receipt is what SendGrid reports for an accepted email.
	Receipt = core.Receipt
	// APIError is SendGrid refusing a request with a non-2xx status.
	APIError = core.APIError
	// APIErrorItem is one entry of SendGrid's "errors" array.
	APIErrorItem = core.APIErrorItem
)

// Base URLs of the SendGrid API.
const (
	// DefaultBaseURL is the global API (SENDGRID_ENDPOINT default).
	DefaultBaseURL = core.DefaultBaseURL
	// EUBaseURL is the EU data residency API.
	EUBaseURL = core.EUBaseURL
)

// Local errors and category sentinels of the core module, for errors.Is.
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingAPIKey means SENDGRID_API_KEY is not set.
	ErrMissingAPIKey = core.ErrMissingAPIKey
	// ErrMissingFrom means the email has no sender.
	ErrMissingFrom = core.ErrMissingFrom
	// ErrMissingRecipient means the email has no "to" recipient.
	ErrMissingRecipient = core.ErrMissingRecipient
	// ErrMissingContent means the email has no body and no template id.
	ErrMissingContent = core.ErrMissingContent
	// ErrInvalidAttachment means an attachment has no content or filename.
	ErrInvalidAttachment = core.ErrInvalidAttachment
)

// Category sentinels matching groups of HTTP statuses.
var (
	// ErrAuth matches 401 and 403.
	ErrAuth = core.ErrAuth
	// ErrBadRequest matches 400, 413 and 422.
	ErrBadRequest = core.ErrBadRequest
	// ErrRateLimited matches 429.
	ErrRateLimited = core.ErrRateLimited
	// ErrServer matches 5xx.
	ErrServer = core.ErrServer
)

// Options are the SendGrid-specific fields of one email: template id and
// dynamic template data, categories, custom args, send_at, batch id, ASM, IP
// pool, mail and tracking settings, sandbox mode and any other top-level
// field. Other mailers ignore them. List them in mail.Message.Options:
//
//	mail.Message{
//		Subject: "Welcome",
//		Options: []mail.TransportOption{sendgrid.Options{
//			TemplateID:          "d-123",
//			DynamicTemplateData: map[string]any{"first_name": "Taylor"},
//		}},
//	}
//
// It has the same fields as the core module's Options and round-trips
// through JSON, so it survives queueing.
type Options core.Options

// TransportOption implements mail.TransportOption.
func (Options) TransportOption() string { return OptionName }

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// BaseURL overrides the API base URL (SENDGRID_ENDPOINT). Use EUBaseURL
	// for EU data residency. Empty means DefaultBaseURL.
	BaseURL string
}

// Package installs the SendGrid mailer in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	transport atomic.Pointer[Transport]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the SENDGRID_* settings, applies the configure functions,
// builds the client and registers the package service and the "sendgrid"
// mailer.
//
// A missing API key does not stop applications that do not use SendGrid: the
// mailer is registered anyway and every send through it fails with
// [ErrMissingAPIKey]. When MAIL_MAILER is "sendgrid", a missing key is a
// startup error instead. Any other invalid setting is always a startup
// error. Register is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	transport, err := newTransport(cfg)
	switch {
	case err == nil:
	case errors.Is(err, ErrMissingAPIKey) && app.Env().String("MAIL_MAILER", "") != MailerName:
		transport = &Transport{err: err}
	case errors.Is(err, ErrMissingAPIKey):
		return fmt.Errorf("%w (set SENDGRID_API_KEY in your .env file)", err)
	default:
		return err
	}
	p.transport.Store(transport)

	app.Services(p)
	app.Mailer(MailerName, transport)

	return nil
}

// Transport returns the mail transport built by Register, or nil before that.
func (p *Package) Transport() *Transport { return p.transport.Load() }

// Client returns the SendGrid client built by Register. It is nil before
// Register and when no API key is configured.
func (p *Package) Client() *Client {
	if t := p.transport.Load(); t != nil {
		return t.client
	}

	return nil
}

// From returns the client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package. The client is nil when no API key is configured.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			APIKey:  env.String("SENDGRID_API_KEY", ""),
			Timeout: time.Duration(env.Int("SENDGRID_TIMEOUT", 30)) * time.Second,
		},
		BaseURL: env.String("SENDGRID_ENDPOINT", core.DefaultBaseURL),
	}
}
