# Changelog

## v0.1.0

- `Laratrust` engine on a `Store` interface, with `MemoryStore`, `Settings` and `DefaultSettings`.
- Checks: `HasRole`, `HasPermission`, `IsAbleTo`, `IsNotAbleTo`, `DoesntHavePermission`, `Ability`, `AbilityReport`,
  `requireAll`, `a|b` strings, wildcard permissions, `Roles`, `AllPermissions`, `AllTeams`, `Snapshot`.
- Assignments: `AddRole(s)`, `RemoveRole(s)`, `SyncRoles`, `SyncRolesWithoutDetaching`, `GivePermission(s)`,
  `RemovePermission(s)`, `SyncPermissions`, `SyncPermissionsWithoutDetaching`, and the same on roles.
- Teams with strict check; a team that does not exist matches nothing.
- Optional `Cache` and `Dispatcher` interfaces; the six events.
- Query scopes as key lists, the seeder (`SeederConfig`, `Seed`), middleware parameter parsing (`Requirement`).
- NOTICE with the santigarcor/laratrust copyright and license text.
