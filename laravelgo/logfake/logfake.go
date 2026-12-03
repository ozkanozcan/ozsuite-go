// Package logfake is a fake logger for Laravel Go tests.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/logfake: it swaps the logger of a test
// application for a [Fake] that captures every line per channel and gives
// assertions over them. It is the Laravel Go counterpart of
// timacdonald/log-fake and a community package, not an official Laravel
// package.
//
// With the framework's test client, pass [Use] to laraveltest.New:
//
//	fake := logfake.New(t)
//	t.Cleanup(logfake.SetDefault(fake)) // when handlers log with slog.InfoContext
//	client := laraveltest.New(t, bootstrap.Options(), logfake.Use(fake))
//
//	client.Post("/login", creds).AssertOK()
//
//	fake.AssertLogged(func(e logfake.Entry) bool { return e.Message == "User logged in." })
//
// Without the test client, list [Install] in Options.Packages, or put the fake
// in Options.Logger with [Logger].
package logfake

import (
	"log/slog"
	"testing"

	core "github.com/ozkanozcan/ozsuite-go/logfake"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so tests import one package.
type (
	// Fake captures log lines per channel and stack.
	Fake = core.Fake
	// Channel captures the lines of one channel or stack.
	Channel = core.Channel
	// Entry is one captured log line.
	Entry = core.Entry
	// Context is the key-value data of a log line.
	Context = core.Context
	// TB is the part of testing.TB a fake needs.
	TB = core.TB
)

// Levels and helpers of the core module.
const (
	// LevelDebug is "debug".
	LevelDebug = core.LevelDebug
	// LevelInfo is "info".
	LevelInfo = core.LevelInfo
	// LevelNotice is "notice".
	LevelNotice = core.LevelNotice
	// LevelWarning is "warning".
	LevelWarning = core.LevelWarning
	// LevelError is "error".
	LevelError = core.LevelError
	// LevelCritical is "critical".
	LevelCritical = core.LevelCritical
	// LevelAlert is "alert".
	LevelAlert = core.LevelAlert
	// LevelEmergency is "emergency".
	LevelEmergency = core.LevelEmergency
	// DefaultChannelName is the default channel until Package.Register or
	// SetDefaultChannel changes it.
	DefaultChannelName = core.DefaultChannelName
)

// LevelName returns the lowercase name of a level, see the core module.
var LevelName = core.LevelName

// New returns a fake that reports assertion failures on t.
func New(t TB) *Fake { return core.New(t) }

// Logger returns the logger to put in laravel.Options.Logger so the
// application writes to the fake. Like a logger written by hand for that
// option, it is wrapped with web.LogHandler, so each line also carries the
// request id, the command, job or task, and the values added with log.With.
func Logger(f *Fake) *slog.Logger {
	return slog.New(web.LogHandler(f.Handler()))
}

// SetDefault makes [Logger] the process-wide slog default, which the
// package-level functions such as slog.InfoContext use, and returns a function
// that restores the previous one; pass it to t.Cleanup. Unlike the core
// module's Fake.SetDefault, the lines keep the request id and the values added
// with log.With. The framework sets the default itself when it runs commands,
// not in a test client, so handlers that log with slog.InfoContext need this.
// Tests that call it must not run in parallel.
func SetDefault(f *Fake) (restore func()) {
	prev := slog.Default()
	slog.SetDefault(Logger(f))

	return func() { slog.SetDefault(prev) }
}

// Use returns the laraveltest option that replaces the test application's
// logger with the fake:
//
//	laraveltest.New(t, bootstrap.Options(), logfake.Use(fake))
//
// A Logger set in the options is replaced, the LOG_ variables are ignored.
func Use(f *Fake) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Logger = Logger(f)
	})
}

// Package installs a [Fake] in a Laravel Go application as a package. Create it
// with [Install].
type Package struct {
	fake *Fake
}

// Install returns a package that sends the application's log records to f
// instead of the configured channels. List it in laravel.Options.Packages.
// Without a call to SetDefaultChannel on f, Register names the default channel
// after the first channel of LOG_CHANNEL ("stderr" when unset).
func Install(f *Fake) *Package { return &Package{fake: f} }

// Fake returns the fake the package installs.
func (p *Package) Fake() *Fake { return p.fake }

// Register replaces the logger handler of the application with the fake's.
// Handlers of Options.LogHandler still wrap it. It is safe to call more than
// once.
func (p *Package) Register(app *laravel.Registrar) error {
	if p.fake.DefaultChannel() == DefaultChannelName {
		if channels := app.Config().Log.Channels; len(channels) > 0 && channels[0].Name != "" {
			p.fake.SetDefaultChannel(channels[0].Name)
		}
	}
	app.LogHandler(func(slog.Handler) slog.Handler {
		return web.LogHandler(p.fake.Handler())
	})

	return nil
}
