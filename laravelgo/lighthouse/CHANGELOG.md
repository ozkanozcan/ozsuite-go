# Changelog

## v0.1.0

- Laravel Go package: reads the `LIGHTHOUSE_*` environment variables, mounts the GraphQL route (GET and POST, groups
  `none`, `api` and `web`, CSRF check excluded on web), registers `From(ctx)`.
- Per-request data source: the core `SQLSource` on the request's `db` connection, with the framework's dialect and
  transactional mutations on `db` transactions (savepoints inside a test transaction).
- Auth: `Auth[U]()` reads the user of the route's guard safely (guests on routes without a guard); without it the
  user is a `*User` that carries the id.
- Policies by ability for the authorization directives: `Policy[U](ability, fn)`.
- `@rules` validation with the core validator, `@hash` with `go.laravel.com/hash`.
- Registration options: `Resolver`, `Method`, `Scope`, `Model`, `Customize`, `WithConfig`.
- Commands `lighthouse:print-schema` (`--sort`, `--json`, `--write`) and `lighthouse:validate-schema`.
- `lighthousetest`: GraphQL test client on `laraveltest` with acting-as support and GraphQL assertions.
