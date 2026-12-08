# laravelgo/agent

User agent parsing for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[agent](../../agent) core module. Part of OzSuite for Go.

Laravel Go counterpart of [jenssegers/agent](https://github.com/jenssegers/agent) by Jens Segers, built on
[Mobile Detect](https://github.com/serbanghita/Mobile-Detect) and
[Crawler Detect](https://github.com/JayBizzle/Crawler-Detect). Credit goes to their authors.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework
code lives in this module and the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/agent
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/agent"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{agent.New()},
	}
}
```

`agent.New` accepts functions that change the settings after they are read from the environment:
`agent.New(func(c *agent.Config) { c.Middleware = false })`.

## Usage

`agent.Request` is the equivalent of the PHP `Agent` facade:

```go
route.Get("/", func(r *web.Request) *web.Response {
	a := agent.Request(r)
	if a.IsMobile() {
		return web.Redirect("/m")
	}
	if a.IsRobot() {
		log.Println("robot:", a.Robot())
	}

	return web.View("home", map[string]any{"browser": a.Browser(), "languages": a.Languages()})
})
```

The package registers a middleware on the web and API stacks that parses the request once and keeps the `Agent` in the
request context (`agent.FromContext`). Without it `Request` parses on every call. Everything the core offers is on the
`Agent`: `Browser`, `Platform`, `Device`, `Version`, `Is`, `Match`, `DeviceType`, `Languages`, `Parse`. See the
[core README](../../agent/README.md).

To parse a user agent that is not the current request's (jobs, logs), use `agent.From(ctx).Parse(userAgent)` or
`agent.Parse(userAgent, agent.WithHeader("Accept-Language", "tr"))`.

### Template functions

Available in every view while the middleware is on (an empty agent, so desktop, otherwise):

```html
{{ if isMobile }}<a href="/app">Get the app</a>{{ end }}
<body class="{{ deviceType }} {{ browser }}">
{{ if agentIs "Safari" }}...{{ end }}
{{ (agent).Version "Safari" }}
```

`agent`, `isMobile`, `isTablet`, `isPhone`, `isDesktop`, `isRobot`, `deviceType`, `browser`, `platform`, `agentIs`.
A function with the same name in your own `ViewFuncs` replaces these.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `AGENT_MIDDLEWARE` | `true` | Install the middleware on the web and API stacks. Also `Config.Middleware`. |

When off, add `agent.Middleware{}` to a route group yourself if you want the template functions.

## Coverage of jenssegers/agent

Estimated 80% overall (detection API in the core, Laravel integration here).

| Feature | Status |
| --- | --- |
| Service provider (singleton `agent`, alias) | done as the package service, `From(ctx)` |
| `Agent` facade | done as `agent.Request(r)` |
| Agent bound to the current request (`$app['request']->server()`) | done by the middleware and `Request` |
| Detection API | see the core module |
| Blade usage | done as template functions |
| Auto discovery (`extra.laravel`) | not applicable, list the package in `Options.Packages` |
| Facade alias in `config/app.php` | not applicable |

## Testing

```shell
go test ./...
```

The tests use `laraveltest` and need no network or database.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
