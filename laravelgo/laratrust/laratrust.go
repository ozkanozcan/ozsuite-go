// Package laratrust is the Laravel Go adapter of the laratrust core module
// (github.com/ozkanozcan/ozsuite-go/laratrust): roles, permissions and teams
// on the framework's database, with the cache, events, middleware, view
// sharing and console commands.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package santigarcor/laratrust.
//
// Install it in bootstrap/app.go and run `migrate`:
//
//	Packages: []laravel.Package{laratrust.New()},
//
// Then reach the engine from any context with [From]:
//
//	user := laratrust.From(ctx).User(laratrust.User(currentUser.ID))
//	ok, err := user.HasRole(ctx, "admin|editor")
//
// and protect routes with [Role], [Permission] and [Ability].
package laratrust

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Laratrust is the engine.
	Laratrust = core.Laratrust
	// Settings are the engine settings.
	Settings = core.Settings
	// Subject is the holder of roles and permissions.
	Subject = core.Subject
	// Record is a role, permission or team row.
	Record = core.Record
	// NewRecord holds the fields of a record to create.
	NewRecord = core.NewRecord
	// Kind is the kind of a record.
	Kind = core.Kind
	// UserHandle is one subject's checks and assignments.
	UserHandle = core.UserHandle
	// RoleHandle is a role's permissions.
	RoleHandle = core.RoleHandle
	// Requirement is what a route requires.
	Requirement = core.Requirement
	// Snapshot is a subject's role and permission names.
	Snapshot = core.Snapshot
	// SeederConfig says which roles and permissions the seeder creates.
	SeederConfig = core.SeederConfig
)

// Kinds of record.
const (
	KindRole       = core.KindRole
	KindPermission = core.KindPermission
	KindTeam       = core.KindTeam
)

// Errors of the core module, for errors.Is.
var (
	// ErrNotFound means a role, permission or team does not exist.
	ErrNotFound = core.ErrNotFound
	// ErrDuplicate means the name is taken.
	ErrDuplicate = core.ErrDuplicate
)

// User returns a subject of the default "users" type.
func User(id int64) Subject { return core.User(id) }

// Config is the package configuration, read from the environment by Register.
// Change single fields with the functions given to [New].
type Config struct {
	// Settings are the engine settings.
	Settings Settings
	// UserType is the user_type stored for your users (LARATRUST_USER_TYPE).
	UserType string
	// SeederFile is the JSON file laratrust:seeder reads (LARATRUST_SEEDER_FILE).
	SeederFile string
}

// Service is the value Register adds to the application's services.
type Service struct {
	// Engine is the engine on the database store.
	Engine *Laratrust
	// Config is the configuration it was built from.
	Config Config
}

// Package installs Laratrust. Add it to laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it is
// read from the environment:
//
//	laratrust.New(func(c *laratrust.Config) { c.Settings.Teams = true })
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the LARATRUST_* environment variables, applies the configure
// functions, checks the result and registers the migration, the commands and
// the Service. An invalid value returns an error, so the application refuses
// to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	s := core.DefaultSettings()
	s.Cache = core.CacheSettings{
		Enabled:           env.Bool("LARATRUST_ENABLE_CACHE", false),
		ExpirationSeconds: env.Int("LARATRUST_CACHE_EXPIRATION", 3600),
	}
	s.Teams = env.Bool("LARATRUST_TEAMS", false)
	s.TeamsStrictCheck = env.Bool("LARATRUST_TEAMS_STRICT_CHECK", false)
	s.Tables = core.Tables{
		Roles:          env.String("LARATRUST_TABLE_ROLES", "roles"),
		Permissions:    env.String("LARATRUST_TABLE_PERMISSIONS", "permissions"),
		Teams:          env.String("LARATRUST_TABLE_TEAMS", "teams"),
		RoleUser:       env.String("LARATRUST_TABLE_ROLE_USER", "role_user"),
		PermissionUser: env.String("LARATRUST_TABLE_PERMISSION_USER", "permission_user"),
		PermissionRole: env.String("LARATRUST_TABLE_PERMISSION_ROLE", "permission_role"),
	}
	s.ForeignKeys = core.ForeignKeys{
		User:       env.String("LARATRUST_FOREIGN_KEY_USER", "user_id"),
		Role:       env.String("LARATRUST_FOREIGN_KEY_ROLE", "role_id"),
		Permission: env.String("LARATRUST_FOREIGN_KEY_PERMISSION", "permission_id"),
		Team:       env.String("LARATRUST_FOREIGN_KEY_TEAM", "team_id"),
	}
	s.Handling = core.Handling{
		Redirect:           env.String("LARATRUST_MIDDLEWARE_HANDLING", "abort") == "redirect",
		AbortCode:          env.Int("LARATRUST_ABORT_CODE", 403),
		AbortMessage:       env.String("LARATRUST_ABORT_MESSAGE", core.DefaultSettings().Handling.AbortMessage),
		RedirectURL:        env.String("LARATRUST_REDIRECT_URL", "/home"),
		RedirectMessageKey: env.String("LARATRUST_REDIRECT_MESSAGE_KEY", "error"),
		RedirectMessage:    env.String("LARATRUST_REDIRECT_MESSAGE", ""),
	}
	s.PermissionsAsGates = env.Bool("LARATRUST_PERMISSIONS_AS_GATES", false)
	cfg := Config{
		Settings:   s,
		UserType:   env.String("LARATRUST_USER_TYPE", core.DefaultUserType),
		SeederFile: env.String("LARATRUST_SEEDER_FILE", "config/laratrust_seeder.json"),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("laratrust: %w", err)
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := cfg.Settings.Validate(); err != nil {
		return fmt.Errorf("laratrust: %w", err)
	}

	app.Migrations(migration(cfg.Settings))
	app.Commands(commands()...)
	app.Services(&Service{Engine: core.New(NewStore(cfg.Settings)), Config: cfg})
	return nil
}

// From returns the engine of the installed package. Like laravel.ServicesOf it
// panics when the package is not installed.
func From(ctx context.Context) *Laratrust {
	return laravel.ServicesOf[*Service](ctx).Engine
}

// ConfigFrom returns the configuration of the installed package.
func ConfigFrom(ctx context.Context) Config {
	return laravel.ServicesOf[*Service](ctx).Config
}
