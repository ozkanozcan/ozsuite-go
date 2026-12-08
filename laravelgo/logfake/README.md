# laravelgo/logfake

A fake logger for [Laravel Go](https://laravel.com/go) tests: swap the application's logger for one that captures every
line per channel and stack, then assert on it. A thin adapter over the framework-independent [logfake](../../logfake)
core module. Part of OzSuite for Go.

**Laravel Go counterpart of [timacdonald/log-fake](https://github.com/timacdonald/log-fake)**, by Tim MacDonald and its
contributors. The assertions, channels, stacks, forgetting and shared context follow that package. The original MIT
notice is in [NOTICE](NOTICE).

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/logfake
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0.

## Usage

With the framework's test client, pass `logfake.Use` to `laraveltest.New`:

```go
import (
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/logfake"
)

func TestLogin(t *testing.T) {
	fake := logfake.New(t)
	t.Cleanup(logfake.SetDefault(fake)) // only for handlers that call slog.InfoContext and friends
	client := laraveltest.New(t, bootstrap.Options(), logfake.Use(fake))

	client.Post("/login", creds).AssertOK()

	fake.AssertLogged(func(e logfake.Entry) bool {
		return e.Level == "info" && e.Message == "User logged in." && e.Context["tenant"] == "acme"
	})
	fake.Channel("stderr").AssertNotLogged(func(e logfake.Entry) bool { return e.Level == "error" })
}
```

`Use` puts the fake in `laravel.Options.Logger`; the `LOG_` variables are ignored. The fake is wrapped with
`web.LogHandler`, so each line carries the request id, the command, job or task, and the values added with `log.With`,
like a line of the real logger. The framework's own lines (request lines, queries) are captured too.

`slog.InfoContext(r, ...)` calls the process-wide default logger, which the framework sets only when it runs commands,
not in a test client. `logfake.SetDefault(fake)` swaps it for the fake (with the same wrapper) and returns the restore
function; tests that use it must not run in parallel.

Outside the test client, list the package in `Options.Packages`, or set the logger yourself:

```go
laravel.Options{Packages: []laravel.Package{logfake.Install(fake)}}
laravel.Options{Logger: logfake.Logger(fake)}
```

`Install` replaces the handler of the configured channels through `Registrar.LogHandler` (an `Options.LogHandler` still
wraps it) and names the default channel after the first entry of `LOG_CHANNEL` (`stderr` when unset), unless you called
`SetDefaultChannel`. The framework writes every line to every channel, so the fake keeps them all in the default channel
(`fake.Channel("stderr")`); use `fake.Channel("name")` for lines your code sends to its own channels.

The types and the full API are those of the core module; see its [README](../../logfake/README.md) for the assertions,
stacks, on-demand channels, context and dumps.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `LOG_CHANNEL` | `stderr` | The first entry names the default channel when the package is installed with `Install`. Read through the framework's config; nothing else is read. |

## Coverage of timacdonald/log-fake

| Feature | Status |
| --- | --- |
| Swap the framework logger (`bind`) | done (`Use`, `Install`, `Logger`, `SetDefault`) |
| Channels, stacks, on-demand channels, forgetting, shared and per-channel context | done (core) |
| All assertions and `dump`, `dumpAll` | done (core); `dd`, `ddAll` not applicable |
| Service provider (package registration) and configuration | done (`Install`, `LOG_CHANNEL`) |
| Framework context (request id, `log.With`) on captured lines | done |
| Commands, routes, migrations, events | not applicable (the PHP package has none) |
| Custom drivers, `listen`, event dispatcher, non-string messages | not applicable or not done, see the core README |

Estimated coverage: about 90 percent of the PHP package's behavior including its Laravel integration.

## Testing

```shell
go test ./...
```

The tests boot the framework's test application in memory and never touch a real service.

## Credits

- [Tim MacDonald](https://github.com/timacdonald) and the contributors of
  [timacdonald/log-fake](https://github.com/timacdonald/log-fake), the package this one follows.

## License

MIT, see [LICENSE](LICENSE). The original package's MIT notice is in [NOTICE](NOTICE).
