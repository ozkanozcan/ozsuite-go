package laratrust

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// Laratrust is the roles, permissions and teams engine. Build one per
// application on a [Store] and share it; it is safe for concurrent use.
type Laratrust struct {
	store Store
}

// New returns an engine on this store. The store carries the [Settings].
func New(store Store) *Laratrust { return &Laratrust{store: store} }

// Store returns the store.
func (l *Laratrust) Store() Store { return l.store }

// Settings returns the settings.
func (l *Laratrust) Settings() Settings { return l.store.Settings() }

func (l *Laratrust) cache() (Cache, bool) {
	if !l.Settings().Cache.Enabled {
		return nil, false
	}
	c, ok := l.store.(Cache)
	return c, ok
}

func (l *Laratrust) ttl() int { return l.Settings().Cache.ExpirationSeconds }

func (l *Laratrust) dispatch(ctx context.Context, event any) error {
	if d, ok := l.store.(Dispatcher); ok {
		return d.Dispatch(ctx, event)
	}
	return nil
}

func roleCacheKey(id int64) string { return fmt.Sprintf("laratrust_role_%d", id) }

func (l *Laratrust) resolve(ctx context.Context, kind Kind, value any) (int64, error) {
	ref, err := ToRef(value)
	if err != nil {
		return 0, err
	}
	if ref.ByKey {
		return ref.ID, nil
	}
	id, ok, err := l.store.FindID(ctx, kind, ref.Name)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound(kind, ref.Name)
	}
	return id, nil
}

// findRef is like resolve, but a name nothing has gives found == false.
func (l *Laratrust) findRef(ctx context.Context, kind Kind, ref Ref) (int64, bool, error) {
	if ref.ByKey {
		return ref.ID, true, nil
	}
	return l.store.FindID(ctx, kind, ref.Name)
}

func (l *Laratrust) loadAssignments(ctx context.Context, s Subject) (StoredAssignments, error) {
	cache, ok := l.cache()
	if !ok {
		return l.store.Assignments(ctx, s)
	}
	key := s.CacheKey()
	got, err := cache.CacheGet(ctx, []string{key})
	if err != nil {
		return StoredAssignments{}, err
	}
	// An invalid or outdated cached value is a cache miss.
	if len(got) == 1 && got[0] != nil {
		var cached StoredAssignments
		if json.Unmarshal([]byte(*got[0]), &cached) == nil {
			return cached, nil
		}
	}
	a, err := l.store.Assignments(ctx, s)
	if err != nil {
		return a, err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return a, err
	}
	return a, cache.CachePut(ctx, map[string]string{key: string(data)}, l.ttl())
}

