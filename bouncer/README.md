# bouncer

Roles and abilities for Go. **Laravel Go counterpart of [`silber/bouncer`](https://github.com/JosephSilber/bouncer)**, by
Joseph Silber and contributors. Standard library only. Part of OzSuite for Go, and the Go counterpart of the
`laravel-bouncer` Rust crate. A community package, not an official Laravel package.

For Laravel Go (SQL store, migration, `bouncer:clean`, middleware) use the adapter module
[laravelgo/bouncer](../laravelgo/bouncer).

**Laravel Go compatibility:** the adapter module [laravelgo/bouncer](../laravelgo/bouncer) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/bouncer
```

Requires Go 1.24 or newer.

## Usage

```go
b := bouncer.New(bouncer.NewMemoryStore()) // or the SQL store from the adapter
alice := bouncer.NewEntity("users", 1)     // kind, id; implement Authority on your own types

b.Allow(alice).To(ctx, "ban-users")                                   // simple ability
b.Allow("editor").ToOn(ctx, []any{"edit", "delete"}, bouncer.Class("posts")) // all posts
b.Allow(alice).ToOn(ctx, []any{"view"}, bouncer.NewEntity("posts", 7)) // one post
b.Allow(alice).Everything(ctx)                                        // super admin
b.Allow(alice).ToOwn(bouncer.Class("posts")).To(ctx, "edit")          // own posts only
b.Forbid(alice).To(ctx, "delete-account")                             // wins over everything
b.Allow(bouncer.Everyone).To(ctx, "see-landing")

b.Assign("admin").To(ctx, alice)
b.Retract("admin").From(ctx, alice)
b.Sync(alice).Roles(ctx, "admin", "editor")

ok, _ := b.Is(alice).A(ctx, "admin")            // NotA, All
ok, _ = b.Can(ctx, alice, "edit", post)         // gate: defined abilities, callbacks, then the clipboard
err := b.Authorize(ctx, alice, "edit", post)    // bouncer.ErrUnauthorized
```

Ownership compares the model's attribute (default `<authority>_id`, `user_id` for kind `users`) with the authority's id:
`post.With("user_id", 1)`. Change it with `OwnedVia(kind, OwnerRule{Attribute: "author_id"})` or `OwnerRule{Func: ...}`.

Multi-tenancy: `b.ScopedTo(42)` returns a copy for tenant 42; `b.WithScope(bouncer.Scope{}.OnlyRelations(true).To(42))`.
Caching: `b.WithCache(bouncer.NewMemoryCache())`; changes refresh it automatically (`SetAutoRefresh(false)` to turn off).

## Differences from the PHP package

- No Eloquent: authorities and targets are `Entity` values, not model classes.
- Chains end in a method taking a context instead of a destructor.
- The scope is a value on a `Bouncer` copy, not a static. Cache invalidation uses a generation counter (no tags).
- Removing an ability does not create it first. Constraints are stored and evaluated with `Constraint.Check`; like the
  original, the clipboard does not evaluate them.

## Coverage of silber/bouncer (about 80% of the package; the rest is Eloquent-specific)

| Feature | Status |
| --- | --- |
| allow / disallow / forbid / unforbid, everyone variants | done |
| to, to-on models, everything, toManage, toOwn, toOwnEverything | done |
| assign / retract / sync, is / isNot / isAll | done |
| Model-scoped, wildcard, owned-only abilities; forbids win | done |
| Multi-tenancy scope (onlyRelations, dontScopeRoleAbilities) | done (`onceTo` is `WithScope`) |
| Cached clipboard, refresh, refreshFor | done |
| Gate: define, before / after, runBeforePolicies, authorize | done (own gate) |
| Constraints (builder, groups, storage format) | done |
| Auto titles, clean | done |
| whereIs / whereIsAll | done (ids); whereIsNot not done |
| Custom ability / role / user models, Eloquent traits | not applicable |
| Migrations, middleware, command, provider | in the adapter |

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-bouncer): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The design follows `silber/bouncer` (MIT, Copyright (c) Joseph Silber); see [NOTICE](NOTICE).
