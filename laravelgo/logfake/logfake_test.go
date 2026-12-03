package logfake_test

import (
	"context"
	"log/slog"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/log"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/logfake"
)

func routes() laravel.Options {
	return laravel.Options{Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
		route.Get("/login", func(r *web.Request) *web.Response {
			slog.InfoContext(log.With(r, "tenant", "acme"), "User logged in.", "id", 7)

			return web.Text("ok")
		})
		route.Get("/quiet", func(r *web.Request) *web.Response { return web.Text("quiet") })
	}}}
}

func is(message string) func(logfake.Entry) bool {
	return func(e logfake.Entry) bool { return e.Message == message }
}

func TestUseCapturesTheApplicationsLogs(t *testing.T) {
	fake := logfake.New(t)
	t.Cleanup(logfake.SetDefault(fake)) // handlers log through slog's default logger
	client := laraveltest.New(t, routes(), logfake.Use(fake))

	client.Get("/quiet").AssertOK()
	fake.AssertNotLogged(is("User logged in."))
	fake.AssertLogged(func(e logfake.Entry) bool { return e.Context["status"] != nil }) // the request line

	client.Get("/login").AssertOK()
	fake.AssertLogged(is("User logged in.")).
		AssertLoggedTimes(func(e logfake.Entry) bool { return e.Level == "info" }, 1)

	entry := fake.Channel("").Logged(is("User logged in."))[0]
	if entry.Context["id"] != int64(7) {
		t.Errorf("own attribute = %#v", entry.Context["id"])
	}
	if id, _ := entry.Context["request_id"].(string); id == "" {
		t.Errorf("no request id in %v", entry.Context)
	}
	if entry.Context["tenant"] != "acme" {
		t.Errorf("framework context (log.With) = %#v in %v", entry.Context["tenant"], entry.Context)
	}
}

func TestLoggerOptionWithoutTheTestClient(t *testing.T) {
	fake := logfake.New(t)
	options := routes()
	options.Logger = logfake.Logger(fake)
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	fake.Logger().Warn("direct")
	fake.AssertLogged(is("direct"))
}

func TestPackageReplacesTheConfiguredChannels(t *testing.T) {
	fake := logfake.New(t)
	pkg := logfake.Install(fake)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes:   routes().Routes,
	}, laraveltest.Env(map[string]string{"LOG_CHANNEL": "stdout"}))

	client.Get("/quiet").AssertOK()

	if pkg.Fake() != fake {
		t.Error("Fake()")
	}
	if fake.DefaultChannel() != "stdout" {
		t.Errorf("default channel = %q, want the first LOG_CHANNEL entry", fake.DefaultChannel())
	}
	// The framework's own request line went to the fake, not to stdout.
	fake.Channel("stdout").AssertLogged(func(e logfake.Entry) bool { return e.Context["status"] != nil })
}

func TestPackageKeepsAnExplicitDefaultChannel(t *testing.T) {
	fake := logfake.New(t).SetDefaultChannel("mine")
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{logfake.Install(fake)}})
	if fake.DefaultChannel() != "mine" {
		t.Errorf("default channel = %q", fake.DefaultChannel())
	}
}

func TestReexports(t *testing.T) {
	if logfake.LevelName(logfake.LevelNotice) != "notice" || logfake.DefaultChannelName != "null" {
		t.Error("re-exports")
	}
	levels := []slog.Level{logfake.LevelDebug, logfake.LevelInfo, logfake.LevelNotice, logfake.LevelWarning, logfake.LevelError, logfake.LevelCritical, logfake.LevelAlert, logfake.LevelEmergency}
	for i := 1; i < len(levels); i++ {
		if levels[i] <= levels[i-1] {
			t.Errorf("levels not increasing at %d", i)
		}
	}
	var _ context.Context = context.Background()
	var _ logfake.Context = logfake.Context{}
	var _ logfake.Channel
}
