package lighthouse

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vektah/gqlparser/v2/ast"
)

// Config is the engine configuration. The zero value of every field is Lighthouse's default, so
// Config{SchemaPath: "graphql/schema.graphql"} is a complete configuration.
type Config struct {
	// SchemaPath is the schema file; #import lines in it are resolved relative to each file.
	SchemaPath string
	// SchemaSDL is the schema as text; it is used when SchemaPath is empty.
	SchemaSDL string

	// DataSource runs queries for requests whose context has none (see WithDataSource).
	DataSource DataSource
	// Authenticator finds the signed-in user for @auth, @guard and @inject.
	Authenticator Authenticator
	// Gate checks abilities for the authorization directives.
	Gate Gate
	// Validator validates @rules; nil uses DefaultValidator.
	Validator Validator
	// Hasher hashes values for @hash.
	Hasher Hasher
	// Features reports whether a feature flag is active, for @feature. It is asked once per element
	// when the schema is built; nil treats every feature as inactive.
	Features FeatureFunc
	// Events receives the events of @event after their field resolved; nil drops them.
	Events EventFunc
	// Environment is the application environment that @show and @hide compare against, such as
	// "production"; empty matches no environment list.
	Environment string

	// Debug adds extensions.debugMessage to internal errors.
	Debug bool
	// DisableIntrospection rejects queries that select __schema or __type.
	DisableIntrospection bool
	// MaxQueryComplexity rejects more complex queries; 0 means no limit.
	MaxQueryComplexity int
	// MaxQueryDepth rejects more deeply nested queries; 0 means no limit.
	MaxQueryDepth int
	// PaginationDefaultCount is the page size when a client does not send first and the directive
	// sets no defaultCount; 0 means first is required.
	PaginationDefaultCount int
	// PaginationMaxCount is the largest page clients may request unless the directive sets
	// maxCount; 0 means no limit.
	PaginationMaxCount int
	// DisableTrimStrings stops trimming string arguments (Lighthouse trims them by default).
	DisableTrimStrings bool
	// DisableEmptyStringsToNull stops turning empty string arguments into null.
	DisableEmptyStringsToNull bool
	// DisableTransactionalMutations stops running each mutation root field in a transaction.
	DisableTransactionalMutations bool
}

// ResolveParams is what a registered resolver receives.
type ResolveParams struct {
	// Context is the request context. DataSourceFrom(Context) and CurrentUser(Context) give the
	// request's data source (the transaction's inside mutations) and user.
	Context context.Context
	// Root is the parent record, nil on root fields.
	Root any
	// Args are the processed arguments: trimmed, validated, injected, spread and renamed.
	Args map[string]any
	// ParentType is the name of the type the field belongs to.
	ParentType string
	// FieldName is the field name.
	FieldName string
}

// Source returns the request's DataSource.
func (p ResolveParams) Source() DataSource { return DataSourceFrom(p.Context) }

// ResolverFunc resolves a field for one parent, for @field(resolver: "name").
type ResolverFunc func(p ResolveParams) (any, error)

// BatchResolverFunc resolves a field for every parent of a level at once, for
// @field(resolver: "name"). It returns one value per root, in order. p.Root is nil.
type BatchResolverFunc func(p ResolveParams, roots []any) ([]any, error)

// MethodFunc computes a field from its parent record, for @method(name: "name").
type MethodFunc func(ctx context.Context, root any, args map[string]any) (any, error)

// ScopeFunc narrows a query, for scopes: ["name"] arguments of query directives. value is nil for
// scopes named in directive arguments.
type ScopeFunc func(q *Query, value any)

// BuilderFunc changes a query, for @all(builder: "name") and @paginate(builder: "name"). It
// receives the field's processed arguments.
type BuilderFunc func(q *Query, args map[string]any)

// FeatureFunc reports whether the feature flag with the name is active, for @feature.
type FeatureFunc func(name string) bool

