# bouncer (Laravel Go)

Roles and abilities for Laravel Go. **Laravel Go counterpart of [`silber/bouncer`](https://github.com/JosephSilber/bouncer)**,
by Joseph Silber and contributors. The adapter of the framework-independent module
[ozsuite-go/bouncer](../../bouncer) (read its README for the API). A community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/bouncer
```

In `bootstrap/app.go`, then run `laravel migrate`:

```go
Packages: []laravel.Package{bouncer.New()},
```

## Use

```go
b := bouncer.From(r)               // or bouncer.ForRequest(r) for the request's tenant
b.Allow("editor").ToOn(r, []any{"edit"}, bouncer.Class("posts"))
b.Assign("editor").To(r, user)     // user implements Entity() on *User
ok, _ := b.Can(r, user, "edit", bouncer.NewEntity("posts", 3))

route.Middleware(bouncer.CanAbility[models.User]{Ability: "view-admin"}).Get("/admin", admin)
route.Middleware(bouncer.RequiresRole[models.User]{Roles: []string{"admin", "editor"}}).Get("/staff", staff)
route.Middleware(bouncer.ScopeBouncer{Resolve: tenantOf}).Group(...)
```

`bouncer:clean [--unassigned] [--orphaned]` deletes unused abilities.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `BOUNCER_CACHE` | `true` | Cache abilities and roles in the framework cache |
| `BOUNCER_AUTO_REFRESH` | `true` | Refresh the cache after changes made through the API |
| `BOUNCER_RUN_BEFORE_POLICIES` | `false` | Run the clipboard before defined abilities |
| `BOUNCER_TABLE_PREFIX` | empty | Prefix of the four tables |
| `BOUNCER_TABLE_ABILITIES`, `_ROLES`, `_ASSIGNED_ROLES`, `_PERMISSIONS` | | Rename one table |
| `BOUNCER_CONNECTION` | default | Database connection |
| `BOUNCER_ENTITY_TABLES` | | `kind:table` pairs for `--orphaned` |

`bouncer.New(func(cfg *bouncer.Config) { ... })` changes them in code.

## Coverage of silber/bouncer (about 80%)

Everything in the core module's table, plus the migration (done), `bouncer:clean` (done), the provider and config
(done), and the middleware stub (done as `ScopeBouncer`, `CanAbility`, `RequiresRole`). Not done: Eloquent-specific
parts (custom models, model traits), whereIsNot, automatic cleanup on model deletion (call `ForgetAuthority`).

## Notes

Laravel Go has typed per-model policies and no runtime gate to hook, so Bouncer ships its own small gate.
The middleware is compiled and mirrors the Rust crate but is not covered by a test that signs a user in.

## License

MIT. See [LICENSE](LICENSE). The design follows `silber/bouncer` (MIT, Copyright (c) Joseph Silber); see [NOTICE](NOTICE).
