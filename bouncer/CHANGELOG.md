# Changelog

## v0.1.0

- Fluent API: `Allow`, `Disallow`, `Forbid`, `Unforbid` (with `Everyone`), `To`, `ToOn`, `Everything`, `ToManage`,
  `ToOwn`, `Assign`, `Retract`, `Sync`, `Is`.
- Model-scoped abilities, forbids, ownership rules, wildcard abilities.
- Tenant scopes (`Scope`, `OnlyRelations`), carried as a value on a `Bouncer` copy.
- Cache with generation based invalidation and automatic refresh.
- Gate: `Define`, `Before`, `After`, `RunBeforePolicies`, `Can`, `Authorize`.
- Ability constraints with the PHP package's storage format.
- Automatic titles; `MemoryStore`; `Clean`.