// EventFunc dispatches an event of @event(dispatch: "name") with the resolved value of the field.
// An error fails the field.
type EventFunc func(ctx context.Context, event string, payload any) error

// ComplexityFunc computes the complexity of a field from the complexity of its selection and its
// arguments, for @complexity(resolver: "name").
type ComplexityFunc func(childrenComplexity int, args map[string]any) int

// ValidatorClass provides validation rules computed from the arguments, for @validator. Rules
// returns Laravel rule strings keyed by the path relative to where the directive is: the field's
// arguments, or the input object.
type ValidatorClass struct {
	// Rules returns the rules for the given arguments, such as {"email": {"required", "email"}}.
	Rules func(args map[string]any) map[string][]string
	// Messages are custom messages keyed by "path.rule", such as {"email.email": "..."}.
	Messages map[string]string
	// Attributes are custom attribute names keyed by path.
	Attributes map[string]string
}

// RateLimit is one limit of a named rate limiter for @throttle(name: "..."): at most MaxAttempts
// calls per Decay for each Key.
type RateLimit struct {
	Key         string
	MaxAttempts int
	Decay       time.Duration
}

// RateLimiterFunc returns the limits that apply to a request, for @throttle(name: "name").
type RateLimiterFunc func(ctx context.Context) []RateLimit

// TypeResolverFunc names the object type of a value of an interface or union.
type TypeResolverFunc func(value any) string

// Scalar implements a custom scalar. Both functions are optional: without Serialize values are
// written as they are (time.Time in DateTimeFormat), without ParseValue inputs pass through. Return
// an error to reject a value.
type Scalar struct {
	Serialize  func(value any) (any, error)
	ParseValue func(value any) (any, error)
}

type modelInfo struct {
	table, key string
}

// Builder collects the configuration and the Go functions that directives call, then builds a
// Server. Create it with New.
type Builder struct {
	cfg           Config
	resolvers     map[string]ResolverFunc
	batches       map[string]BatchResolverFunc
	methods       map[string]MethodFunc
	scopes        map[string]ScopeFunc
	builders      map[string]BuilderFunc
	scalars       map[string]Scalar
	models        map[string]modelInfo
	typeResolvers map[string]TypeResolverFunc
	softDeletes   map[string]string
	morphMap      map[string]string
	globalScopes  map[string][]namedScope
	methodsByName map[string]ScopeFunc
	complexities  map[string]ComplexityFunc
	validators    map[string]ValidatorClass
	rateLimiters  map[string]RateLimiterFunc
	errs          []error
}

// namedScope is a global scope of a model.
type namedScope struct {
	name string
	fn   ScopeFunc
}

// New returns a Builder for the configuration.
func New(cfg Config) *Builder {
	return &Builder{
		cfg:           cfg,
		resolvers:     map[string]ResolverFunc{},
		batches:       map[string]BatchResolverFunc{},
		methods:       map[string]MethodFunc{},
		scopes:        map[string]ScopeFunc{},
		builders:      map[string]BuilderFunc{},
		scalars:       map[string]Scalar{},
		models:        map[string]modelInfo{},
		typeResolvers: map[string]TypeResolverFunc{},
		softDeletes:   map[string]string{},
		morphMap:      map[string]string{},
		globalScopes:  map[string][]namedScope{},
		methodsByName: map[string]ScopeFunc{},
		complexities:  map[string]ComplexityFunc{},
		validators:    map[string]ValidatorClass{},
		rateLimiters:  map[string]RateLimiterFunc{},
	}
}

func (b *Builder) check(kind, name string, missing bool) {
	if name == "" {
		b.errs = append(b.errs, fmt.Errorf("lighthouse: a %s needs a name", kind))
	}
	if missing {
		b.errs = append(b.errs, fmt.Errorf("lighthouse: the %s [%s] has no function", kind, name))
	}
}

