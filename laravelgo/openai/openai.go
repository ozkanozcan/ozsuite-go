// Package openai installs the OpenAI API client in a Laravel Go application.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/openai: it reads the OPENAI_* settings from
// the environment, builds the client on first use, registers it as a service
// and adds the openai:install command. It is a community package, not an
// official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{openai.New()},
//
// then reach the client from any context with [From]. Like the PHP provider,
// a missing OPENAI_API_KEY is reported when the client is first resolved, not
// at boot, so openai:install works before the key is set. In tests use
// [NewFake] to swap in a client that records requests.
package openai

import (
	"context"
	"sync"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/openai"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types and helpers of the core module, re-exported so applications import one package.
type (
	// Client is the OpenAI API client.
	Client = core.Client
	// Config is the client settings.
	Config = core.Config
	// FileUpload is a file sent in a multipart request.
	FileUpload = core.FileUpload
	// APIError is OpenAI refusing a request.
	APIError = core.APIError
	// FakeResponse is a queued fake answer.
	FakeResponse = core.FakeResponse
	// ResponseRequest are the parameters of POST /responses.
	ResponseRequest = core.ResponseRequest
	// ChatRequest are the parameters of POST /chat/completions.
	ChatRequest = core.ChatRequest
	// ChatMessage is a chat message.
	ChatMessage = core.ChatMessage
	// EmbeddingRequest are the parameters of POST /embeddings.
	EmbeddingRequest = core.EmbeddingRequest
	// ListParams are the cursor pagination parameters.
	ListParams = core.ListParams
)

// Errors of the core module, for errors.Is.
var (
	// ErrMissingAPIKey means OPENAI_API_KEY is not set (ApiKeyIsMissing in PHP).
	ErrMissingAPIKey = core.ErrMissingAPIKey
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrUnauthorized matches status 401.
	ErrUnauthorized = core.ErrUnauthorized
	// ErrNotFound matches status 404.
	ErrNotFound = core.ErrNotFound
	// ErrRateLimited matches status 429.
	ErrRateLimited = core.ErrRateLimited
)

// Constructors of the core module.
var (
	// NewFake returns a client that answers from a queue and records requests.
	NewFake = core.NewFake
	// FakeJSON queues a JSON body.
	FakeJSON = core.FakeJSON
	// FakeBytes queues a raw body.
	FakeBytes = core.FakeBytes
	// FakeStream queues the events of a streamed response.
	FakeStream = core.FakeStream
	// FakeError queues an API error.
	FakeError = core.FakeError
	// FakeResponseText is a Responses API answer with the given output text.
	FakeResponseText = core.FakeResponseText
	// FakeChatText is a chat completion answer with the given text.
	FakeChatText = core.FakeChatText
	// User returns a user chat message.
	User = core.User
	// System returns a system chat message.
	System = core.System
)

// Package installs OpenAI in a Laravel Go application. Create it with [New] or [WithClient].
type Package struct {
	configure []func(*Config)

	mu     sync.Mutex
	cfg    Config
	client *core.Client
	err    error
	built  bool
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is first built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// WithClient returns a package that serves the given client instead of
// building one from the environment, for tests (see [core.NewFake]).
func WithClient(c *core.Client) *Package {
	return &Package{client: c, built: true}
}

// Register reads the OPENAI_* settings, applies the configure functions and
// registers the package service and the openai:install command. It never fails:
// a missing key is reported by [Package.Client]. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	p.mu.Lock()
	if !p.built {
		p.cfg = configFromEnv(app.Env())
		for _, change := range p.configure {
			change(&p.cfg)
		}
	}
	p.mu.Unlock()

	app.Services(p)
	app.Commands(&installCommand{})

	return nil
}

// Client returns the client, building it on first use from the settings Register read.
// It returns an error wrapping [ErrMissingAPIKey] when OPENAI_API_KEY is not set.
func (p *Package) Client() (*core.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.built {
		p.client, p.err = core.New(p.cfg)
		p.built = true
	}

	return p.client, p.err
}

// Config returns the settings read from the environment, with the API key
// included; do not log it. Before Register it is the zero value.
func (p *Package) Config() Config {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.cfg
}

// From returns the client of the application that ctx carries, the equivalent
// of the OpenAI facade. Like laravel.ServicesOf it panics when the application
// did not install the package; it returns an error when the API key is missing.
func From(ctx context.Context) (*Client, error) {
	return laravel.ServicesOf[*Package](ctx).Client()
}

func configFromEnv(env *config.Env) Config {
	return Config{
		APIKey:         env.String("OPENAI_API_KEY", ""),
		Organization:   env.String("OPENAI_ORGANIZATION", ""),
		Project:        env.String("OPENAI_PROJECT", ""),
		BaseURL:        env.String("OPENAI_BASE_URL", ""),
		Timeout:        time.Duration(env.Int("OPENAI_REQUEST_TIMEOUT", 30)) * time.Second,
		ConnectTimeout: time.Duration(env.Int("OPENAI_CONNECT_TIMEOUT", 10)) * time.Second,
		MaxRetries:     env.Int("OPENAI_MAX_RETRIES", 0),
	}
}
