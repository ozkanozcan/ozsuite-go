// Package uuid is the Laravel Go adapter of the uuid core module
// (github.com/ozkanozcan/ozsuite-go/uuid): UUID versions 1, 3, 4, 5, 6, 7 and 8,
// a validation rule, model hooks that fill a UUID key or column when a row is
// created, column types for binary and SQL Server storage, and Blueprint
// helpers for binary UUID columns.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package webpatser/laravel-uuid (HasUuids, HasBinaryUuids, UuidCast,
// BinaryUuidCast and BinaryUuidMigrations).
//
// Install it in bootstrap/app.go to read the UUID_* defaults from the
// environment:
//
//	Packages: []laravel.Package{uuid.New()},
//
// Then let a model fill a UUID column by implementing [Uuidable] and
// forwarding the framework's Creating hook to [Creating]:
//
//	func (u *User) UuidFields() []uuid.Field { return []uuid.Field{uuid.Text(&u.UUID)} }
//	func (u *User) Creating(ctx context.Context) error { return uuid.Creating(ctx, u) }
//
// The package does not need to be installed for the hooks to work: without it
// the defaults of [DefaultConfig] apply.
package uuid

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/uuid"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Uuid is a 128 bit identifier. It is a column type (stored as text) and
	// marshals to JSON as text.
	Uuid = core.Uuid
	// BinaryUuid is a Uuid stored as 16 bytes, the counterpart of
	// BinaryUuidCast.
	BinaryUuid = core.BinaryUuid
	// SqlServerGuid is a Uuid stored in SQL Server's uniqueidentifier byte
	// order.
	SqlServerGuid = core.SqlServerGuid
	// Option adjusts [Generate].
	Option = core.Option
)

// Namespaces and the nil UUID of the core module.
const (
	// NSDNS is the namespace for fully qualified domain names.
	NSDNS = core.NSDNS
	// NSURL is the namespace for URLs.
	NSURL = core.NSURL
	// NSOID is the namespace for ISO object identifiers.
	NSOID = core.NSOID
	// NSX500 is the namespace for X.500 distinguished names.
	NSX500 = core.NSX500
	// NIL is the nil UUID.
	NIL = core.NIL
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidUuid means a string is not a UUID.
	ErrInvalidUuid = core.ErrInvalidUuid
	// ErrInvalidLength means binary input is not 16 bytes.
	ErrInvalidLength = core.ErrInvalidLength
	// ErrInvalidGuid means a string is not a SQL Server GUID.
	ErrInvalidGuid = core.ErrInvalidGuid
	// ErrNameRequired means a version 3 or 5 UUID needs a name.
	ErrNameRequired = core.ErrNameRequired
	// ErrNamespaceRequired means a version 3 or 5 UUID needs a namespace.
	ErrNamespaceRequired = core.ErrNamespaceRequired
	// ErrUnsupportedVersion means version 2 was requested.
	ErrUnsupportedVersion = core.ErrUnsupportedVersion
	// ErrInvalidVersion means the version is not 1, 3, 4, 5, 6, 7 or 8.
	ErrInvalidVersion = core.ErrInvalidVersion
)

// Generate creates a UUID of any version, see the core module.
func Generate(version int, opts ...Option) (Uuid, error) { return core.Generate(version, opts...) }

// Parse reads the strict 8-4-4-4-12 form.
func Parse(s string) (Uuid, error) { return core.Parse(s) }

// Import reads a UUID leniently, like the PHP library.
func Import(s string) (Uuid, error) { return core.Import(s) }

// Validate reports whether s is in the 8-4-4-4-12 form.
func Validate(s string) bool { return core.Validate(s) }

// WithNode, WithName, WithNamespace and WithData are the options of Generate.
var (
	// WithNode sets the node of a version 1 or 6 UUID.
	WithNode = core.WithNode
	// WithName sets the name of a version 3 or 5 UUID.
	WithName = core.WithName
	// WithNamespace sets the namespace of a version 3 or 5 UUID.
	WithNamespace = core.WithNamespace
	// WithData sets the data of a version 8 UUID.
	WithData = core.WithData
)

// DefaultVersion is the version models get when nothing else is configured:
// 7, which sorts by creation time and suits database keys.
const DefaultVersion = 7

// Config is the application-wide UUID configuration, read from the
// environment by Register. Change single fields with the functions given to
// [New].
type Config struct {
	// Version is the version models generate when a [Field] does not choose
	// one (UUID_VERSION, default 7). It can be 1, 4, 6, 7 or 8: version 3 and
	// 5 need a name, so they are chosen per field with [Field.WithGenerator].
	Version int
	// Node is the node used for version 1 and 6 values, as 12 hexadecimal
	// digits (UUID_NODE, default empty = a random node).
	Node string
}

// DefaultConfig returns the configuration used when no environment variable is
// set.
func DefaultConfig() Config { return Config{Version: DefaultVersion} }

// validate checks the configuration.
func (c Config) validate() error {
	switch c.Version {
	case 1, 4, 6, 7, 8:
	default:
		return fmt.Errorf("uuid: UUID_VERSION must be 1, 4, 6, 7 or 8, got %d", c.Version)
	}
	if c.Node != "" && !core.ValidNode(c.Node) {
		return fmt.Errorf("uuid: UUID_NODE must be 12 hexadecimal digits")
	}

	return nil
}

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Config is the application-wide configuration.
	Config Config
}

// New generates a UUID of version, with the configured node for versions 1
// and 6. Version 0 means the configured default version. Versions 3 and 5 need
// the options [WithName] and [WithNamespace].
func (s *Service) New(version int, opts ...Option) (Uuid, error) {
	if version == 0 {
		version = s.Config.Version
	}
	if s.Config.Node != "" && (version == 1 || version == 6) {
		opts = append([]Option{core.WithNode(s.Config.Node)}, opts...)
	}

	return core.Generate(version, opts...)
}

// Package installs the UUID configuration. Add it to laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it is
// read from the environment:
//
//	uuid.New(func(c *uuid.Config) { c.Version = 4 })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the UUID_* environment variables, applies the configure
// functions, checks the result and registers the Service. It is idempotent. An
// invalid value (a bad number, an unsupported version, a malformed node)
// returns an error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Version: env.Int("UUID_VERSION", DefaultVersion),
		Node:    env.String("UUID_NODE", ""),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("uuid: %w", err)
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

// serviceFrom returns the installed service, or one with [DefaultConfig] when
// the package is not installed or ctx has no application.
func serviceFrom(ctx context.Context) (service *Service) {
	defer func() {
		if recover() != nil {
			service = &Service{Config: DefaultConfig()}
		}
	}()

	return From(ctx)
}