func (l *Laratrust) loadRoles(ctx context.Context, ids []int64) (map[int64]RoleData, error) {
	found := map[int64]RoleData{}
	missing := append([]int64(nil), ids...)
	cache, cached := l.cache()
	if cached && len(ids) > 0 {
		keys := make([]string, len(ids))
		for i, id := range ids {
			keys[i] = roleCacheKey(id)
		}
		got, err := cache.CacheGet(ctx, keys)
		if err != nil {
			return nil, err
		}
		missing = missing[:0]
		for i, id := range ids {
			var data RoleData
			if i < len(got) && got[i] != nil && json.Unmarshal([]byte(*got[i]), &data) == nil {
				found[id] = data
			} else {
				missing = append(missing, id)
			}
		}
	}
	if len(missing) == 0 {
		return found, nil
	}
	loaded, err := l.store.RolesData(ctx, missing)
	if err != nil {
		return nil, err
	}
	entries := map[string]string{}
	// A role the store does not return was deleted: remembered as missing, so it
	// counts as not assigned.
	for _, id := range missing {
		data := loaded[id]
		encoded, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		entries[roleCacheKey(id)] = string(encoded)
		found[id] = data
	}
	if cached {
		if err := cache.CachePut(ctx, entries, l.ttl()); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func (l *Laratrust) forgetUser(ctx context.Context, s Subject) error {
	if cache, ok := l.cache(); ok {
		return cache.CacheForget(ctx, s.CacheKey())
	}
	return nil
}

func (l *Laratrust) forgetRole(ctx context.Context, id int64) error {
	if cache, ok := l.cache(); ok {
		return cache.CacheForget(ctx, roleCacheKey(id))
	}
	return nil
}

func (l *Laratrust) forgetDependents(ctx context.Context, kind Kind, id int64) error {
	if _, ok := l.cache(); !ok {
		return nil
	}
	d, err := l.store.Dependents(ctx, kind, id)
	if err != nil {
		return err
	}
	for _, role := range d.Roles {
		if err := l.forgetRole(ctx, role); err != nil {
			return err
		}
	}
	for _, s := range d.Subjects {
		if err := l.forgetUser(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// CreateRole creates a role.
func (l *Laratrust) CreateRole(ctx context.Context, r NewRecord) (Record, error) {
	return l.Create(ctx, KindRole, r)
}

// CreatePermission creates a permission.
func (l *Laratrust) CreatePermission(ctx context.Context, r NewRecord) (Record, error) {
	return l.Create(ctx, KindPermission, r)
}

// CreateTeam creates a team.
func (l *Laratrust) CreateTeam(ctx context.Context, r NewRecord) (Record, error) {
	return l.Create(ctx, KindTeam, r)
}

// Create creates a record of any kind, forgetting what the cache keeps about
// it. It returns ErrDuplicate when the name is taken and ErrInvalidName for an
// empty one.
func (l *Laratrust) Create(ctx context.Context, kind Kind, r NewRecord) (Record, error) {
	rec, err := l.store.Create(ctx, kind, r)
	if err != nil {
		return rec, err
	}
	if kind == KindRole {
		return rec, l.forgetRole(ctx, rec.ID)
	}
	return rec, nil
}

// FirstOrCreate returns the record with this name, creating it when it does not
// exist.
func (l *Laratrust) FirstOrCreate(ctx context.Context, kind Kind, r NewRecord) (Record, error) {
	if rec, ok, err := l.store.FindByName(ctx, kind, r.Name); err != nil || ok {
		return rec, err
	}
	return l.Create(ctx, kind, r)
}

// Update changes a record (by key or name), forgetting the cache entries that
// hold its old name.
func (l *Laratrust) Update(ctx context.Context, kind Kind, record any, changes NewRecord) (Record, error) {
	id, err := l.resolve(ctx, kind, record)
	if err != nil {
		return Record{}, err
	}
	if err := l.forgetDependents(ctx, kind, id); err != nil {
		return Record{}, err
	}
	rec, err := l.store.Update(ctx, kind, id, changes)
	if err != nil {
		return rec, err
	}
	if kind == KindRole {
		err = l.forgetRole(ctx, id)
	}
	return rec, err
}

// Delete deletes a record (by key or name) and every assignment that references
// it, forgetting the cache of everyone it affected.
func (l *Laratrust) Delete(ctx context.Context, kind Kind, record any) (bool, error) {
	id, err := l.resolve(ctx, kind, record)
	if err != nil {
		return false, err
	}
	if err := l.forgetDependents(ctx, kind, id); err != nil {
		return false, err
	}
	deleted, err := l.store.Delete(ctx, kind, id)
	if err != nil {
		return deleted, err
	}
	if kind == KindRole {
		err = l.forgetRole(ctx, id)
	}
	return deleted, err
}

// Find returns one record by key or name.
func (l *Laratrust) Find(ctx context.Context, kind Kind, record any) (Record, bool, error) {
	ref, err := ToRef(record)
	if err != nil {
		return Record{}, false, err
	}
	if ref.ByKey {
		return l.store.Find(ctx, kind, ref.ID)
	}
	return l.store.FindByName(ctx, kind, ref.Name)
}

// All returns every record of a kind.
func (l *Laratrust) All(ctx context.Context, kind Kind) ([]Record, error) {
	return l.store.All(ctx, kind)
}

func (l *Laratrust) constraintScope(ctx context.Context, team any) (TeamScope, error) {
	s := l.Settings()
	if !s.Teams || (team == nil && !s.TeamsStrictCheck) {
		return TeamScope{Kind: ScopeAny}, nil
	}
	if team == nil {
		return TeamScope{Kind: ScopeNoTeam}, nil
	}
	ref, err := ToRef(team)
	if err != nil {
		return TeamScope{}, err
	}
	id, ok, err := l.findRef(ctx, KindTeam, ref)
	if err != nil {
		return TeamScope{}, err
	}
	if !ok {
		return TeamScope{Kind: ScopeUnknown}, nil
	}
	return TeamScope{Kind: ScopeTeam, Team: id}, nil
}

// UsersWithRole returns the keys of the subjects of this type that have one of
// the roles within the team (the PHP scope whereHasRole). With teams on, a nil
// team matches any team unless TeamsStrictCheck is set.
func (l *Laratrust) UsersWithRole(ctx context.Context, userType string, roles any, team any) ([]int64, error) {
	scope, err := l.constraintScope(ctx, team)
	if err != nil {
		return nil, err
	}
	return l.store.SubjectsWithRole(ctx, userType, Names(roles), scope)
}

// UsersWithPermission returns the keys of the subjects of this type that have
// one of the permissions, directly or through a role (whereHasPermission).
func (l *Laratrust) UsersWithPermission(ctx context.Context, userType string, permissions any, team any) ([]int64, error) {
	scope, err := l.constraintScope(ctx, team)
	if err != nil {
		return nil, err
	}
	return l.store.SubjectsWithPermission(ctx, userType, Names(permissions), scope)
}

// UsersWithoutRoles returns the candidates without any role
// (whereDoesntHaveRoles).
func (l *Laratrust) UsersWithoutRoles(ctx context.Context, userType string, candidates []int64) ([]int64, error) {
	return l.store.SubjectsWithoutRoles(ctx, userType, candidates)
}

// UsersWithoutPermissions returns the candidates without any permission, direct
// or through a role (whereDoesntHavePermissions).
func (l *Laratrust) UsersWithoutPermissions(ctx context.Context, userType string, candidates []int64) ([]int64, error) {
	return l.store.SubjectsWithoutPermissions(ctx, userType, candidates)
}

// Snapshot is the role and permission names of a subject, to share with a view
// or a frontend.
type Snapshot struct {
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

// AbilityReport is the result of an ability check with the outcome of every
// name.
type AbilityReport struct {
	Passes      bool
	Roles       map[string]bool
	Permissions map[string]bool
	// RoleOrder and PermissionOrder list the names in the order they were given.
	RoleOrder       []string
	PermissionOrder []string
}

type memo struct {
	mu     sync.Mutex
	lookup *PermissionLookup
	teams  map[string]struct {
		id    int64
		found bool
	}
}

// UserHandle is one subject's roles and permissions: checks, assignments and
// the cache. Get one with [Laratrust.User]. Without a team it behaves like the
// PHP package without a team argument; call InTeam to check or change a team's
// assignments.
type UserHandle struct {
	engine  *Laratrust
	subject Subject
	team    any
	memo    *memo
}

// User returns a handle for one subject. Create one per request: it remembers
// what it loaded, like the PHP package does for the current request, until the
// handle itself changes an assignment.
func (l *Laratrust) User(s Subject) *UserHandle {
	return &UserHandle{engine: l, subject: s, memo: &memo{teams: map[string]struct {
		id    int64
		found bool
	}{}}}
}

// Subject returns the subject.
func (u *UserHandle) Subject() Subject { return u.subject }

// InTeam returns the same subject with every check and change scoped to a team
// (a key, a name or a Ref). Ignored when teams are off.
func (u *UserHandle) InTeam(team any) *UserHandle {
	c := *u
	c.team = team
	return &c
}

func (u *UserHandle) lookup(ctx context.Context) (*PermissionLookup, error) {
	u.memo.mu.Lock()
	cached := u.memo.lookup
	u.memo.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	a, err := u.engine.loadAssignments(ctx, u.subject)
	if err != nil {
		return nil, err
	}
	var ids []int64
	seen := map[int64]bool{}
	for _, r := range a.Roles {
		if !seen[r.ID] {
			seen[r.ID] = true
			ids = append(ids, r.ID)
		}
	}
	roles, err := u.engine.loadRoles(ctx, ids)
	if err != nil {
		return nil, err
	}
	built := BuildLookup(a, roles)
	u.memo.mu.Lock()
	u.memo.lookup = built
	u.memo.mu.Unlock()
	return built, nil
}

func (u *UserHandle) teamID(ctx context.Context, ref Ref) (int64, bool, error) {
	if ref.ByKey {
		return ref.ID, true, nil
	}
	u.memo.mu.Lock()
	hit, ok := u.memo.teams[ref.Name]
	u.memo.mu.Unlock()
	if ok {
		return hit.id, hit.found, nil
	}
	id, found, err := u.engine.store.FindID(ctx, KindTeam, ref.Name)
	if err != nil {
		return 0, false, err
	}
	u.memo.mu.Lock()
	u.memo.teams[ref.Name] = struct {
		id    int64
		found bool
	}{id, found}
	u.memo.mu.Unlock()
	return id, found, nil
}

// checkScope says which team scope a check looks into. A team name that does
// not exist matches nothing, never more.
func (u *UserHandle) checkScope(ctx context.Context) (TeamScope, error) {
	s := u.engine.Settings()
	if !s.Teams {
		return TeamScope{Kind: ScopeAny}, nil
	}
	if u.team == nil {
		if s.TeamsStrictCheck {
			return TeamScope{Kind: ScopeNoTeam}, nil
		}
		return TeamScope{Kind: ScopeAny}, nil
	}
	ref, err := ToRef(u.team)
	if err != nil {
		return TeamScope{}, err
	}
	id, found, err := u.teamID(ctx, ref)
	if err != nil {
		return TeamScope{}, err
	}
	if !found {
		return TeamScope{Kind: ScopeUnknown}, nil
	}
	return TeamScope{Kind: ScopeTeam, Team: id}, nil
}

// writeTeam returns the team key a change is made in: nil when teams are off or
// no team was given.
func (u *UserHandle) writeTeam(ctx context.Context) (*int64, error) {
	if !u.engine.Settings().Teams || u.team == nil {
		return nil, nil
	}
	ref, err := ToRef(u.team)
	if err != nil {
		return nil, err
	}
	id, found, err := u.teamID(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, notFound(KindTeam, ref.String())
	}
	return &id, nil
}

// FlushCache forgets the subject's roles and permissions from the cache and
// from this handle.
func (u *UserHandle) FlushCache(ctx context.Context) error {
	u.memo.mu.Lock()
	u.memo.lookup = nil
	u.memo.mu.Unlock()
	return u.engine.forgetUser(ctx, u.subject)
}

// Roles returns the names of the subject's roles, in assignment order (within
// the team, for a handle from InTeam).
func (u *UserHandle) Roles(ctx context.Context) ([]string, error) {
	lookup, err := u.lookup(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := u.checkScope(ctx)
	if err != nil {
		return nil, err
	}
	return lookup.RoleNames(scope), nil
}

// Snapshot returns the subject's role and permission names, ready to serialize
// into a view or a frontend prop.
func (u *UserHandle) Snapshot(ctx context.Context) (Snapshot, error) {
	lookup, err := u.lookup(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	scope, err := u.checkScope(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Roles: lookup.RoleNames(scope), Permissions: lookup.PermissionNames(scope)}
	if snap.Roles == nil {
		snap.Roles = []string{}
	}
	if snap.Permissions == nil {
		snap.Permissions = []string{}
	}
	return snap, nil
}

func anyOrAll(names []string, requireAll bool, check func(string) bool) bool {
	if requireAll {
		for _, n := range names {
			if !check(n) {
				return false
			}
		}
		return true
	}
	if len(names) == 0 {
		return true
	}
	for _, n := range names {
		if check(n) {
			return true
		}
	}
	return false
}

// HasRole reports whether the subject has one of the roles ("admin|editor" or a
// []string). An empty list passes.
func (u *UserHandle) HasRole(ctx context.Context, roles any) (bool, error) {
	return u.HasRoles(ctx, Names(roles), false)
}

// HasAllRoles reports whether the subject has every one of the roles.
func (u *UserHandle) HasAllRoles(ctx context.Context, roles any) (bool, error) {
	return u.HasRoles(ctx, Names(roles), true)
}

// HasRoles is HasRole with requireAll chosen at run time.
func (u *UserHandle) HasRoles(ctx context.Context, roles []string, requireAll bool) (bool, error) {
	lookup, err := u.lookup(ctx)
	if err != nil {
		return false, err
	}
	scope, err := u.checkScope(ctx)
	if err != nil {
		return false, err
	}
	return anyOrAll(roles, requireAll, func(n string) bool { return lookup.HasRole(n, scope) }), nil
}

// HasPermission reports whether the subject has one of the permissions, directly
// or through a role. A requested name may contain * ("posts.*"). An empty list
// passes.
func (u *UserHandle) HasPermission(ctx context.Context, permissions any) (bool, error) {
	return u.HasPermissions(ctx, Names(permissions), false)
}

// HasAllPermissions reports whether the subject has every one of the
// permissions.
func (u *UserHandle) HasAllPermissions(ctx context.Context, permissions any) (bool, error) {
	return u.HasPermissions(ctx, Names(permissions), true)
}

// HasPermissions is HasPermission with requireAll chosen at run time.
func (u *UserHandle) HasPermissions(ctx context.Context, permissions []string, requireAll bool) (bool, error) {
	lookup, err := u.lookup(ctx)
	if err != nil {
		return false, err
	}
	scope, err := u.checkScope(ctx)
	if err != nil {
		return false, err
	}
	return anyOrAll(permissions, requireAll, func(n string) bool { return lookup.HasPermission(n, scope) }), nil
}

// IsAbleTo is an alias of HasPermission.
func (u *UserHandle) IsAbleTo(ctx context.Context, permissions any) (bool, error) {
	return u.HasPermission(ctx, permissions)
}

// IsNotAbleTo is the opposite of IsAbleTo.
func (u *UserHandle) IsNotAbleTo(ctx context.Context, permissions any) (bool, error) {
	ok, err := u.HasPermission(ctx, permissions)
	return !ok, err
}

// DoesntHavePermission is the opposite of HasPermission.
func (u *UserHandle) DoesntHavePermission(ctx context.Context, permissions any) (bool, error) {
	return u.IsNotAbleTo(ctx, permissions)
}

// Ability is the PHP ability() check as a boolean: one role or permission is
// enough, or with validateAll every one of them is needed.
func (u *UserHandle) Ability(ctx context.Context, roles, permissions any, validateAll bool) (bool, error) {
	hasRoles, err := u.HasRoles(ctx, Names(roles), validateAll)
	if err != nil {
		return false, err
	}
	hasPermissions, err := u.HasPermissions(ctx, Names(permissions), validateAll)
	if err != nil {
		return false, err
	}
	if validateAll {
		return hasRoles && hasPermissions, nil
	}
	return hasRoles || hasPermissions, nil
}

// AbilityReport is the PHP ability() check with return_type "both": the outcome
// of every name and whether the check passed. With validateAll there must be no
// false; otherwise at least one true.
func (u *UserHandle) AbilityReport(ctx context.Context, roles, permissions any, validateAll bool) (AbilityReport, error) {
	lookup, err := u.lookup(ctx)
	if err != nil {
		return AbilityReport{}, err
	}
	scope, err := u.checkScope(ctx)
	if err != nil {
		return AbilityReport{}, err
	}
	report := AbilityReport{Roles: map[string]bool{}, Permissions: map[string]bool{}}
	for _, r := range Names(roles) {
		if _, seen := report.Roles[r]; !seen {
			report.RoleOrder = append(report.RoleOrder, r)
		}
		report.Roles[r] = lookup.HasRole(r, scope)
	}
	for _, p := range Names(permissions) {
		if _, seen := report.Permissions[p]; !seen {
			report.PermissionOrder = append(report.PermissionOrder, p)
		}
		report.Permissions[p] = lookup.HasPermission(p, scope)
	}
	anyTrue, anyFalse := false, false
	for _, m := range []map[string]bool{report.Roles, report.Permissions} {
		for _, has := range m {
			if has {
				anyTrue = true
			} else {
				anyFalse = true
			}
		}
	}
	if validateAll {
		report.Passes = !anyFalse
	} else {
		report.Passes = anyTrue
	}
	return report, nil
}

// AllPermissions returns every permission the subject has, direct and through
// roles, once each. Without a team this is every team.
func (u *UserHandle) AllPermissions(ctx context.Context) ([]Record, error) {
	if u.team == nil {
		return u.allPermissions(ctx, TeamScope{Kind: ScopeAny})
	}
	ref, err := ToRef(u.team)
	if err != nil {
		return nil, err
	}
	return u.allPermissionsRef(ctx, &ref)
}

// AllPermissionsWithoutTeam returns only the permissions given without a team.
func (u *UserHandle) AllPermissionsWithoutTeam(ctx context.Context) ([]Record, error) {
	return u.allPermissions(ctx, TeamScope{Kind: ScopeNoTeam})
}

func (u *UserHandle) allPermissionsRef(ctx context.Context, ref *Ref) ([]Record, error) {
	if !u.engine.Settings().Teams {
		return u.allPermissions(ctx, TeamScope{Kind: ScopeAny})
	}
	id, found, err := u.teamID(ctx, *ref)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return u.allPermissions(ctx, TeamScope{Kind: ScopeTeam, Team: id})
}

func (u *UserHandle) allPermissions(ctx context.Context, scope TeamScope) ([]Record, error) {
	if !u.engine.Settings().Teams {
		scope = TeamScope{Kind: ScopeAny}
	}
	return u.engine.store.AllPermissions(ctx, u.subject, scope)
}

// AllTeams returns the teams the subject has a role or a permission in. Empty
// when teams are off.
func (u *UserHandle) AllTeams(ctx context.Context) ([]Record, error) {
	if !u.engine.Settings().Teams {
		return nil, nil
	}
	return u.engine.store.TeamsOf(ctx, u.subject)
}

// AddRole adds a role. Adding one the subject already has (in that team) does
// nothing.
func (u *UserHandle) AddRole(ctx context.Context, role any) error {
	return u.attach(ctx, KindRole, role)
}

// AddRoles adds several roles.
func (u *UserHandle) AddRoles(ctx context.Context, roles ...any) error {
	for _, r := range roles {
		if err := u.attach(ctx, KindRole, r); err != nil {
			return err
		}
	}
	return nil
}

// RemoveRole removes a role. Removing one the subject does not have does
// nothing.
func (u *UserHandle) RemoveRole(ctx context.Context, role any) error {
	return u.detach(ctx, KindRole, role)
}

// RemoveRoles removes several roles. An empty list removes nothing: to remove
// them all, use SyncRoles with no roles.
func (u *UserHandle) RemoveRoles(ctx context.Context, roles ...any) error {
	for _, r := range roles {
		if err := u.detach(ctx, KindRole, r); err != nil {
			return err
		}
	}
	return nil
}

// SyncRoles makes the subject's roles (in the team, if any) exactly these.
func (u *UserHandle) SyncRoles(ctx context.Context, roles ...any) error {
	return u.sync(ctx, KindRole, roles, true)
}

// SyncRolesWithoutDetaching adds these roles without removing the others.
func (u *UserHandle) SyncRolesWithoutDetaching(ctx context.Context, roles ...any) error {
	return u.sync(ctx, KindRole, roles, false)
}

// GivePermission gives the subject a permission directly.
func (u *UserHandle) GivePermission(ctx context.Context, permission any) error {
	return u.attach(ctx, KindPermission, permission)
}

// GivePermissions gives several permissions.
func (u *UserHandle) GivePermissions(ctx context.Context, permissions ...any) error {
	for _, p := range permissions {
		if err := u.attach(ctx, KindPermission, p); err != nil {
			return err
		}
	}
	return nil
}

// RemovePermission takes a direct permission away.
func (u *UserHandle) RemovePermission(ctx context.Context, permission any) error {
	return u.detach(ctx, KindPermission, permission)
}

// RemovePermissions takes several direct permissions away.
func (u *UserHandle) RemovePermissions(ctx context.Context, permissions ...any) error {
	for _, p := range permissions {
		if err := u.detach(ctx, KindPermission, p); err != nil {
			return err
		}
	}
	return nil
}

// SyncPermissions makes the subject's direct permissions (in the team, if any)
// exactly these.
func (u *UserHandle) SyncPermissions(ctx context.Context, permissions ...any) error {
	return u.sync(ctx, KindPermission, permissions, true)
}

// SyncPermissionsWithoutDetaching gives these permissions without removing the
// others.
func (u *UserHandle) SyncPermissionsWithoutDetaching(ctx context.Context, permissions ...any) error {
	return u.sync(ctx, KindPermission, permissions, false)
}

func (u *UserHandle) attach(ctx context.Context, kind Kind, value any) error {
	id, err := u.engine.resolve(ctx, kind, value)
	if err != nil {
		return err
	}
	team, err := u.writeTeam(ctx)
	if err != nil {
		return err
	}
	added, err := u.engine.store.Attach(ctx, u.subject, kind, id, team)
	if err != nil || !added {
		return err
	}
	if err := u.FlushCache(ctx); err != nil {
		return err
	}
	if kind == KindRole {
		return u.engine.dispatch(ctx, RoleAdded{Subject: u.subject, Role: id, Team: team})
	}
	return u.engine.dispatch(ctx, PermissionAdded{Holder: Holder{Subject: &u.subject}, Permission: id, Team: team})
}

func (u *UserHandle) detach(ctx context.Context, kind Kind, value any) error {
	id, err := u.engine.resolve(ctx, kind, value)
	if err != nil {
		return err
	}
	team, err := u.writeTeam(ctx)
	if err != nil {
		return err
	}
	removed, err := u.engine.store.Detach(ctx, u.subject, kind, id, team)
	if err != nil || !removed {
		return err
	}
	if err := u.FlushCache(ctx); err != nil {
		return err
	}
	if kind == KindRole {
		return u.engine.dispatch(ctx, RoleRemoved{Subject: u.subject, Role: id, Team: team})
	}
	return u.engine.dispatch(ctx, PermissionRemoved{Holder: Holder{Subject: &u.subject}, Permission: id, Team: team})
}

func (u *UserHandle) sync(ctx context.Context, kind Kind, values []any, detaching bool) error {
	team, err := u.writeTeam(ctx)
	if err != nil {
		return err
	}
	var ids []int64
	for _, v := range values {
		id, err := u.engine.resolve(ctx, kind, v)
		if err != nil {
			return err
		}
		if !containsID(ids, id) {
			ids = append(ids, id)
		}
	}
	changes, err := u.engine.store.Sync(ctx, u.subject, kind, ids, team, detaching)
	if err != nil {
		return err
	}
	if err := u.FlushCache(ctx); err != nil {
		return err
	}
	if kind == KindRole {
		return u.engine.dispatch(ctx, RoleSynced{Subject: u.subject, Changes: changes, Team: team})
	}
	return u.engine.dispatch(ctx, PermissionSynced{Holder: Holder{Subject: &u.subject}, Changes: changes, Team: team})
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// RoleHandle is a role: its permissions.
type RoleHandle struct {
	engine *Laratrust
	id     int64
}

// Role returns a handle for a role by key or name; ErrNotFound for a name no
// role has.
func (l *Laratrust) Role(ctx context.Context, role any) (*RoleHandle, error) {
	id, err := l.resolve(ctx, KindRole, role)
	if err != nil {
		return nil, err
	}
	return &RoleHandle{engine: l, id: id}, nil
}

// RoleByID returns a handle for the role with this key without checking that it
// exists.
func (l *Laratrust) RoleByID(id int64) *RoleHandle { return &RoleHandle{engine: l, id: id} }

// ID returns the role's key.
func (r *RoleHandle) ID() int64 { return r.id }

func (r *RoleHandle) granted(ctx context.Context) (map[string]bool, error) {
	roles, err := r.engine.loadRoles(ctx, []int64{r.id})
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, p := range roles[r.id].Permissions {
		set[p] = true
	}
	return set, nil
}

// HasPermission reports whether the role has one of the permissions (wildcards
// allowed in the requested name). An empty list passes.
func (r *RoleHandle) HasPermission(ctx context.Context, permissions any) (bool, error) {
	return r.HasPermissions(ctx, Names(permissions), false)
}

// HasAllPermissions reports whether the role has every one of the permissions.
func (r *RoleHandle) HasAllPermissions(ctx context.Context, permissions any) (bool, error) {
	return r.HasPermissions(ctx, Names(permissions), true)
}

// HasPermissions is HasPermission with requireAll chosen at run time.
func (r *RoleHandle) HasPermissions(ctx context.Context, permissions []string, requireAll bool) (bool, error) {
	if len(permissions) == 0 {
		return true, nil
	}
	granted, err := r.granted(ctx)
	if err != nil {
		return false, err
	}
	return anyOrAll(permissions, requireAll, func(n string) bool { return grants(granted, n) }), nil
}

// DoesntHavePermission is the opposite of HasPermission.
func (r *RoleHandle) DoesntHavePermission(ctx context.Context, permissions any) (bool, error) {
	ok, err := r.HasPermission(ctx, permissions)
	return !ok, err
}

// Permissions returns the role's permission records.
func (r *RoleHandle) Permissions(ctx context.Context) ([]Record, error) {
	return r.engine.store.RolePermissions(ctx, r.id)
}

// GivePermission gives the role a permission. Giving one it already has does
// nothing.
func (r *RoleHandle) GivePermission(ctx context.Context, permission any) error {
	id, err := r.engine.resolve(ctx, KindPermission, permission)
	if err != nil {
		return err
	}
	added, err := r.engine.store.RoleAttach(ctx, r.id, id)
	if err != nil || !added {
		return err
	}
	if err := r.FlushCache(ctx); err != nil {
		return err
	}
	return r.engine.dispatch(ctx, PermissionAdded{Holder: Holder{Role: r.id}, Permission: id})
}

// GivePermissions gives the role several permissions.
func (r *RoleHandle) GivePermissions(ctx context.Context, permissions ...any) error {
	for _, p := range permissions {
		if err := r.GivePermission(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// RemovePermission takes a permission from the role. Removing one it does not
// have does nothing.
func (r *RoleHandle) RemovePermission(ctx context.Context, permission any) error {
	id, err := r.engine.resolve(ctx, KindPermission, permission)
	if err != nil {
		return err
	}
	removed, err := r.engine.store.RoleDetach(ctx, r.id, id)
	if err != nil || !removed {
		return err
	}
	if err := r.FlushCache(ctx); err != nil {
		return err
	}
	return r.engine.dispatch(ctx, PermissionRemoved{Holder: Holder{Role: r.id}, Permission: id})
}

// RemovePermissions takes several permissions from the role.
func (r *RoleHandle) RemovePermissions(ctx context.Context, permissions ...any) error {
	for _, p := range permissions {
		if err := r.RemovePermission(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// SyncPermissions makes the role's permissions exactly these.
func (r *RoleHandle) SyncPermissions(ctx context.Context, permissions ...any) error {
	var ids []int64
	for _, p := range permissions {
		id, err := r.engine.resolve(ctx, KindPermission, p)
		if err != nil {
			return err
		}
		if !containsID(ids, id) {
			ids = append(ids, id)
		}
	}
	changes, err := r.engine.store.RoleSync(ctx, r.id, ids)
	if err != nil {
		return err
	}
	if err := r.FlushCache(ctx); err != nil {
		return err
	}
	return r.engine.dispatch(ctx, PermissionSynced{Holder: Holder{Role: r.id}, Changes: changes})
}

// FlushCache forgets the role's name and permissions from the cache.
func (r *RoleHandle) FlushCache(ctx context.Context) error { return r.engine.forgetRole(ctx, r.id) }
