// Package crosssearch is the Laravel Go adapter of the crosssearch core
// module (github.com/ozkanozcan/ozsuite-go/crosssearch): search several
// models at once and get one combined, ordered and paginated list of models,
// run through the framework's query builder.
//
// It is a community package, not an official Laravel package. It is the
// Laravel Go counterpart of protonemedia/laravel-cross-eloquent-search.
//
// Install it in bootstrap/app.go to read the CROSS_SEARCH_* defaults from the
// environment:
//
//	Packages: []laravel.Package{crosssearch.New()},
//
// Then add model queries, with the columns to search, and search:
//
//	results, err := crosssearch.NewSearch().
//		Add(model.Query[Post]().WhereEq("published", true), "title", "body").
//		Add(model.Query[Video](), "title", "comments.body").
//		OrderByRelevance().
//		Search(ctx, "laravel eloquent")
//
//	for _, r := range results {
//		if post, ok := crosssearch.As[Post](r); ok { ... }
//	}
//
// The package does not need to be installed for searches to work: without it
// the defaults of [DefaultConfig] apply.
package crosssearch

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/crosssearch"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Options are the settings of a search.
	Options = core.Options
	// Match is how a term is compared with a column.
	Match = core.Match
	// Order is how the combined results are sorted.
	Order = core.Order
	// FullTextOptions tune the full-text search of a model.
	FullTextOptions = core.FullTextOptions
	// FullTextMode is how a MySQL full-text search reads the terms.
	FullTextMode = core.FullTextMode
	// Dialect is a SQL dialect.
	Dialect = core.Dialect
)

// Matches, orders and full-text modes.
const (
	// MatchLike compares with LIKE (default).
	MatchLike = core.MatchLike
	// MatchExact compares with =.
	MatchExact = core.MatchExact
	// MatchSounds finds terms that sound alike.
	MatchSounds = core.MatchSounds
	// OrderAsc sorts by each model's order column, ascending (default).
	OrderAsc = core.OrderAsc
	// OrderDesc sorts by each model's order column, descending.
	OrderDesc = core.OrderDesc
	// OrderRelevance sorts the best matches first.
	OrderRelevance = core.OrderRelevance
	// FullTextNatural is natural language mode (default).
	FullTextNatural = core.FullTextNatural
	// FullTextBoolean is boolean mode.
	FullTextBoolean = core.FullTextBoolean
)

// Errors of the core module, for errors.Is.
var (
	// ErrNoSources means a search without any model.
	ErrNoSources = core.ErrNoSources
	// ErrNoColumns means a model without columns to search.
	ErrNoColumns = core.ErrNoColumns
	// ErrRelevanceRelation means ordering by relevance on a model that is
	// searched through a relation.
	ErrRelevanceRelation = core.ErrRelevanceRelation
	// ErrUnsupported means an option that is not available for the kind of
	// column or the database, such as full-text search through a relation.
	ErrUnsupported = core.ErrUnsupported
	// ErrInvalidOption means an option value that cannot be used.
	ErrInvalidOption = core.ErrInvalidOption
	// ErrInvalidIdentifier means a column or table name that is not a plain
	// identifier.
	ErrInvalidIdentifier = core.ErrInvalidIdentifier
	// ErrUnsupportedDriver means a database that is not SQLite, MySQL,
	// MariaDB or PostgreSQL.
	ErrUnsupportedDriver = core.ErrUnsupportedDriver
)

// ParseTerms splits input into search terms on spaces, keeping "quoted
// phrases" together.
func ParseTerms(input string) []string { return core.ParseTerms(input) }

// Config is the application-wide search configuration, read from the
// environment by Register. Change single fields with the functions given to
// [New].
type Config struct {
	// PerPage is the page size used when a page does not say
	// (CROSS_SEARCH_PER_PAGE, default 15).
	PerPage int
	// BeginWildcard puts a % before every term (CROSS_SEARCH_BEGIN_WILDCARD,
	// default false).
	BeginWildcard bool
	// EndWildcard puts a % after every term (CROSS_SEARCH_END_WILDCARD,
	// default true).
	EndWildcard bool
	// IgnoreCase compares case-insensitively (CROSS_SEARCH_IGNORE_CASE,
	// default false).
	IgnoreCase bool
	// EscapeLike treats % and _ in terms as plain characters
	// (CROSS_SEARCH_ESCAPE_LIKE, default false).
	EscapeLike bool
	// ParseTerms splits the input into terms (CROSS_SEARCH_PARSE_TERMS,
	// default true).
	ParseTerms bool
}

// DefaultConfig returns the configuration used when no environment variable
// is set: the defaults of the PHP package.
func DefaultConfig() Config {
	return Config{PerPage: 15, EndWildcard: true, ParseTerms: true}
}

func (c Config) validate() error {
	if c.PerPage < 1 {
		return fmt.Errorf("crosssearch: PerPage must be at least 1, got %d (CROSS_SEARCH_PER_PAGE)", c.PerPage)
	}
	return nil
}

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Config is the application-wide configuration.
	Config Config
}

// Package installs the search configuration. Add it to
// laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it
// is read from the environment:
//
//	crosssearch.New(func(c *crosssearch.Config) { c.IgnoreCase = true })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the CROSS_SEARCH_* environment variables, applies the
// configure functions, checks the result and registers the Service. It is
// idempotent. An invalid value (a bad number, a page size below 1) returns an
// error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		PerPage:       env.Int("CROSS_SEARCH_PER_PAGE", 15),
		BeginWildcard: env.Bool("CROSS_SEARCH_BEGIN_WILDCARD", false),
		EndWildcard:   env.Bool("CROSS_SEARCH_END_WILDCARD", true),
		IgnoreCase:    env.Bool("CROSS_SEARCH_IGNORE_CASE", false),
		EscapeLike:    env.Bool("CROSS_SEARCH_ESCAPE_LIKE", false),
		ParseTerms:    env.Bool("CROSS_SEARCH_PARSE_TERMS", true),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("crosssearch: %w", err)
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	app.Services(&Service{Config: cfg})
	return nil
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// configFrom returns the installed configuration, or DefaultConfig when the
// package is not installed or ctx has no application.
func configFrom(ctx context.Context) (cfg Config) {
	defer func() {
		if recover() != nil {
			cfg = DefaultConfig()
		}
	}()
	return From(ctx).Config
}
