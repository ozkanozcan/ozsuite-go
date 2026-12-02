# Common brief for module implementers (read fully before coding)

Repo: ~/Documents/www/ozsuite-go (git repo, Go workspace via go.work, Go 1.27.1 installed).
Read docs/PROJECT.md (Turkish; it is the binding convention list) and docs/DECISIONS.md first.

Laravel Go framework source is in the module cache:
  $(go env GOMODCACHE)/go.laravel.com@v0.1.0
Key docs there: docs/packages.md (Register, Configuration, Services, Testing packages),
docs/notifications.md (sections "Package channels" / "Writing a channel" / "Testing"),
docs/validation.md ("Custom rules"). Use `go doc` on go.laravel.com packages to get exact
signatures; never guess an API - if it does not compile, read the source.

Facts already verified:
- `laravel.Package` interface: `Register(app *laravel.Registrar) error` (may be called more than once; must be idempotent).
- Registrar: `Env() *config.Env` (env.String/Bool/Int/Require...), `Services(any)`, `NotificationChannels(...notification.Channel)`.
- `notification.NewChannel[N, R comparable, M](name string, route func(N) R, send func(ctx, R, M) error) notification.Channel`.
  Message type M may have `Validate() error`; a send error with `Permanent() bool == true` stops retries.
  Route and message must round-trip through JSON (queued). Zero route skips the channel.
- Read services back with `laravel.ServicesOf[*T](ctx)` (check exact name with go doc).
- Tests: `laraveltest.New(t, laravel.Options{Packages: ...}, laraveltest.Env(map[string]string{...}))`, `notificationtest`.

Layout for module <p>:
- Core: ~/Documents/www/ozsuite-go/<p>/ (module github.com/ozkanozcan/ozsuite-go/<p>, go 1.24, stdlib only, package <p>).
- Adapter: ~/Documents/www/ozsuite-go/laravelgo/<p>/ (module .../laravelgo/<p>, go 1.27, package <p>,
  imports core as `core "github.com/ozkanozcan/ozsuite-go/<p>"`, re-exports needed core types via aliases).
  go.mod already exists with `require github.com/ozkanozcan/ozsuite-go/<p> v0.0.0`; keep that line (go.work resolves it).
  Add go.laravel.com v0.1.0 with `go get go.laravel.com@v0.1.0` run inside the adapter dir; keep go.sum.

Rules:
- Idiomatic Go, context.Context first param on every network call, typed errors (`*APIError` with Permanent()),
  exported sentinel errors, no global mutable state, no init(), doc comments on every exported identifier.
- Tests: httptest fake servers only, never real network. Table-driven where natural. Cover: request shape
  (method, path, headers/auth, body/params), success parsing, every documented provider error code path,
  config validation, context cancellation, adapter Register (env read, missing env -> error), adapter channel
  send end to end through laraveltest + notification against an httptest server.
- README.md per module (core and adapter), in English (Go ecosystem), with: install, core usage, Laravel Go
  usage (bootstrap/app.go Packages entry, .env keys, notification example with Messages + Notifiable method),
  error handling, testing note. State it is a community package, not an official Laravel package.
- NO em dash character anywhere (U+2014). Use "-". Also avoid en dash.
- NO AI attribution anywhere. No real API keys; put placeholders in an .env.example inside the adapter dir.
- Only touch files inside your own module directories (<p>/ and laravelgo/<p>/). Do NOT edit go.work, docs/, or
  other modules. Do NOT git commit, push, or tag.
- Done = in both dirs: `gofmt -l .` empty, `go vet ./...` and `go test ./...` pass (run from inside each module dir).

Report back (concise, under 300 words): files created, public API summary (types/functions), env var names,
test count and the exact final vet/test output lines, any deviation from Rust crate behavior or open questions.

## Addendum (second batch)
- go.mod, go.sum (copied from laravelgo/netgsm) and LICENSE already exist in both of your module dirs; go.work
  already lists them and has the local `replace` for the core. Do NOT run `go get` for the core module. If you
  need a new third-party dependency in the adapter, stop and report instead (core must stay stdlib only).
  After writing code run `go mod tidy` ONLY if vet/test complain about go.sum; never change the `require` line
  of the core module (`v0.0.0`).
- Add a CHANGELOG.md in each module dir with a "v0.1.0 - Initial release" entry.
- Reference implementation for structure, naming, error style, tests and README layout: netgsm/ and laravelgo/netgsm/.
- If the package has no HTTP provider, the HTTP-specific rules (APIError, WithHTTPClient, httptest) do not apply.
- The tracker https://package-port.laravel.cloud lists the PHP package this ports; the README must name the PHP
  package it corresponds to and state honestly what is and is not covered.

## Addendum (third batch: packages that wrap a mature library)
- For these packages the "core is stdlib only" rule is relaxed: the core may depend on ONE named, mature,
  permissively licensed library (given in your task). No other third-party dependencies. Rendering (PNG via
  image/png, SVG, HTML) is done with the standard library where practical.
- Add the dependency with `go get <module>@<version>` inside the core dir (GOWORK=off is fine there).
  For the adapter: its go.mod requires the unpublished core at v0.0.0, so `go mod tidy` cannot fetch it. To
  refresh the adapter's go.mod/go.sum, temporarily add `replace github.com/ozkanozcan/ozsuite-go/<p> => ../../<p>`
  to the adapter go.mod, run `GOWORK=off go mod tidy`, then REMOVE the replace line again and confirm
  `go vet ./...` and `go test ./...` pass in the workspace. The core `require ... v0.0.0` line must remain.
- The README must say which library does the underlying work and link it; the value this package adds is the
  PHP-package-like API and the Laravel Go integration (config from .env, service, view funcs, validation
  rules, responses). State the PHP package feature coverage honestly in a "Coverage" table: supported /
  not supported.
