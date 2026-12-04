// Package bouncer is roles and abilities for Laravel Go: the adapter of the
// framework-independent module github.com/ozkanozcan/ozsuite-go/bouncer, the Go
// counterpart of the PHP package silber/bouncer. A community package, not an
// official Laravel package.
//
// It reads its settings from the environment, creates the four tables with a
// migration, builds a [core.Bouncer] over a [SQLStore], registers it as a
// service and adds the bouncer:clean command. Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{bouncer.New()},
//
// then reach the bouncer from any context with [From], and protect routes with
// [CanAbility] and [RequiresRole].
package bouncer

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/bouncer"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Bouncer is the fluent API.
	Bouncer = core.Bouncer
	// Entity is a model as Bouncer sees it.
	Entity = core.Entity
	// Authority is implemented by your models.
	Authority = core.Authority
	// Scope is the tenant scope.
	Scope = core.Scope
	// Ability is a stored ability.
	Ability = core.Ability
	// Role is a stored role.
	Role = core.Role
	// AbilityAttributes are the extra attributes of a new ability.
	AbilityAttributes = core.AbilityAttributes
	// OwnerRule decides ownership.
	OwnerRule = core.OwnerRule
	// Tables are the table names.
	Tables = core.Tables
)

// Config is the package's settings. The environment fills it; functions passed
// to [New] may change it.
type Config struct {
	// Cache caches abilities and roles in the framework cache (BOUNCER_CACHE, on).
	Cache bool
	// AutoRefresh refreshes the cache after every change (BOUNCER_AUTO_REFRESH, on).
	AutoRefresh bool
	// RunBeforePolicies runs the clipboard before defined abilities (BOUNCER_RUN_BEFORE_POLICIES, off).
	RunBeforePolicies bool
	// Tables are the table names: BOUNCER_TABLE_PREFIX plus BOUNCER_TABLE_ABILITIES,
	// _ROLES, _ASSIGNED_ROLES and _PERMISSIONS.
	Tables Tables
	// Connection is the database connection (BOUNCER_CONNECTION), the default when empty.
	Connection string
	// EntityTables maps a model kind to the table of its records, for
	// bouncer:clean --orphaned (BOUNCER_ENTITY_TABLES, "posts:blog_posts,users:accounts").
	EntityTables map[string]string
}

// Package installs Bouncer. Add it to laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
	bouncer   *Bouncer
	store     *SQLStore
}

// New returns the package. Each configure function changes the settings read
// from the environment.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the settings, adds the migration, builds the bouncer and
// registers the service and the command. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Cache:             env.Bool("BOUNCER_CACHE", true),
		AutoRefresh:       env.Bool("BOUNCER_AUTO_REFRESH", true),
		RunBeforePolicies: env.Bool("BOUNCER_RUN_BEFORE_POLICIES", false),
		Tables:            core.PrefixedTables(env.String("BOUNCER_TABLE_PREFIX", "")),
		Connection:        strings.TrimSpace(env.String("BOUNCER_CONNECTION", "")),
		EntityTables:      map[string]string{},
	}
	for field, name := range map[*string]string{
		&cfg.Tables.Abilities: "BOUNCER_TABLE_ABILITIES", &cfg.Tables.Roles: "BOUNCER_TABLE_ROLES",
		&cfg.Tables.AssignedRoles: "BOUNCER_TABLE_ASSIGNED_ROLES", &cfg.Tables.Permissions: "BOUNCER_TABLE_PERMISSIONS",
	} {
		if v := strings.TrimSpace(env.String(name, "")); v != "" {
			*field = v
		}
	}
	for _, pair := range env.List("BOUNCER_ENTITY_TABLES") {
		if kind, table, ok := strings.Cut(pair, ":"); ok && strings.TrimSpace(kind) != "" {
			cfg.EntityTables[strings.TrimSpace(kind)] = strings.TrimSpace(table)
		}
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	store, err := NewSQLStore(cfg.Tables)
	if err != nil {
		return err
	}
	store.connection = cfg.Connection
	for kind, table := range cfg.EntityTables {
		if err := store.WithEntityTable(kind, table); err != nil {
			return err
		}
	}
	p.store = store
	p.bouncer = core.New(store)
	if cfg.Cache {
		p.bouncer.SetCache(laravelCache{})
	}
	p.bouncer.SetAutoRefresh(cfg.AutoRefresh)
	p.bouncer.RunBeforePolicies(cfg.RunBeforePolicies)

	app.Services(p)
	app.Migrations(migration(cfg.Tables))
	app.Commands(&cleanCommand{p: p})

	return nil
}

