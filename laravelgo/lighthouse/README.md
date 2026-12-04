# laravelgo/lighthouse

Laravel Go counterpart of nuwave/lighthouse: a schema-first GraphQL server for [Laravel Go](https://laravel.com/go).
You write `graphql/schema.graphql` with Lighthouse's directives (`@paginate`, `@hasMany`, `@create`, `@guard`,
`@rules`, ...) and the package serves it on a route, over the request's database connection and signed-in user. A
thin adapter over the framework-independent [lighthouse](../../lighthouse) core module. Part of OzSuite for Go.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework
code lives in this module, the core does not depend on it.

For the list of supported directives and what is missing, see the coverage table in the
[core README](../../lighthouse/README.md#coverage).

**PHP counterpart:** [nuwave/lighthouse](https://github.com/nuwave/lighthouse). Same schema, directives, generated
types, config keys and error format; resolvers, scopes, methods and policies are Go functions you register by name
instead of PHP classes.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse
```

Requires Go 1.27 and Laravel Go v0.1.0.

## Registration

List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			lighthouse.New(
				lighthouse.Auth[models.User](),           // @auth, @guard, @inject(context: "user.id"), policies
				lighthouse.Model("User", "users", "id"),  // only for types that break Laravel's naming
				lighthouse.Resolver("Hello", hello),      // @field(resolver: "Hello")
				lighthouse.Policy("update", canUpdate),   // @can(ability: "update")
			),
		},
	}
}
```

`Register` mounts the route, adds the two commands and reads the schema lazily on the first request (set
`LIGHTHOUSE_VALIDATE_ON_BOOT=true` to build it at start, so an invalid schema stops the deploy).

## Configuration

Settings come from `.env` (see [.env.example](.env.example)); an invalid value stops the application from
starting. `lighthouse.WithConfig(func(c *lighthouse.Config) { ... })` changes them in code afterwards.

| Variable | Default | Meaning |
| --- | --- | --- |
| `LIGHTHOUSE_ROUTE_URI` | `/graphql` | The endpoint, for `GET` and `POST`. |
| `LIGHTHOUSE_ROUTE_ENABLED` | `true` | Register the route. Turn it off to mount `pkg.Handler()` yourself. |
| `LIGHTHOUSE_ROUTE_GROUP` | `none` | `none` (no session, no CSRF), `api` (under `/api`) or `web` (session, CSRF check excluded). |
| `LIGHTHOUSE_SCHEMA_PATH` | `graphql/schema.graphql` | Schema file, relative to the application base path. |
| `LIGHTHOUSE_SECURITY_DISABLE_INTROSPECTION` | `false` | Reject introspection queries. |
| `LIGHTHOUSE_SECURITY_MAX_QUERY_COMPLEXITY` | `0` (off) | Largest query complexity. |
| `LIGHTHOUSE_SECURITY_MAX_QUERY_DEPTH` | `0` (off) | Deepest query. |
| `LIGHTHOUSE_PAGINATION_DEFAULT_COUNT` | `0` (none) | Page size when `first` is not sent. |
| `LIGHTHOUSE_PAGINATION_MAX_COUNT` | `0` (off) | Largest page clients may ask for. |
| `LIGHTHOUSE_DEBUG` | `APP_DEBUG` | Add `extensions.debugMessage` to internal errors. |
| `LIGHTHOUSE_TRANSACTIONAL_MUTATIONS` | `true` | Run each mutation root field in a transaction. |
| `LIGHTHOUSE_TRIM_STRINGS` | `true` | Trim string arguments. |
| `LIGHTHOUSE_CONVERT_EMPTY_STRINGS_TO_NULL` | `true` | Turn `""` arguments into `null`. |
| `LIGHTHOUSE_VALIDATE_ON_BOOT` | `false` | Build the schema when the application starts. |

## Schema location

The schema is `graphql/schema.graphql` under the application base path (`APP_BASE_PATH`, the working directory by
default). `#import types/*.graphql` lines are resolved relative to the importing file. An absolute
`LIGHTHOUSE_SCHEMA_PATH` is used as it is.

## Database, auth and transactions

- **Data source.** Every request runs on `db.From(request)`: the core's SQL source speaks the connection's dialect
  (SQLite, PostgreSQL, MySQL, MariaDB). Mutations run in `db.From(ctx).Begin` (a savepoint inside an outer
  transaction), and `DataSourceFrom(ctx)` inside a resolver returns the transaction.
- **User.** `lighthouse.Auth[U]()` gives `@auth`, `@guard` and `@inject` the user of the route's guard (`auth.Session[U]`
  in the web group, `auth.Via[U]` on an api route). Routes without a guard see a guest; the package never calls
  `auth.User` there. Without `Auth` the user is a `*lighthouse.User` that holds the id. Laravel Go has no named
  guards, so `@guard(with: [...])` checks the one guard of the route.
- **Validation.** `@rules` uses the core's built-in validator with Laravel's rule names and messages. Laravel Go
  validates structs, not rule strings, so it is not plugged in; replace the validator with
  `lighthouse.Customize(func(b *core.Builder) { ... })` if you need to.
- **Hash.** `@hash` uses `go.laravel.com/hash` (bcrypt, `BCRYPT_ROUNDS`).

## Go functions

Register the functions the schema names. Names match as written, without a `@method` suffix, and by class
basename.

```go
lighthouse.Resolver("Hello", func(p core.ResolveParams) (any, error) {
	return "Hello, " + p.Args["name"].(string), nil
})
lighthouse.Method("User", "fullName", func(ctx context.Context, root any, args map[string]any) (any, error) { ... })
lighthouse.Scope("Post", "published", func(q *core.Query, value any) { ... })
```

`core` is `github.com/ozkanozcan/ozsuite-go/lighthouse`. For batch resolvers, query builders, scalars and type
resolvers use `lighthouse.Customize(func(b *core.Builder) { b.BatchResolver(...) })`. The `Package` also exposes
`Server()`, `Config()`, `Endpoint()` and `Handler()`.

## Policies

Laravel Go has no `Gate::define`, so abilities are registered with the package and used by the authorization
directives (`@can`, ...):

```go
lighthouse.Policy("update", func(ctx context.Context, user *models.User, check core.GateCheck) (bool, error) {
	post, ok := check.Subject.(core.Row)
	return ok && post["user_id"] == user.ID, nil
})
```

Guests are denied before the function runs; so is an ability without a policy.

## Testing helper

`lighthousetest` is the counterpart of `MakesGraphQLRequests`, on `laraveltest`:

```go
client := laraveltest.New(t, bootstrap.Options(), laraveltest.RefreshDatabase)
gql := lighthousetest.New(t, client)

gql.ActingAs(&user).GraphQLWith(`query ($id: ID!) { user(id: $id) { name } }`, map[string]any{"id": 1}).
	AssertGraphQLOK().
	AssertData("user.name", "Taylor")

gql.GraphQL(`mutation { createUser(name: "ab") { id } }`).
	AssertGraphQLErrorMessage("Validation failed for the field [createUser].").
	AssertGraphQLValidationKeys("name").
	AssertGraphQLValidationError("name", "The name field must be at least 3 characters.")
```

Requests: `GraphQL`, `GraphQLWith`, `GraphQLBatch`, `GraphQLGet`; modifiers: `ActingAs`, `WithHeader`, `WithToken`,
`WithEndpoint`. Assertions: `AssertGraphQLOK`, `AssertData`, `AssertDataMissing`, `AssertDataCount`,
`AssertGraphQLErrorMessage`, `AssertGraphQLValidationKeys`, `AssertGraphQLValidationError`, plus `AssertOK`,
`AssertStatus` and `AssertJSONPath`. `lighthousetest.Data[T](res)` decodes `data`.

## Commands

| Command | Does |
| --- | --- |
| `lighthouse:print-schema` | Prints the compiled schema (with the types the directives generate). `--sort` sorts it, `--json` prints the introspection result (not with `--sort`), `--write` writes `storage/app/lighthouse-schema.graphql` (or `.json`). |
| `lighthouse:validate-schema` | Builds the schema and exits with an error that names the offending type, field or directive. |

## Known gaps

- The route answers on `/api` plus the URI in the api group; a custom `Options.Routes.APIPrefix` is not detected (use
  `WithEndpoint` in tests).
- Subscriptions, uploads and the other items marked missing in the core README.

## License

MIT. Includes the notice for nuwave/lighthouse in [NOTICE](NOTICE).
