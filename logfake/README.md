# logfake

A fake logger for Go tests: capture what the code under test logs, per channel or stack, and assert on it. Standard
library only (`log/slog`), no framework needed. Part of OzSuite for Go.

**Laravel Go counterpart of [timacdonald/log-fake](https://github.com/timacdonald/log-fake)**, by Tim MacDonald and its
contributors. The channels, stacks, forgetting, shared context and the assertions follow that package; the original MIT
notice is in [NOTICE](NOTICE). For Laravel Go tests use the adapter module, see [laravelgo/logfake](../laravelgo/logfake).

A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/logfake](../laravelgo/logfake) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/logfake
```

Requires Go 1.24 or newer.

## Usage

```go
func TestLogin(t *testing.T) {
	fake := logfake.New(t)
	svc := NewService(fake.Logger()) // any *slog.Logger, or fake.Handler() for a slog.Handler

	svc.Login("ann")

	fake.AssertLogged(func(e logfake.Entry) bool {
		return e.Level == "info" && e.Message == "User logged in." && e.Context["name"] == "ann"
	})
	fake.AssertNotLogged(func(e logfake.Entry) bool { return e.Level == "error" })
}
```

Assertions call `t.Errorf` (not `t.Fatalf`), so the test goes on and a chain of assertions reports every failure. They
return the fake or the channel, so they chain. An optional last argument replaces the failure text.

To catch the lines of code that uses the `slog` package-level functions, swap the default logger and restore it:

```go
t.Cleanup(fake.SetDefault())
```

Values of attributes keep what `slog` makes of them: integers are `int64`, a `slog.Group` becomes a nested
`logfake.Context` (`map[string]any`).

### Channels

A channel is a name; each has its own lines, context and forgotten count. Lines written through `fake.Logger()` go to
the default channel (`null`, change it with `SetDefaultChannel`).

```go
fake.Channel("slack").Error("Payment failed.", "order", 12)

fake.Channel("slack").AssertLogged(func(e logfake.Entry) bool { return e.Context["order"] == int64(12) })
fake.Channel("daily").AssertNothingLogged()
```

`fake.Channel("slack").Logger()` and `.Handler()` write straight into that channel. `Stack(channels, name)` returns a
stack (same channels in any order and same name give the same stack; its context is reset each time) and
`Build(config)` an on-demand channel. `ForgetChannel`, `ShareContext`, `AllLogs`, `Channels` work as in PHP.

### Assertions

| On a channel (and on the fake, for the default channel) | |
| --- | --- |
| `AssertLogged(match)` | at least one line matches |
| `AssertLoggedTimes(match, n)` | exactly n lines match |
| `AssertNotLogged(match)` | no line matches |
| `AssertNothingLogged()` | the channel is empty |
| `AssertWasForgotten()`, `AssertWasForgottenTimes(n)`, `AssertWasNotForgotten()` | forgotten count (not for stacks) |
| `AssertCurrentContext(map)`, `AssertCurrentContextFunc(fn)` | the context the channel carries now (not for stacks) |

On the fake: `AssertChannelIsCurrentlyForgotten(name)`, `AssertHasSharedContext(map)`, `AssertHasSharedContextFunc(fn)`.
`Dump(match)` and `DumpAll(match)` print the lines as JSON (to standard output, or `SetOutput`). Go has no `dd`: dump,
then stop the test yourself.

An `Entry` has `Level` (`debug`, `info`, `notice`, `warning`, `error`, `critical`, `alert`, `emergency`), `SlogLevel`,
`Message`, `Context`, `TimesChannelForgotten`, `Channel` and `Time`. `slog` has four levels; the package adds `LevelNotice`,
`LevelCritical`, `LevelAlert` and `LevelEmergency`, and `Channel.Notice`, `.Critical`, `.Alert`, `.Emergency` write them.

## Configuration

None: there are no environment variables. The Laravel Go adapter reads `LOG_CHANNEL` to name the default channel.

## Coverage of timacdonald/log-fake

| Feature | Status |
| --- | --- |
| Swap the logger (`bind`) | done (`Logger`, `Handler`, `SetDefault`; adapter: `Use`, `Install`) |
| Channels, `driver`, `stack`, `build`, `forgetChannel`, `getChannels`, `shareContext` | done |
| `withContext`, `withoutContext`, per-line context merging | done |
| `assertLogged`, `assertLoggedTimes`, `assertNotLogged`, `assertNothingLogged` | done |
| `assertWasForgotten`, `assertWasForgottenTimes`, `assertWasNotForgotten`, `assertChannelIsCurrentlyForgotten` | done |
| `assertCurrentContext`, `assertHasSharedContext` (array and closure forms) | done |
| `dump`, `dumpAll` | done |
| `dd`, `ddAll` | not applicable (no process exit in a Go test) |
| Stack misuse throws `RuntimeException` | done as a test failure |
| Eight PSR-3 log level helpers | done |
| `getDefaultDriver`, `setDefaultDriver` | done (`DefaultChannel`, `SetDefaultChannel`; no config repository) |
| `extend`, `listen`, event dispatcher, `write` | not applicable (no custom drivers or MessageLogged events in Go) |
| Messages as `Stringable`, `Arrayable`, `Jsonable` | not done (messages are strings) |

Estimated coverage: about 90 percent of the PHP package's behavior.

## Testing

```shell
go test ./...
```

## Credits

- [Tim MacDonald](https://github.com/timacdonald) and the contributors of
  [timacdonald/log-fake](https://github.com/timacdonald/log-fake), the package this one follows.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-logfake): I reply within one working day.

## License

MIT, see [LICENSE](LICENSE). The original package's MIT notice is in [NOTICE](NOTICE).
