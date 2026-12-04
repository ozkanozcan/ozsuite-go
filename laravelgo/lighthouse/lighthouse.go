// Package lighthouse is the Laravel Go adapter of the lighthouse core module
// (github.com/ozkanozcan/ozsuite-go/lighthouse), the Go port of nuwave/lighthouse: a GraphQL server
// that is written as a schema with directives.
//
// The package reads the LIGHTHOUSE_* environment variables, mounts the GraphQL endpoint, runs the
// directives on the request's database connection and user, and adds the lighthouse:print-schema
// and lighthouse:validate-schema commands. Add it to laravel.Options.Packages:
//
//	lighthouse.New(
//		lighthouse.Auth[models.User](),
//		lighthouse.Model("User", "users", "id"),
//		lighthouse.Resolver("Hello", hello),
//		lighthouse.Policy("update", canUpdate),
//	)
package lighthouse

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
	laravel "go.laravel.com"
)

// Route groups for Config.RouteGroup.
const (
	// GroupNone mounts the route without the web or api middleware: no session and no CSRF check.
	GroupNone = "none"
	// GroupAPI mounts the route under the api prefix (/api by default).
	GroupAPI = "api"
	// GroupWeb mounts the route in the web group (session, CSRF check excluded for this route).
	GroupWeb = "web"
)

// Config is what Register reads from the environment. Change it afterwards with [WithConfig].
type Config struct {
	// RouteURI is the endpoint for GET and POST (LIGHTHOUSE_ROUTE_URI).
	RouteURI string
	// RouteEnabled registers the route (LIGHTHOUSE_ROUTE_ENABLED).
	RouteEnabled bool
	// RouteGroup is none, api or web (LIGHTHOUSE_ROUTE_GROUP).
	RouteGroup string
	// SchemaPath is the schema file, relative to the application base path unless absolute
	// (LIGHTHOUSE_SCHEMA_PATH).
	SchemaPath string
	// DisableIntrospection rejects introspection queries (LIGHTHOUSE_SECURITY_DISABLE_INTROSPECTION).
	DisableIntrospection bool
	// MaxQueryComplexity is the largest query complexity, 0 for no limit
	// (LIGHTHOUSE_SECURITY_MAX_QUERY_COMPLEXITY).
	MaxQueryComplexity int
	// MaxQueryDepth is the deepest query, 0 for no limit (LIGHTHOUSE_SECURITY_MAX_QUERY_DEPTH).
	MaxQueryDepth int
	// PaginationDefaultCount is the page size when first is not sent, 0 for none
	// (LIGHTHOUSE_PAGINATION_DEFAULT_COUNT).
	PaginationDefaultCount int
	// PaginationMaxCount is the largest page clients may ask for, 0 for no limit
	// (LIGHTHOUSE_PAGINATION_MAX_COUNT).
	PaginationMaxCount int
	// Debug adds extensions.debugMessage to internal errors (LIGHTHOUSE_DEBUG, default APP_DEBUG).
	Debug bool
	// TransactionalMutations runs each mutation root field in a transaction
	// (LIGHTHOUSE_TRANSACTIONAL_MUTATIONS).
	TransactionalMutations bool
	// TrimStrings trims string arguments (LIGHTHOUSE_TRIM_STRINGS).
	TrimStrings bool
	// ConvertEmptyStringsToNull turns "" arguments into null (LIGHTHOUSE_CONVERT_EMPTY_STRINGS_TO_NULL).
	ConvertEmptyStringsToNull bool
	// ValidateOnBoot builds the schema when the application starts, so an invalid schema stops the
	// start instead of the first request (LIGHTHOUSE_VALIDATE_ON_BOOT).
	ValidateOnBoot bool
}

// Option changes a [Package]. Options are the functions of this package that return an Option.
type Option func(*spec)

// spec is what the options collect.
type spec struct {
	configure []func(*Config)
	customize []func(*core.Builder)
	auth      core.Authenticator
	policies  map[string]func(ctx context.Context, check core.GateCheck) (bool, error)
}

