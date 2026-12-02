// Package hashids is the Laravel Go adapter of the hashids core module
// (github.com/ozkanozcan/ozsuite-go/hashids): Hashids ids compatible with PHP's
// vinkla/hashids, with named connections read from the environment, an
// application service, a validation rule and route parameter helpers.
//
// It is a community package, not an official Laravel package.
package hashids

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/hashids"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// DefaultAlphabet is the default Hashids alphabet.
const DefaultAlphabet = core.DefaultAlphabet

// DefaultConnection is the name of the connection that HASHIDS_SALT,
// HASHIDS_LENGTH and HASHIDS_ALPHABET describe.
const DefaultConnection = core.DefaultConnection

// Types of the core module, re-exported so applications import only this
// package.
type (
	// Hashids encodes and decodes numbers for one salt, length and alphabet.
	Hashids = core.Hashids
	// Connection is one named, configured encoder.
	Connection = core.Connection
	// ConnectionConfig holds the settings of one named connection.
	ConnectionConfig = core.ConnectionConfig
	// Manager holds the named connections and the default one.
	Manager = core.Manager
)

// Sentinel errors of the core module.
var (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrAlphabetTooShort means the alphabet has fewer than 16 unique characters.
	ErrAlphabetTooShort = core.ErrAlphabetTooShort
	// ErrAlphabetHasSpace means the alphabet contains a space.
	ErrAlphabetHasSpace = core.ErrAlphabetHasSpace
	// ErrNegativeLength means the minimum length is negative.
	ErrNegativeLength = core.ErrNegativeLength
	// ErrUnknownConnection means a connection name is not configured.
	ErrUnknownConnection = core.ErrUnknownConnection
	// ErrInvalidID means an id could not have been produced by the connection.
	ErrInvalidID = core.ErrInvalidID
	// ErrNoNumbers means there was nothing to encode.
	ErrNoNumbers = core.ErrNoNumbers
	// ErrInvalidHex means the input to EncodeHex is not hexadecimal.
	ErrInvalidHex = core.ErrInvalidHex
	// ErrNotSingle means an id holds several numbers where one was expected.
	ErrNotSingle = core.ErrNotSingle
)

// Config is the package's settings. Register reads the main connection from the
// environment; the configure functions given to [New] may change any field.
//
// The salt and the alphabet are key material: they are redacted from String,
// GoString and every fmt verb.
type Config struct {
	// Default names the default connection (HASHIDS_CONNECTION). Empty means
	// "main".
	Default string
	// Salt is the salt of the main connection (HASHIDS_SALT). Use the PHP
	// application's value to keep its ids.
	Salt string
	// Length is the minimum id length of the main connection (HASHIDS_LENGTH).
	Length int
	// Alphabet is the alphabet of the main connection (HASHIDS_ALPHABET).
	// Empty means the Hashids default.
	Alphabet string
	// Connections adds more named connections, like the connections array of
	// config/hashids.php. An entry named "main" replaces the one built from
	// Salt, Length and Alphabet.
	Connections map[string]ConnectionConfig
}

// String describes the settings with the salt and alphabet redacted.
func (c Config) String() string {
	return fmt.Sprintf("hashids.Config{Default: %q, Main: %s, Connections: %d}",
		c.Default, ConnectionConfig{Salt: c.Salt, Length: c.Length, Alphabet: c.Alphabet}, len(c.Connections))
}

// GoString is like [Config.String], so %#v never prints key material.
func (c Config) GoString() string { return c.String() }

// ManagerConfig returns the framework-independent settings: the main
// connection from the environment fields plus Connections.
func (c Config) ManagerConfig() core.ManagerConfig {
	connections := make(map[string]ConnectionConfig, len(c.Connections)+1)
	for name, cc := range c.Connections {
		connections[name] = cc
	}
	if _, ok := connections[DefaultConnection]; !ok {
		connections[DefaultConnection] = ConnectionConfig{Salt: c.Salt, Length: c.Length, Alphabet: c.Alphabet}
	}

	return core.ManagerConfig{Default: c.Default, Connections: connections}
}

// Package installs Hashids in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	manager   atomic.Pointer[core.Manager]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the connections are built, for
// example to add named connections.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the HASHIDS_* settings, applies the configure functions,
// builds every connection and registers the package as a service. It returns an
// error, which stops the application from starting, when a setting or an
// alphabet is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := configFromEnv(app.Env())
	if err != nil {
		return err
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	manager, err := core.NewManager(cfg.ManagerConfig())
	if err != nil {
		return err
	}
	p.manager.Store(manager)

	app.Services(p)

	return nil
}

// Manager returns the manager built by Register, or nil before that.
func (p *Package) Manager() *Manager { return p.manager.Load() }

// From returns the manager of the application that ctx carries, like the
// Hashids facade in PHP. Like laravel.ServicesOf it panics when the
// application did not install the package.
func From(ctx context.Context) *Manager {
	return laravel.ServicesOf[*Package](ctx).Manager()
}

func configFromEnv(env *config.Env) (Config, error) {
	cfg := Config{
		Default:  env.String("HASHIDS_CONNECTION", ""),
		Salt:     env.String("HASHIDS_SALT", ""),
		Alphabet: env.String("HASHIDS_ALPHABET", ""),
	}
	if raw, ok := env.Lookup("HASHIDS_LENGTH"); ok {
		length, err := strconv.Atoi(raw)
		if err != nil || length < 0 {
			return Config{}, fmt.Errorf("%w: HASHIDS_LENGTH must be a non-negative integer", ErrInvalidConfig)
		}
		cfg.Length = length
	}

	return cfg, nil
}
