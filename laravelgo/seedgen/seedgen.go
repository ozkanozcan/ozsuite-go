// Package seedgen is the Laravel Go adapter of the seedgen core module
// (github.com/ozkanozcan/ozsuite-go/seedgen): the iseed console command, which
// writes Laravel Go seeders from the rows that are already in your database.
//
// It is a community package, not an official Laravel package. It is the
// Laravel Go counterpart of orangehill/iseed, by Tihomir Opacic and the Orange
// Hill Development contributors.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{seedgen.New()},
//
// Then run the command:
//
//	laravel iseed users                  # database/seeders/users_table_seeder.go
//	laravel iseed users,posts --max=10 --orderby=id --exclude=password
//
// The command writes one seeder file per table and lists it in the All slice of
// database/seeders/seeders.go, which it creates when it is missing.
package seedgen

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/seedgen"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Table holds the rows of one table, ready to be written as a seeder.
	Table = core.Table
	// Options say how a seeder is written.
	Options = core.Options
	// Seeder is a generated seeder.
	Seeder = core.Seeder
	// BlobFormat is how binary columns are written.
	BlobFormat = core.BlobFormat
)

// Binary column formats.
const (
	// BlobHex writes hexadecimal text decoded by a helper function.
	BlobHex = core.BlobHex
	// BlobBase64 writes base64 text decoded by a helper function.
	BlobBase64 = core.BlobBase64
	// BlobEscaped writes a []byte conversion of an escaped string literal.
	BlobEscaped = core.BlobEscaped
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidName means a table, seeder or event name cannot be written
	// into a seeder.
	ErrInvalidName = core.ErrInvalidName
	// ErrRowWidth means a row does not have one value per column.
	ErrRowWidth = core.ErrRowWidth
	// ErrUnsupportedValue means a value has a type that cannot be written as
	// Go source.
	ErrUnsupportedValue = core.ErrUnsupportedValue
	// ErrUnknownPlaceholder means a custom stub uses an unknown placeholder.
	ErrUnknownPlaceholder = core.ErrUnknownPlaceholder
	// ErrInvalidSource means generated or edited text is not valid Go.
	ErrInvalidSource = core.ErrInvalidSource
	// ErrNoSeederList means seeders.go has no All list.
	ErrNoSeederList = core.ErrNoSeederList
	// ErrBlobFormat means an unknown binary format name.
	ErrBlobFormat = core.ErrBlobFormat
)

// Generate writes the seeder for rows you already have, without a database.
func Generate(t Table, opts Options) (Seeder, error) { return core.Generate(t, opts) }

// SeederName returns the db:seed name of the seeder for a table, such as
// "users_table_seeder".
func SeederName(table, prefix, suffix string) (string, error) {
	return core.SeederName(table, prefix, suffix)
}

// ParseBlobFormat parses "hex", "base64" or "escaped".
func ParseBlobFormat(text string) (BlobFormat, error) { return core.ParseBlobFormat(text) }

// Config is the package configuration, read from the environment by Register.
// Change single fields with the functions given to [New].
type Config struct {
	// Path is where seeders are written, relative to the application's base
	// path (ISEED_PATH, default "database/seeders"; `path` in iSeed).
	Path string
	// ChunkSize is the most rows in one insert (ISEED_CHUNK_SIZE, default 500;
	// `chunk_size` in iSeed).
	ChunkSize int
	// StubPath is a directory, relative to the base path, with your own
	// seed.stub (ISEED_STUB_PATH, default none; `stub_path` in iSeed).
	StubPath string
	// BlobFormat is how binary columns are written: hex, base64 or escaped
	// (ISEED_BLOB_FORMAT, default hex).
	BlobFormat BlobFormat
}

// DefaultConfig returns the configuration used when no environment variable
// is set.
func DefaultConfig() Config {
	return Config{Path: "database/seeders", ChunkSize: core.DefaultChunkSize, BlobFormat: core.BlobHex}
}

// Service is the value Register adds to the application's services. Use
// [From] to reach it.
type Service struct {
	// Config is the configuration Register ended up with.
	Config Config
}

// Package installs the iseed command. Add it to laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. The functions change the configuration after it is
// read from the environment:
//
//	seedgen.New(func(c *seedgen.Config) { c.ChunkSize = 100 })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the ISEED_* environment variables, applies the configure
// functions, checks the result and registers the Service and the iseed
// command. An invalid value returns an error, so the application refuses to
// start. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Path:       env.String("ISEED_PATH", "database/seeders"),
		ChunkSize:  env.Int("ISEED_CHUNK_SIZE", core.DefaultChunkSize),
		StubPath:   env.String("ISEED_STUB_PATH", ""),
		BlobFormat: env.Value("ISEED_BLOB_FORMAT", core.BlobHex, core.ParseBlobFormat),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("seedgen: %w", err)
	}
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg)
		}
	}
	if cfg.Path == "" {
		return fmt.Errorf("seedgen: the seeders path is empty: set ISEED_PATH, for example database/seeders")
	}
	if cfg.ChunkSize < 1 {
		return fmt.Errorf("seedgen: the chunk size must be at least 1, got %d", cfg.ChunkSize)
	}
	blobs, err := core.ParseBlobFormat(string(cfg.BlobFormat))
	if err != nil {
		return fmt.Errorf("seedgen: %w", err)
	}
	cfg.BlobFormat = blobs

	app.Services(&Service{Config: cfg})
	app.Commands(&iseedCommand{cfg: cfg})

	return nil
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}