// Bouncer returns the package's bouncer.
func (p *Package) Bouncer() *Bouncer { return p.bouncer }

// Store returns the SQL store.
func (p *Package) Store() *SQLStore { return p.store }

// From returns the installed package's bouncer from a context. It panics when
// the application did not list the package.
func From(ctx context.Context) *Bouncer { return laravel.ServicesOf[*Package](ctx).bouncer }

// laravelCache adapts the framework cache to [core.Cache].
type laravelCache struct{}

func (laravelCache) Get(ctx context.Context, key string) (string, bool, error) {
	return cache.Get[string](ctx, key)
}

func (laravelCache) Put(ctx context.Context, key, value string) error {
	return cache.Put(ctx, key, value, 30*24*time.Hour)
}

func (laravelCache) Forget(ctx context.Context, key string) error { return cache.Forget(ctx, key) }

func migration(t Tables) db.Migration {
	return db.Migration{Name: "2026_12_03_000001_create_bouncer_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, t.Abilities, func(b *db.Blueprint) {
			b.ID()
			b.String("name")
			b.String("title").Nullable()
			b.BigInteger("entity_id").Nullable()
			b.String("entity_type").Nullable()
			b.Boolean("only_owned").Default(false)
			b.JSON("options").Nullable()
			b.Integer("scope").Nullable().Index()
			b.Timestamps()
			b.Index("entity_id", "entity_type")
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, t.Roles, func(b *db.Blueprint) {
			b.ID()
			b.String("name")
			b.String("title").Nullable()
			b.Integer("scope").Nullable().Index()
			b.Timestamps()
			b.Unique("name", "scope")
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, t.AssignedRoles, func(b *db.Blueprint) {
			b.ID()
			b.BigInteger("role_id").Index()
			b.BigInteger("entity_id")
			b.String("entity_type")
			b.BigInteger("restricted_to_id").Nullable()
			b.String("restricted_to_type").Nullable()
			b.Integer("scope").Nullable().Index()
			b.Index("entity_id", "entity_type", "scope")
		}); err != nil {
			return err
		}
		return schema.Create(ctx, t.Permissions, func(b *db.Blueprint) {
			b.ID()
			b.BigInteger("ability_id").Index()
			b.BigInteger("entity_id").Nullable()
			b.String("entity_type").Nullable()
			b.Boolean("forbidden").Default(false)
			b.Integer("scope").Nullable().Index()
			b.Index("entity_id", "entity_type", "scope")
		})
	}}
}

type cleanCommand struct {
	p                  *Package
	unassigned, orphan bool
}

func (*cleanCommand) Name() string        { return "bouncer:clean" }
func (*cleanCommand) Description() string { return "Delete abilities that are no longer in use" }

func (c *cleanCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.unassigned, "unassigned", false, "Delete abilities not assigned to anyone")
	flags.BoolVar(&c.orphan, "orphaned", false, "Delete abilities for missing models")
}

func (c *cleanCommand) Run(ctx context.Context, cons *console.Console) error {
	rep, err := c.p.bouncer.Clean(ctx, core.CleanOptions{Unassigned: c.unassigned, Orphaned: c.orphan}, c.p.store.Lookup())
	if err != nil {
		return fmt.Errorf("bouncer: %w", err)
	}
	both := !c.unassigned && !c.orphan
	if c.unassigned || both {
		if rep.Unassigned > 0 {
			cons.Infof("Deleted %d unassigned abilities.", rep.Unassigned)
		} else {
			cons.Info("No unassigned abilities.")
		}
	}
	if c.orphan || both {
		if rep.Orphaned > 0 {
			cons.Infof("Deleted %d orphaned abilities.", rep.Orphaned)
		} else {
			cons.Info("No orphaned abilities.")
		}
	}
	return nil
}

// Constructors and values of the core module.
var (
	// NewEntity returns one record.
	NewEntity = core.NewEntity
	// Class returns a whole class of records.
	Class = core.Class
	// Any returns the wildcard entity.
	Any = core.Any
	// Everyone stands for every authority as a subject.
	Everyone = core.Everyone
	// ScopeTo returns a scope for a tenant id.
	ScopeTo = core.ScopeTo
	// Where builds a value constraint.
	Where = core.Where
	// WhereColumn builds a column constraint.
	WhereColumn = core.WhereColumn
	// Group groups constraints.
	Group = core.Group
	// PrefixedTables returns the default table names with a prefix.
	PrefixedTables = core.PrefixedTables
)

// Constraint is an ability constraint.
type Constraint = core.Constraint
