# lighthouse

An SDL-first GraphQL server for Go: write `graphql/schema.graphql`, add directives such as `@paginate`,
`@create` or `@belongsTo`, and the server resolves them against your database. Part of OzSuite for Go.

This is the Laravel Go counterpart of nuwave/lighthouse ([nuwave/lighthouse](https://github.com/nuwave/lighthouse),
created by Christopher Moore and Benedikt Franke, MIT licensed). It keeps Lighthouse's directive names, arguments,
generated types, conventions and error format, so a Lighthouse schema usually works unchanged.

A community package, not an official Laravel package.

The core is framework-free: it runs on `database/sql` and plain `net/http`. The Laravel Go adapter
(`laravelgo/lighthouse`) adds configuration, routing, authentication and console commands.

> Draft: this module is in development (phase 2 of the port). It implements 87 of Lighthouse's 97 applicable
> directives; see [Coverage](#coverage).

**Laravel Go compatibility:** the adapter module [laravelgo/lighthouse](../laravelgo/lighthouse) requires Laravel Go v0.3.0
since v0.2.0.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/lighthouse
```

Requires Go 1.24 or newer. Dependencies: [gqlparser](https://github.com/vektah/gqlparser) (MIT) for parsing and
validation. Tests use [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) (BSD-3-Clause).

## Usage

```go
db, _ := sql.Open("pgx", dsn)

server, err := lighthouse.New(lighthouse.Config{
	SchemaPath: "graphql/schema.graphql",
	DataSource: lighthouse.NewSQLSource(db, lighthouse.SQLOptions{Dialect: lighthouse.Postgres}),
	Authenticator: lighthouse.AuthenticatorFunc(func(ctx context.Context, guards []string) (any, error) {
		return userFromRequest(lighthouse.HTTPRequest(ctx)), nil // nil for guests
	}),
}).
	Resolver("Hello", func(p lighthouse.ResolveParams) (any, error) {
		return fmt.Sprintf("Hello, %v!", p.Args["name"]), nil
	}).
	Method("User", "shout", func(ctx context.Context, root any, args map[string]any) (any, error) {
		return strings.ToUpper(root.(lighthouse.Row)["name"].(string)), nil
	}).
	Scope("Post", "published", func(q *lighthouse.Query, _ any) { q.WhereEq("published", true) }).
	Build()
if err != nil {
	log.Fatal(err) // names the offending type, field or directive
}

http.Handle("/graphql", server) // GET and POST, JSON bodies and batches
```

Or execute directly:

```go
resp := server.Execute(ctx, lighthouse.Request{Query: `{ users(first: 10) { data { name } } }`})
```

## Writing a schema

```graphql
#import types/*.graphql

type Query {
    users(name: String @where(operator: "like"), orderBy: _ @orderBy(columns: ["id", "name"])): [User!]!
        @paginate(defaultCount: 10)
    user(id: ID! @eq): User @find
    me: User @auth
}

type Mutation {
    createPost(input: CreatePostInput! @spread): Post! @guard @inject(context: "user.id", name: "user_id") @create
    updatePost(id: ID!, title: String): Post @update
    deletePost(id: ID! @whereKey): Post @delete
}

input CreatePostInput {
    title: String! @rules(apply: ["required", "max:255"])
    body: String
}

type User {
    id: ID!
    name: String!
    posts(first: Int @limit): [Post!]! @hasMany
    postsCount: Int! @count(relation: "posts")
}

type Post {
    id: ID!
    title: String!
    author: User! @belongsTo(relation: "user")
}
```

Models follow Eloquent's conventions: the type `BlogPost` lives in `blog_posts` with the key `id`; `@belongsTo` on
`author` reads `author_id`; `@hasMany` on `User.posts` matches `posts.user_id`; `@belongsToMany` on `User.roles`
uses the pivot `role_user`. Register a table with `Builder.Model("User", "accounts", "id")` or use
`@model(table: "...")`. Relation directives take `foreignKey`, `ownerKey`, `localKey`, `table`, `foreignPivotKey`
and `relatedPivotKey` for other layouts.

Relation directives are batched: `{ users { posts { author { name } } } }` costs one query per level, however
many users and posts there are.

## Hooks

| Hook | Used by | Default |
| --- | --- | --- |
| `Config.Authenticator` (`AuthenticatorFunc`) | `@auth`, `@guard`, `@whereAuth`, `@inject(context: "user...")` | guests; `WithUser(ctx, u)` sets a user per request |
| `Config.Gate` (`GateFunc`, `Abilities`) | `@can`, `@canModel`, `@canFind`, `@canQuery`, `@canResolved`, `@canRoot` | none (the directives fail without it) |
| `Config.Validator` (`ValidatorFunc`) | `@rules`, `@rulesForArray`, `@validator` | `DefaultValidator` with Laravel's rules and English messages |
| `Config.Hasher` (`HasherFunc`) | `@hash` | none |
| `Config.Features` (`FeatureFunc`) | `@feature`, asked once when the schema is built | every feature inactive |
| `Config.Events` (`EventFunc`) | `@event` | events are dropped |
| `Config.Environment` | `@show`, `@hide` | empty |

Functions that directives call are registered on the `Builder` by name. A name matches as written, without a
`@method` suffix, or by class basename, so `"App\\GraphQL\\Queries\\Hello@__invoke"` finds `Hello`.

| Builder method | Used by |
| --- | --- |
| `Resolver`, `BatchResolver` | `@field`, `@node(resolver:)` |
| `Method` | `@method` |
| `Scope` | `scopes: [...]` arguments, `@scope` |
| `GlobalScope` | every query of the model; `@withoutGlobalScopes` removes it |
| `QueryBuilder` | `builder:` arguments of `@all`, `@paginate`, `@aggregate` |
| `BuilderMethod` | `@builder`, custom `handler` of `@whereConditions` |
| `Model` | table and key of a type |
| `SoftDeletes` | soft deleting models (also `@softDeletes` on a type or field) |
| `MorphMap` | values of polymorphic type columns |
| `TypeResolver` | interfaces and unions, `@interface`, `@union` |
| `Complexity` | `@complexity` |
| `ValidatorClass` | `@validator` |
| `RateLimiter` | `@throttle(name:)` |
| `Scalar` | custom scalars, `@scalar` |

The request's `DataSource` comes from `WithDataSource(ctx, ds)` or `Config.DataSource`. Mutation root fields run in
a transaction when the DataSource implements `Transactor` (SQLSource does when its handle can begin transactions),
unless `Config.DisableTransactionalMutations` is set. `SQLSource` takes any `Querier` (`QueryContext` and
`ExecContext`); a handle that implements `Beginner` or `BeginTx` gets transactions.

## Errors

Errors use Lighthouse's format: `message`, `locations`, `path` and `extensions`. Validation failures read
`Validation failed for the field [createPost].` with `extensions.validation` keyed by argument path, guests get
`Unauthenticated.`, and any other error is `Internal server error` unless `Config.Debug` adds
`extensions.debugMessage`. Return `lighthouse.NewClientError(...)` from a resolver to show a message.

## Configuration

| Field | Default | Purpose |
| --- | --- | --- |
| `SchemaPath` / `SchemaSDL` | | Schema file (with `#import`) or text |
| `Debug` | `false` | Add `extensions.debugMessage` to internal errors |
| `DisableIntrospection` | `false` | Reject `__schema` and `__type` |
| `MaxQueryComplexity` | `0` (off) | Maximum query complexity |
| `MaxQueryDepth` | `0` (off) | Maximum query depth |
| `PaginationDefaultCount` | `0` (none) | Page size when `first` is not sent |
| `PaginationMaxCount` | `0` (off) | Largest page clients may request |
| `DisableTrimStrings` | `false` | Stop trimming string arguments |
| `DisableEmptyStringsToNull` | `false` | Stop turning `""` arguments into `null` |
| `DisableTransactionalMutations` | `false` | Stop wrapping mutation fields in transactions |

`PrintSchema(sort)` prints the client schema with the generated types; `IntrospectionJSON()` returns the
introspection result.

## Directives

Queries and mutations

- `@all`, `@find`, `@first`, `@paginate` (`PAGINATOR`, `SIMPLE`, `CONNECTION`): query models with the field's
  argument constraints, `scopes` and `builder`.
- `@count`, `@aggregate` (`AVG`, `SUM`, `MIN`, `MAX`): count or aggregate a relation (one grouped query per
  level), a `model` or the query of a registered `builder`.
- `@create`, `@update`, `@upsert`, `@delete`, `@createMany`, `@updateMany`, `@upsertMany`: write models; the
  `*Many` directives take one list argument and run in the mutation's transaction.
- `@softDeletes` adds `trashed: Trashed @trashed` and marks the model as soft deleting; `@trashed` picks
  `WITH`, `ONLY` or `WITHOUT` (the default). Soft deleting models skip trashed rows in every query and
  relation, `@delete` sets `deleted_at`, `@restore` clears it and `@forceDelete` removes the rows.
- `@namespaced` returns an empty object so a type can group queries or mutations.

Relations (batched, one query per level, two through a pivot or intermediate table)

- `@belongsTo`, `@hasOne`, `@hasMany`, `@belongsToMany` with Eloquent's key conventions.
- `@hasOneThrough`, `@hasManyThrough`: name the intermediate model with `through: "User"` (an extension, since
  the PHP relation method is not available); `firstKey`, `secondKey`, `localKey`, `secondLocalKey` override the
  keys.
- `@morphTo`, `@morphOne`, `@morphMany`, `@morphToMany`, `@morphedByMany`: `<name>_type` and `<name>_id`
  columns; the type column holds a `MorphMap` alias, the `@model(class:)` or the type name. `morphName` names
  the morph (default: singular relation name plus `able`).
- `@with`, `@withCount`, `@lazyLoad`: load a relation (or its count as `<relation>_count`) onto the parents or
  the returned models for resolvers that read it.
- Paginated relations take `type`, `defaultCount` and `maxCount` like `@paginate`.

Argument constraints

- `@eq`, `@neq`, `@in`, `@notIn`, `@where` (operators and date clauses), `@whereBetween`, `@whereNotBetween`,
  `@whereNull`, `@whereNotNull`, `@whereKey`, `@like` (`template` escapes the client's wildcards),
  `@whereJsonContains` (`key` may be `column->path`), `@orderBy`, `@limit`.
- `@whereConditions`, `@whereHasConditions`: nested `column`/`operator`/`value`/`AND`/`OR`/`HAS` conditions with
  the generated `...WhereConditions`, `...Column`, `SQLOperator` and `Mixed` types.
- `@scope` calls a model scope with the value, `@builder` a registered builder method,
  `@withoutGlobalScopes` removes global scopes when the client passes `true`, `@whereAuth` keeps the models
  whose relation leads to the signed-in user.
- `@spread` merges an input into the arguments, `@nest` applies the directives of an input's fields without
  merging.

Argument processing

- `@trim`, `@convertEmptyStringsToNull` (both on by default for all arguments), `@rename`, `@drop`, `@inject`,
  `@hash` (after validation), `@globalId` (decodes to `[type, id]`, the type or the id).
- `@rules` validates each item of a list, `@rulesForArray` the list itself, `@validator` uses the rules a
  registered `ValidatorClass` computes from the arguments (on a field, an input type or an argument).

Authorization and security

- `@guard`, `@auth`.
- `@canModel`, `@canFind`, `@canQuery`, `@canResolved`, `@canRoot` and the older `@can`: `ability`,
  `injectArgs`, `args`, `action` (`EXCEPTION_PASS`, `EXCEPTION_NOT_AUTHORIZED`, `RETURN_VALUE`) and
  `returnValue`. A Gate denies with `false` or with an `AuthorizationError` whose message is passed on.
- `@throttle`: `maxAttempts` per `decayMinutes` for each user (or client IP), or a named `RateLimiter`. Counters
  live in the server's memory; the error reads `Rate limit for Query.field exceeded. Try again later.`
- `@complexity`: a registered function computes the field's complexity for `MaxQueryComplexity`.

Schema

- `@model`, `@enum`, `@scalar`, `@deprecated`, `@field`, `@method`.
- `@globalId` on a field encodes `base64("Type:id")`; `@node` adds the `Node` interface to a type and
  `Query.node(id: ID! @globalId): Node`, resolved by model or a registered resolver. `EncodeGlobalID` and
  `DecodeGlobalID` are exported.
- `@interface`, `@union`: `resolveType` names a registered type resolver.
- `@show`, `@hide` (by `Config.Environment`) and `@feature` (by `Config.Features`) leave elements out of the
  schema when it is built.
- `@event` passes the resolved value to `Config.Events`.

## Coverage

Lighthouse's directive reference lists 98 directives. `@namespace` does not apply to Go (there are no PHP
namespaces to default). Of the other 97, 87 are implemented (89.7%).

| Status | Count | Directives |
| --- | --- | --- |
| Implemented | 87 | `@aggregate`, `@all`, `@auth`, `@belongsTo`, `@belongsToMany`, `@builder`, `@can`, `@canFind`, `@canModel`, `@canQuery`, `@canResolved`, `@canRoot`, `@complexity`, `@convertEmptyStringsToNull`, `@count`, `@create`, `@createMany`, `@delete`, `@deprecated`, `@drop`, `@enum`, `@eq`, `@event`, `@feature`, `@field`, `@find`, `@first`, `@forceDelete`, `@globalId`, `@guard`, `@hash`, `@hasMany`, `@hasManyThrough`, `@hasOne`, `@hasOneThrough`, `@hide`, `@in`, `@inject`, `@interface`, `@lazyLoad`, `@like`, `@limit`, `@method`, `@model`, `@morphMany`, `@morphOne`, `@morphTo`, `@morphToMany`, `@morphedByMany`, `@namespaced`, `@neq`, `@nest`, `@node`, `@notIn`, `@orderBy`, `@paginate`, `@rename`, `@restore`, `@rules`, `@rulesForArray`, `@scalar`, `@scope`, `@show`, `@softDeletes`, `@spread`, `@throttle`, `@trashed`, `@trim`, `@union`, `@update`, `@updateMany`, `@upsert`, `@upsertMany`, `@validator`, `@where`, `@whereAuth`, `@whereBetween`, `@whereConditions`, `@whereHasConditions`, `@whereJsonContains`, `@whereKey`, `@whereNotBetween`, `@whereNotNull`, `@whereNull`, `@with`, `@withCount`, `@withoutGlobalScopes` |
| Not applicable | 1 | `@namespace` |
| Not implemented | 10 | `@async`, `@bind`, `@broadcast`, `@cache`, `@cacheControl`, `@cacheKey`, `@clearCache`, `@search`, `@subscription`, `@upload` |

The missing ones need infrastructure this module does not have yet: a queue (`@async`), model binding
(`@bind`), subscriptions and broadcasting (`@subscription`, `@broadcast`), a cache store and `Cache-Control`
handling (`@cache`, `@cacheKey`, `@clearCache`, `@cacheControl`), a search engine (`@search`) and multipart
uploads (`@upload`). A schema that uses one fails to build with a message naming it.

Known differences: nested mutations (relation inputs on `@create` and `@update`), `@orderBy(relations:)` and
`edgeType` on relations are not supported yet; `@hasOneThrough` and `@hasManyThrough` need `through`; soft
deletes of the intermediate model of a through relation are not applied; `@throttle` counts per server
process.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-lighthouse): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and, for the original Lighthouse license, [NOTICE](NOTICE).
