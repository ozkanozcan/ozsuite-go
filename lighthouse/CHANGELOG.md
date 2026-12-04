# Changelog

## v0.1.0

- Directive coverage raised to 87 of Lighthouse's 97 applicable directives (89.7%). New: `@aggregate`,
  `@builder`, `@can`, `@canFind`, `@canModel`, `@canQuery`, `@canResolved`, `@canRoot`, `@complexity`,
  `@convertEmptyStringsToNull`, `@createMany`, `@drop`, `@event`, `@feature`, `@forceDelete`, `@globalId`,
  `@hash`, `@hasManyThrough`, `@hasOneThrough`, `@hide`, `@interface`, `@lazyLoad`, `@like`, `@morphMany`,
  `@morphOne`, `@morphTo`, `@morphToMany`, `@morphedByMany`, `@namespaced`, `@nest`, `@node`, `@restore`,
  `@rulesForArray`, `@scope`, `@show`, `@softDeletes`, `@throttle`, `@trashed`, `@union`, `@updateMany`,
  `@upsertMany`, `@validator`, `@whereAuth`, `@whereConditions`, `@whereHasConditions`,
  `@whereJsonContains`, `@whereNotBetween`, `@whereNotNull`, `@whereNull`, `@with`, `@withCount`,
  `@withoutGlobalScopes`.
- Soft deletes: models marked with `@softDeletes` (on a field or type) or `Builder.SoftDeletes` skip trashed
  rows in every query, relation and aggregate; `@delete` sets `deleted_at`.
- Global scopes (`Builder.GlobalScope`), polymorphic morph map (`Builder.MorphMap`), builder methods
  (`Builder.BuilderMethod`), complexity functions (`Builder.Complexity`), validator classes
  (`Builder.ValidatorClass`, `ValidatorClass`) and named rate limiters (`Builder.RateLimiter`, `RateLimit`,
  `RateLimiterFunc`).
- Config: `Features` (`FeatureFunc`), `Events` (`EventFunc`) and `Environment`.
- Query conditions `InQuery` (with `CountCompare`) for relation existence and `JSONContains`; SQLSource writes
  them for SQLite, PostgreSQL and MySQL. SQLSource implements the new `Clock` interface (`Now`).
- `EncodeGlobalID` and `DecodeGlobalID` for Relay global IDs; `ComplexityFunc`.
- Functions registered under a class name now also match a directive's basename reference.
- Fixed: object literals for custom scalar arguments (such as `Mixed`) were read as empty objects.

- Schema loading from a file (with `#import` globs relative to the importing file) or a string,
  `extend type` merging, Lighthouse's directive definitions, and an error naming any unknown
  directive.
- Schema manipulation: `@paginate` and paginated relations generate `PAGINATOR`, `SIMPLE` and
  `CONNECTION` types (`...Paginator`, `PaginatorInfo`, `...Connection`, `...Edge`, `PageInfo`) and the
  `first`/`page`/`after` arguments; `@orderBy` generates `...OrderByClause`, `...Column` and `SortOrder`.
- Own executor on gqlparser's validated AST: batched breadth-first resolution, fragments, `@skip`
  and `@include`, aliases, variables, null propagation, interfaces and unions, error paths and
  locations, serial mutations with a transaction per root mutation field.
- Own introspection (GraphiQL's introspection query, `IntrospectionJSON`), introspection switch,
  maximum query depth and complexity with Lighthouse's messages.
- `DataSource` interface and `SQLSource` on database/sql (SQLite, PostgreSQL, MySQL) with
  timestamps and transactions.
- `Builder` with Go functions registered by name (resolvers, batch resolvers, methods, scopes,
  query builders, scalars, models, type resolvers), hooks (`Authenticator`, `Gate`, `Validator`,
  `Hasher`), `Server.Execute`, `Server.ServeHTTP` (GET, POST, batches), `PrintSchema`.
- Directives: `@all`, `@auth`, `@belongsTo`, `@belongsToMany`, `@count`, `@create`, `@delete`,
  `@deprecated`, `@enum`, `@eq`, `@field`, `@find`, `@first`, `@guard`, `@hasMany`, `@hasOne`, `@in`,
  `@inject`, `@limit`, `@method`, `@model`, `@neq`, `@notIn`, `@orderBy`, `@paginate`, `@rename`,
  `@rules`, `@scalar`, `@spread`, `@trim`, `@update`, `@upsert`, `@where`, `@whereBetween`,
  `@whereKey`.
- `DefaultValidator` with the common Laravel rules, including `unique` and `exists` through the
  DataSource.
