// Package revisionable is the Laravel Go adapter of the revisionable core
// module (github.com/ozkanozcan/ozsuite-go/revisionable): a revision history
// for your models, stored in a revisions table with the old and new value of
// every changed column and the user who changed it.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package venturecraft/revisionable.
//
// Install it in bootstrap/app.go with the models to track; it registers the
// revisions migration, the REVISIONABLE_* configuration and the model event
// listeners:
//
//	Packages: []laravel.Package{
//		revisionable.New(revisionable.Track[Article](), revisionable.Track[Comment]()),
//	},
//
// A model chooses its options by implementing [OptionsProvider]; without it
// every changed column is tracked:
//
//	func (Article) RevisionOptions() revisionable.Options {
//		return revisionable.Options{DontKeep: []string{"views"}, HistoryLimit: 500}
//	}
//
// Read the history with [History] and show it with [FieldName], [OldValue] and
// [NewValue].
package revisionable

import (
	"context"
	"fmt"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/revisionable"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Options are the per-model switches of revision history.
	Options = core.Options
	// FieldChange is one changed column with both values as text.
	FieldChange = core.FieldChange
	// NewRevision is a revision row before it is stored.
	NewRevision = core.NewRevision
	// UpdatePlan says which revisions to store and how many old ones to prune.
	UpdatePlan = core.UpdatePlan
	// Related is the outcome of resolving a foreign key.
	Related = core.Related
)

// FormatValue formats a stored value with a PHP package style formatter.
func FormatValue(key string, value *string, formats map[string]string) *string {
	return core.FormatValue(key, value, formats)
}

// NormalizeJSON sorts the keys of JSON text so formatting changes are not
// changes.
func NormalizeJSON(text string) string { return core.NormalizeJSON(text) }

// Config is the application-wide configuration, read from the environment by
// Register (the PHP package keeps it in config/revisionable.php).
type Config struct {
	// Enabled turns revision history on for the application
	// (REVISIONABLE_ENABLED, default true).
	Enabled bool
	// AdditionalFields are columns of the revised model copied into every
	// revision when the model has the column (REVISIONABLE_ADDITIONAL_FIELDS,
	// comma separated). Add them, nullable, to the revisions table with your
	// own migration.
	AdditionalFields []string
}

// DefaultConfig is used when the package is not installed.
func DefaultConfig() Config { return Config{Enabled: true} }

// Service is the value Register adds to the application's services.
type Service struct {
	// Config is the application-wide configuration.
	Config Config
}

// From returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

func configFrom(ctx context.Context) (cfg Config) {
	defer func() {
		if recover() != nil {
			cfg = DefaultConfig()
		}
	}()
	return From(ctx).Config
}

// Tracker registers the listeners of one model. Create one with [Track].
type Tracker struct {
	listeners []laravel.Listener
}

// Track tracks the revisions of model M: its updates always, its creations and
// deletions when the model's Options turn them on. The listeners run after the
// write, so a failed write stores no revision. Writes that dispatch no model
// events (query writes, event.Muted contexts) store none.
func Track[M any]() Tracker {
	return Tracker{listeners: []laravel.Listener{
		laravel.Listen(func(ctx context.Context, e model.Updated[M]) error {
			_, err := RecordUpdate(ctx, e)
			return err
		}),
		laravel.Listen(func(ctx context.Context, e model.Created[M]) error {
			_, err := RecordCreated(ctx, e.Model)
			return err
		}),
		laravel.Listen(func(ctx context.Context, e model.Deleted[M]) error {
			_, err := RecordDeleted(ctx, e.Model)
			return err
		}),
	}}
}

// Package installs revision history. Add it to laravel.Options.Packages.
type Package struct {
	trackers  []Tracker
	configure []func(*Config)
}

// New returns the package for the tracked models. Use [Package.Configure] to
// change the configuration after it is read from the environment.
func New(trackers ...Tracker) *Package { return &Package{trackers: trackers} }

// Configure adds functions that change the configuration after it is read
// from the environment, and returns the package.
func (p *Package) Configure(change ...func(*Config)) *Package {
	p.configure = append(p.configure, change...)
	return p
}

// Register reads the REVISIONABLE_* environment variables, registers the
// service, the listeners of the tracked models and the revisions migration. It
// is idempotent.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Enabled: env.Bool("REVISIONABLE_ENABLED", true),
	}
	for _, field := range env.List("REVISIONABLE_ADDITIONAL_FIELDS") {
		if field = strings.TrimSpace(field); field != "" {
			cfg.AdditionalFields = append(cfg.AdditionalFields, field)
		}
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("revisionable: %w", err)
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	app.Services(&Service{Config: cfg})
	app.Migrations(Migration())
	for _, tracker := range p.trackers {
		app.Listeners(tracker.listeners...)
	}
	return nil
}

// Migration returns the migration that creates the revisions table, for
// applications that register migrations themselves instead of installing the
// package.
func Migration() db.Migration {
	return db.Migration{Name: "2013_04_09_062329_create_revisions_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "revisions", func(t *db.Blueprint) {
			t.ID()
			t.String("revisionable_type")
			t.BigInteger("revisionable_id").Unsigned()
			t.BigInteger("user_id").Unsigned().Nullable()
			t.String("key")
			t.Text("old_value").Nullable()
			t.Text("new_value").Nullable()
			t.Timestamps()
			t.Index("revisionable_id", "revisionable_type")
		})
	}}
}