// Resolver registers a resolver for @field(resolver: "name"). The name is matched as written, then
// without a "@method" suffix and then by its class basename, so "Hello",
// "App\\GraphQL\\Queries\\Hello" and "App\\GraphQL\\Queries\\Hello@__invoke" all find "Hello".
func (b *Builder) Resolver(name string, fn ResolverFunc) *Builder {
	b.check("resolver", name, fn == nil)
	b.resolvers[name] = fn
	return b
}

// BatchResolver registers a resolver for @field(resolver: "name") that resolves every parent of a
// level in one call.
func (b *Builder) BatchResolver(name string, fn BatchResolverFunc) *Builder {
	b.check("batch resolver", name, fn == nil)
	b.batches[name] = fn
	return b
}

// Method registers a computed attribute for @method(name: "name") on a type (or its model class).
func (b *Builder) Method(typeName, name string, fn MethodFunc) *Builder {
	b.check("method", typeName+"."+name, fn == nil)
	b.methods[typeName+"."+name] = fn
	return b
}

// Scope registers a query scope of a model, used by scopes: ["name"] arguments.
func (b *Builder) Scope(model, name string, fn ScopeFunc) *Builder {
	b.check("scope", model+"."+name, fn == nil)
	b.scopes[model+"."+name] = fn
	return b
}

// QueryBuilder registers a query builder for @all(builder: "name") and @paginate(builder: "name").
// Like Resolver, the name also matches by class basename.
func (b *Builder) QueryBuilder(name string, fn BuilderFunc) *Builder {
	b.check("builder", name, fn == nil)
	b.builders[name] = fn
	return b
}

// Scalar registers a custom scalar by its schema name or its @scalar(class: "...") name.
func (b *Builder) Scalar(name string, scalar Scalar) *Builder {
	b.check("scalar", name, false)
	b.scalars[name] = scalar
	return b
}

// Model maps a type (or a @model(class: "...") name) to its table and primary key. Unmapped types
// follow Laravel's conventions: BlogPost lives in blog_posts with the key id.
func (b *Builder) Model(typeName, table, key string) *Builder {
	if key == "" {
		key = "id"
	}
	b.check("model", typeName, false)
	b.models[typeName] = modelInfo{table: table, key: key}
	return b
}

// TypeResolver registers how values of an interface or union are mapped to object types. Without
// one, a value's "__typename" attribute decides.
func (b *Builder) TypeResolver(abstractType string, fn TypeResolverFunc) *Builder {
	b.check("type resolver", abstractType, fn == nil)
	b.typeResolvers[abstractType] = fn
	return b
}

// SoftDeletes marks a model (type or class name) as soft-deleting like Eloquent's SoftDeletes trait:
// queries skip rows whose column (deleted_at when empty) is set, @delete sets it, @restore clears it
// and @forceDelete removes the rows. @softDeletes on a type or field marks its model too.
func (b *Builder) SoftDeletes(model, column string) *Builder {
	if column == "" {
		column = "deleted_at"
	}
	b.check("soft deleting model", model, false)
	b.softDeletes[model] = column
	return b
}

// MorphMap maps the value stored in polymorphic type columns (such as "post" in imageable_type) to
// a type name. Without an entry, the stored value is the type name, or a class whose basename is
// the type name.
func (b *Builder) MorphMap(alias, typeName string) *Builder {
	b.check("morph alias", alias, typeName == "")
	b.morphMap[alias] = typeName
	return b
}

// GlobalScope registers a scope that applies to every query of a model, like Eloquent's global
// scopes. @withoutGlobalScopes(names: [...]) removes it for a request.
func (b *Builder) GlobalScope(model, name string, fn ScopeFunc) *Builder {
	b.check("global scope", model+"."+name, fn == nil)
	b.globalScopes[model] = append(b.globalScopes[model], namedScope{name: name, fn: fn})
	return b
}

// BuilderMethod registers a query builder method for @builder(method: "name"). It receives the
// argument value (or the directive's value on a field).
func (b *Builder) BuilderMethod(name string, fn ScopeFunc) *Builder {
	b.check("builder method", name, fn == nil)
	b.methodsByName[name] = fn
	return b
}

