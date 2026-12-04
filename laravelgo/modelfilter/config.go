package modelfilter

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/modelfilter"
	laravel "go.laravel.com"
)

// Config is the package configuration, read from the environment by Register.
// Change single fields with the functions given to [New].
type Config struct {
	// PaginateLimit is the page size of PaginateFilter and SimplePaginateFilter
	// when none is given (PAGINATION_LIMIT_DEFAULT, default 15; paginate_limit).
	PaginateLimit int
	// Path is the directory model:filter writes to, relative to the application's
	// base path (ELOQUENTFILTER_PATH, default "app/filters"; the PHP namespace).
	Path string
	// ModelImport is the import path of the package with the models
	// (ELOQUENTFILTER_MODEL_IMPORT). Empty uses the module path of the
	// application's go.mod plus "/app/models".
	ModelImport string
	// Stub is a custom stub, relative to the base path or absolute
	// (ELOQUENTFILTER_STUB; generator.stub). Empty uses [DefaultStub].
	Stub string
}

// DefaultStub is the stub model:filter uses when Config.Stub is empty.
const DefaultStub = core.DefaultStub

// DefaultConfig returns the configuration used when no variable is set.
func DefaultConfig() Config { return Config{PaginateLimit: 15, Path: "app/filters"} }

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Config is the configuration Register ended up with.
	Config Config
}

// Package installs the config and the model:filter command. Add it to
// laravel.Options.Packages.
type Package struct{ configure []func(*Config) }

// New returns the package. The functions change the configuration after it is
// read from the environment.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the environment, applies the configure functions, checks the
// result and registers the Service and the model:filter command. An invalid
// value returns an error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		PaginateLimit: env.Int("PAGINATION_LIMIT_DEFAULT", 15),
		Path:          env.String("ELOQUENTFILTER_PATH", "app/filters"),
		ModelImport:   env.String("ELOQUENTFILTER_MODEL_IMPORT", ""),
		Stub:          env.String("ELOQUENTFILTER_STUB", ""),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("modelfilter: %w", err)
	}
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg)
		}
	}
	if cfg.Path == "" {
		return fmt.Errorf("modelfilter: the filters path is empty: set ELOQUENTFILTER_PATH, for example app/filters")
	}
	if cfg.PaginateLimit < 1 {
		return fmt.Errorf("modelfilter: PAGINATION_LIMIT_DEFAULT must be at least 1, got %d", cfg.PaginateLimit)
	}
	app.Services(&Service{Config: cfg})
	app.Commands(&makeCommand{cfg: cfg})
	return nil
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed; use
// [ConfigFrom] to fall back to the defaults.
func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

// ConfigFrom returns the installed configuration, or [DefaultConfig] when the
// package is not installed or ctx has no application.
func ConfigFrom(ctx context.Context) (cfg Config) {
	defer func() {
		if recover() != nil {
			cfg = DefaultConfig()
		}
	}()
	return From(ctx).Config
}
