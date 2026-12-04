# laravelgo/laratrust

Laravel Go adapter of [laratrust](../../laratrust): roles, permissions and teams on the framework's database, with
the cache, events, middleware, view sharing and console commands. **Laravel Go counterpart of
[santigarcor/laratrust](https://github.com/santigarcor/laratrust)** (created by Santiago Garcia and contributors, MIT
licensed; see `NOTICE`). This is a community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/laratrust
```

```go
Packages: []laravel.Package{laratrust.New()},
```

Run `go run . migrate`: it creates `roles`, `permissions`, `role_user`, `permission_user`, `permission_role` and,
with `LARATRUST_TEAMS=true`, `teams` plus the team column. Decide on teams before the first migrate.

Implement `LaratrustSubject()` on your user type:

```go
func (u User) LaratrustSubject() laratrust.Subject { return laratrust.User(u.ID) }
```

## Usage

```go
user := laratrust.From(ctx).User(laratrust.User(7))
ok, err := user.HasRole(ctx, "admin|editor")

route.Get("/admin", admin.Index).Middleware(laratrust.Role[User]("admin|owner"))
route.Get("/edit", posts.Edit).Middleware(laratrust.Permission[User]("posts.edit").InTeam("acme").RequireAll())
route.Get("/reports", reports.Index).Middleware(laratrust.Ability[User]("admin", "reports.read"))
```

Append `laratrust.ShareAuthorization[User]{}` to the web group after the session middleware to share the user's
`Roles` and `Permissions` with views as `shared "laratrust"`. The `auth.Session[User]` (or `auth.Via`) middleware must
be installed, as for any route that reads the user.

## Environment variables

| Variable | Default | PHP config key |
| --- | --- | --- |
| `LARATRUST_ENABLE_CACHE` | `false` | `cache.enabled` |
| `LARATRUST_CACHE_EXPIRATION` | `3600` | `cache.expiration_time` |
| `LARATRUST_USER_TYPE` | `users` | `user_type` stored in pivots |
| `LARATRUST_TEAMS` / `LARATRUST_TEAMS_STRICT_CHECK` | `false` | `teams.enabled` / `teams.strict_check` |
| `LARATRUST_TABLE_ROLES`, `_PERMISSIONS`, `_TEAMS`, `_ROLE_USER`, `_PERMISSION_USER`, `_PERMISSION_ROLE` | PHP names | `tables.*` |
| `LARATRUST_FOREIGN_KEY_USER`, `_ROLE`, `_PERMISSION`, `_TEAM` | `*_id` | `foreign_keys.*` |
| `LARATRUST_MIDDLEWARE_HANDLING` | `abort` | `middleware.handling` |
| `LARATRUST_ABORT_CODE` / `LARATRUST_ABORT_MESSAGE` | `403` | `handlers.abort` |
| `LARATRUST_REDIRECT_URL` / `_MESSAGE_KEY` / `_MESSAGE` | `/home`, `error`, empty | `handlers.redirect` |
| `LARATRUST_PERMISSIONS_AS_GATES` | `false` | `permissions_as_gates` |
| `LARATRUST_SEEDER_FILE` | `config/laratrust_seeder.json` | `laratrust_seeder.php` |

Commands: `laratrust:seeder`, `laratrust:role`, `laratrust:permission`, `laratrust:team`, `laratrust:add-role`,
`laratrust:list`.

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