// Complexity registers a complexity function for @complexity(resolver: "name").
func (b *Builder) Complexity(name string, fn ComplexityFunc) *Builder {
	b.check("complexity function", name, fn == nil)
	b.complexities[name] = fn
	return b
}

// ValidatorClass registers a validator for @validator(class: "name"). Without a class, @validator
// on an input looks for "{Input}Validator" and on a field for "{Field}Validator" (studly case).
func (b *Builder) ValidatorClass(name string, v ValidatorClass) *Builder {
	b.check("validator class", name, v.Rules == nil)
	b.validators[name] = v
	return b
}

// RateLimiter registers a named rate limiter for @throttle(name: "name").
func (b *Builder) RateLimiter(name string, fn RateLimiterFunc) *Builder {
	b.check("rate limiter", name, fn == nil)
	b.rateLimiters[name] = fn
	return b
}

// Build loads and validates the schema, plans every field and returns a Server. Errors name the
// offending type, field or directive.
func (b *Builder) Build() (*Server, error) {
	if len(b.errs) > 0 {
		return nil, errors.Join(b.errs...)
	}
	var sources []*ast.Source
	switch {
	case b.cfg.SchemaPath != "":
		loaded, err := loadSchemaFile(b.cfg.SchemaPath)
		if err != nil {
			return nil, err
		}
		sources = loaded
	case b.cfg.SchemaSDL != "":
		sources = []*ast.Source{{Name: "schema.graphql", Input: b.cfg.SchemaSDL}}
	default:
		return nil, errors.New("lighthouse: Config needs a SchemaPath or a SchemaSDL")
	}

	info, err := buildSchemaInfo(sources, schemaSettings{
		paginationDefaultCount: b.cfg.PaginationDefaultCount,
		paginationMaxCount:     b.cfg.PaginationMaxCount,
		environment:            b.cfg.Environment,
		features:               b.cfg.Features,
	})
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:           b.cfg,
		info:          info,
		schema:        info.schema,
		resolvers:     b.resolvers,
		batches:       b.batches,
		methods:       b.methods,
		scopes:        b.scopes,
		builders:      b.builders,
		scalars:       b.scalars,
		models:        b.models,
		typeResolvers: copyMap(b.typeResolvers),
		softDeletes:   copyMap(b.softDeletes),
		morphMap:      b.morphMap,
		globalScopes:  b.globalScopes,
		builderFns:    b.methodsByName,
		complexities:  b.complexities,
		validators:    b.validators,
		rateLimiters:  b.rateLimiters,
		limiter:       newRateLimiter(),
	}
	if s.cfg.Validator == nil {
		s.cfg.Validator = DefaultValidator{}
	}
	for typeName := range info.softDeleteTypes {
		if model := s.modelForType(typeName); s.softDeletes[model.name] == "" {
			s.softDeletes[model.name] = "deleted_at"
		}
	}
	if err := s.bindTypeResolvers(); err != nil {
		return nil, err
	}
	if err := s.plan(); err != nil {
		return nil, err
	}
	return s, nil
}

// lookupByName finds a registered function by the name a directive gives: as written, without a
// "@method" suffix, then by class basename, also against the basenames of functions registered
// under class names.
func lookupByName[T any](registered map[string]T, name string) (T, bool) {
	if fn, ok := registered[name]; ok {
		return fn, true
	}
	short := name
	for i := len(short) - 1; i >= 0; i-- {
		if short[i] == '@' {
			short = short[:i]
			break
		}
	}
	if fn, ok := registered[short]; ok {
		return fn, true
	}
	base := classBasename(short)
	if fn, ok := registered[base]; ok {
		return fn, true
	}
	// A function registered under a class name matches by its basename too.
	for key, fn := range registered {
		if classBasename(strings.SplitN(key, "@", 2)[0]) == base {
			return fn, true
		}
	}
	var zero T
	return zero, false
}

func copyMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