// Package is the Laravel Go package. Create it with [New].
type Package struct {
	spec spec
	rt   atomic.Pointer[runtime]
}

// runtime is what Register leaves behind. Register replaces it as a whole, so it can run again.
type runtime struct {
	cfg        Config
	schemaPath string
	storage    func(elem ...string) string

	once   sync.Once
	server *core.Server
	err    error

	sources sync.Map // core.Dialect -> *core.SQLSource
}

// New returns the package.
func New(options ...Option) *Package {
	p := &Package{}
	for _, option := range options {
		if option != nil {
			option(&p.spec)
		}
	}
	return p
}

// WithConfig changes the configuration after it is read from the environment.
func WithConfig(change func(*Config)) Option {
	return func(s *spec) { s.configure = append(s.configure, change) }
}

// Customize gives access to the core builder, for registrations that have no option of their own
// (batch resolvers, query builders, scalars, type resolvers, a validator).
func Customize(change func(*core.Builder)) Option {
	return func(s *spec) { s.customize = append(s.customize, change) }
}

// Resolver registers a resolver for @field(resolver: "name").
func Resolver(name string, fn core.ResolverFunc) Option {
	return Customize(func(b *core.Builder) { b.Resolver(name, fn) })
}

// Method registers a computed attribute for @method(name: "name") on a type.
func Method(typeName, name string, fn core.MethodFunc) Option {
	return Customize(func(b *core.Builder) { b.Method(typeName, name, fn) })
}

// Scope registers a query scope of a model.
func Scope(model, name string, fn core.ScopeFunc) Option {
	return Customize(func(b *core.Builder) { b.Scope(model, name, fn) })
}

// Model maps a schema type to its table and primary key, for types that do not follow Laravel's
// naming (BlogPost lives in blog_posts with the key id).
func Model(typeName, table, key string) Option {
	return Customize(func(b *core.Builder) { b.Model(typeName, table, key) })
}

// Register reads the LIGHTHOUSE_* variables, applies the options, mounts the route and adds the
// commands. An invalid value returns an error, so the application refuses to start. It is safe to
// call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	appDebug := env.Bool("APP_DEBUG", false)
	if c := app.Config(); c != nil {
		appDebug = c.App.Debug
	}
	cfg := Config{
		RouteURI:                  env.String("LIGHTHOUSE_ROUTE_URI", "/graphql"),
		RouteEnabled:              env.Bool("LIGHTHOUSE_ROUTE_ENABLED", true),
		RouteGroup:                env.String("LIGHTHOUSE_ROUTE_GROUP", GroupNone),
		SchemaPath:                env.String("LIGHTHOUSE_SCHEMA_PATH", "graphql/schema.graphql"),
		DisableIntrospection:      env.Bool("LIGHTHOUSE_SECURITY_DISABLE_INTROSPECTION", false),
		MaxQueryComplexity:        env.Int("LIGHTHOUSE_SECURITY_MAX_QUERY_COMPLEXITY", 0),
		MaxQueryDepth:             env.Int("LIGHTHOUSE_SECURITY_MAX_QUERY_DEPTH", 0),
		PaginationDefaultCount:    env.Int("LIGHTHOUSE_PAGINATION_DEFAULT_COUNT", 0),
		PaginationMaxCount:        env.Int("LIGHTHOUSE_PAGINATION_MAX_COUNT", 0),
		Debug:                     env.Bool("LIGHTHOUSE_DEBUG", appDebug),
		TransactionalMutations:    env.Bool("LIGHTHOUSE_TRANSACTIONAL_MUTATIONS", true),
		TrimStrings:               env.Bool("LIGHTHOUSE_TRIM_STRINGS", true),
		ConvertEmptyStringsToNull: env.Bool("LIGHTHOUSE_CONVERT_EMPTY_STRINGS_TO_NULL", true),
		ValidateOnBoot:            env.Bool("LIGHTHOUSE_VALIDATE_ON_BOOT", false),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("lighthouse: %w", err)
	}
	for _, change := range p.spec.configure {
		if change != nil {
			change(&cfg)
		}
	}
	cfg.RouteGroup = strings.ToLower(strings.TrimSpace(cfg.RouteGroup))
	switch cfg.RouteGroup {
	case GroupNone, GroupAPI, GroupWeb:
	default:
		return fmt.Errorf("lighthouse: LIGHTHOUSE_ROUTE_GROUP must be none, api or web, got %q", cfg.RouteGroup)
	}
	if cfg.RouteEnabled && !strings.HasPrefix(cfg.RouteURI, "/") {
		return fmt.Errorf("lighthouse: LIGHTHOUSE_ROUTE_URI must start with a slash, got %q", cfg.RouteURI)
	}
	if cfg.SchemaPath == "" {
		return errors.New("lighthouse: the schema path is empty: set LIGHTHOUSE_SCHEMA_PATH, for example graphql/schema.graphql")
	}
	if cfg.MaxQueryComplexity < 0 || cfg.MaxQueryDepth < 0 || cfg.PaginationDefaultCount < 0 || cfg.PaginationMaxCount < 0 {
		return errors.New("lighthouse: the security and pagination limits cannot be negative")
	}

	rt := &runtime{cfg: cfg, schemaPath: cfg.SchemaPath, storage: func(elem ...string) string {
		return filepath.Join(append([]string{"storage"}, elem...)...)
	}}
	if c := app.Config(); c != nil {
		if !filepath.IsAbs(rt.schemaPath) {
			rt.schemaPath = filepath.Join(c.App.BasePath, rt.schemaPath)
		}
		rt.storage = c.App.StoragePath
	}
	p.rt.Store(rt)

	app.Services(p)
	app.Commands(&printCommand{pkg: p}, &validateCommand{pkg: p})
	p.mount(app, rt)

	if cfg.ValidateOnBoot {
		if _, err := p.build(rt); err != nil {
			return err
		}
	}
	return nil
}

