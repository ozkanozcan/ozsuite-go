# laratrust

Roles, permissions and teams for Go, with `requireAll`, wildcard permissions (`posts.*`), teams with strict checks,
a cache, events, a seeder and middleware parameter parsing. Standard library only, no framework and no database
needed (an in-memory store is included). Part of OzSuite for Go. This is a community package, not an official Laravel package.

**Laravel Go counterpart of [santigarcor/laratrust](https://github.com/santigarcor/laratrust)** (created by Santiago
Garcia and contributors, MIT licensed; see `NOTICE`). For the Laravel Go database store, migration, middleware,
view sharing and commands use the adapter module [laravelgo/laratrust](../laravelgo/laratrust). It is the Go
counterpart of the `laravel-laratrust` Rust crate.

**Laravel Go compatibility:** the adapter module [laravelgo/laratrust](../laravelgo/laratrust) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laratrust
```

## Usage

```go
l := laratrust.New(laratrust.NewMemoryStore(laratrust.DefaultSettings()))
l.CreateRole(ctx, laratrust.NewRecord{Name: "editor"})
l.CreatePermission(ctx, laratrust.NewRecord{Name: "posts.edit"})
role, _ := l.Role(ctx, "editor")
role.GivePermission(ctx, "posts.edit")

user := l.User(laratrust.User(7))
user.AddRole(ctx, "editor")
user.HasRole(ctx, "admin|editor")           // any of
user.HasAllRoles(ctx, []string{"editor", "admin"}) // requireAll
user.IsAbleTo(ctx, "posts.*")               // wildcard
user.InTeam("acme").AddRole(ctx, "admin")   // teams (Settings.Teams = true)
```

Implement `laratrust.Store` (and optionally `Cache` and `Dispatcher`) to run on another backend.

## Coverage

| Feature | Status |
| --- | --- |
| Config: tables, foreign keys, cache, teams, middleware handling | done |
| Migration with configurable names, teams switch | done (adapter) |
| hasRole, hasPermission, isAbleTo, isNotAbleTo, doesntHavePermission, getRoles | done |
| requireAll, `a|b` strings, wildcard permissions | done |
| ability() with validate_all and per-name result | done (`Ability`, `AbilityReport`) |
| addRole(s), removeRole(s), syncRoles(+WithoutDetaching) | done |
| givePermission(s), removePermission(s), syncPermissions(+WithoutDetaching) | done |
| Role: hasPermission, give/remove/sync permissions | done |
| allPermissions, allTeams | done |
| Teams, strict check, unknown team matches nothing | done |
| Cache with invalidation | done |
| Events (6) | done |
| Scopes whereHasRole/Permission, whereDoesntHave* | done as key lists |
| Middleware role, permission, ability, abort/redirect, parameter strings | done (adapter; `guard:` parsed, not applied) |
| Seeder (roles_structure, permissions_map, truncate_tables) | done (`create_users` not applicable) |
| Commands: seeder, role/permission/team | done as record-creating commands (adapter) |
| View helpers (@role, @permission, @ability) | partial: shared `laratrust` lists (adapter) |
| permissions_as_gates | partial: `Can` / `Authorize` helpers (adapter) |
| laratrust:migration, :setup, :setup-teams | not done (the migration is config driven) |
| Admin panel (routes, views) | not done |
| Model classes, morph map, user_models, SoftDeletes | not applicable in Go |

Estimated coverage of santigarcor/laratrust: about 80%.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-laratrust): I reply within one working day.