// From returns the Package installed on ctx's application. Like laravel.ServicesOf it panics when
// the package is not installed.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Config returns the configuration Register ended up with. It is the zero Config before Register.
func (p *Package) Config() Config {
	if rt := p.rt.Load(); rt != nil {
		return rt.cfg
	}
	return Config{}
}

// Endpoint returns the URL path of the GraphQL route, such as /graphql, with the /api prefix for
// the api group. A custom laravel.Options.Routes.APIPrefix is not known to the package.
func (p *Package) Endpoint() string {
	cfg := p.Config()
	if cfg.RouteGroup == GroupAPI {
		return "/api" + cfg.RouteURI
	}
	return cfg.RouteURI
}

// Server returns the built core server, building it on first use. The error names the schema
// problem, such as an unknown directive.
func (p *Package) Server() (*core.Server, error) {
	rt := p.rt.Load()
	if rt == nil {
		return nil, errors.New("lighthouse: the package is not registered")
	}
	return p.build(rt)
}

func (p *Package) build(rt *runtime) (*core.Server, error) {
	rt.once.Do(func() {
		cfg := rt.cfg
		b := core.New(core.Config{
			SchemaPath:                    rt.schemaPath,
			Authenticator:                 p.authenticator(),
			Gate:                          p.gate(),
			Hasher:                        hasher{},
			Debug:                         cfg.Debug,
			DisableIntrospection:          cfg.DisableIntrospection,
			MaxQueryComplexity:            cfg.MaxQueryComplexity,
			MaxQueryDepth:                 cfg.MaxQueryDepth,
			PaginationDefaultCount:        cfg.PaginationDefaultCount,
			PaginationMaxCount:            cfg.PaginationMaxCount,
			DisableTrimStrings:            !cfg.TrimStrings,
			DisableEmptyStringsToNull:     !cfg.ConvertEmptyStringsToNull,
			DisableTransactionalMutations: !cfg.TransactionalMutations,
		})
		for _, change := range p.spec.customize {
			if change != nil {
				change(b)
			}
		}
		rt.server, rt.err = b.Build()
	})
	return rt.server, rt.err
}
