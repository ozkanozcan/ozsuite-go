package laratrust

import "context"

// Store is the storage a [Laratrust] engine runs on. [MemoryStore] is the
// in-process implementation; the Laravel Go adapter adds a database store.
//
// A team argument is only meaningful when Settings.Teams is on; a store
// ignores it otherwise.
type Store interface {
	// Settings returns the settings the store was built with.
	Settings() Settings
	// FindID returns the key of the role, permission or team with this name.
	FindID(ctx context.Context, kind Kind, name string) (id int64, found bool, err error)
	// Assignments returns the roles and direct permissions stored for the subject.
	Assignments(ctx context.Context, s Subject) (StoredAssignments, error)
	// RolesData returns the names and permission names of the roles with these
	// keys. A role that does not exist is left out.
	RolesData(ctx context.Context, ids []int64) (map[int64]RoleData, error)
	// Attach gives the subject a role or permission (kind). It reports false when
	// the subject already had it (in that team).
	Attach(ctx context.Context, s Subject, kind Kind, id int64, team *int64) (bool, error)
	// Detach takes a role or permission from the subject; false when it did not
	// have it (in that team).
	Detach(ctx context.Context, s Subject, kind Kind, id int64, team *int64) (bool, error)
	// Sync makes the subject's roles or permissions (in that team) match ids. With
	// detaching false nothing is removed.
	Sync(ctx context.Context, s Subject, kind Kind, ids []int64, team *int64, detaching bool) (SyncChanges, error)
	// RoleAttach gives a role a permission; false when it already had it.
	RoleAttach(ctx context.Context, role, permission int64) (bool, error)
	// RoleDetach takes a permission from a role; false when it did not have it.
	RoleDetach(ctx context.Context, role, permission int64) (bool, error)
	// RoleSync makes a role's permissions match ids.
	RoleSync(ctx context.Context, role int64, ids []int64) (SyncChanges, error)
	// Create creates a role, permission or team; ErrDuplicate when the name is taken.
	Create(ctx context.Context, kind Kind, r NewRecord) (Record, error)
	// Update changes a record's name, display name and description.
	Update(ctx context.Context, kind Kind, id int64, r NewRecord) (Record, error)
	// Delete deletes a record and every assignment that references it; false when
	// it did not exist.
	Delete(ctx context.Context, kind Kind, id int64) (bool, error)
	// Find returns one record by key.
	Find(ctx context.Context, kind Kind, id int64) (Record, bool, error)
	// FindByName returns one record by name.
	FindByName(ctx context.Context, kind Kind, name string) (Record, bool, error)
	// All returns every record of a kind, ordered by key.
	All(ctx context.Context, kind Kind) ([]Record, error)
	// Dependents returns who depends on a record.
	Dependents(ctx context.Context, kind Kind, id int64) (Dependents, error)
	// RolePermissions returns the permissions of a role.
	RolePermissions(ctx context.Context, role int64) ([]Record, error)
	// AllPermissions returns the subject's direct permissions plus those of its
	// roles, once each, within the team scope.
	AllPermissions(ctx context.Context, s Subject, scope TeamScope) ([]Record, error)
	// TeamsOf returns the teams the subject has a role or a permission in.
	TeamsOf(ctx context.Context, s Subject) ([]Record, error)
	// SubjectsWithRole returns the keys of the subjects of this type that have one of
	// the roles (by name) within the team scope.
	SubjectsWithRole(ctx context.Context, userType string, names []string, scope TeamScope) ([]int64, error)
	// SubjectsWithPermission is the same for permissions, direct or through a role.
	SubjectsWithPermission(ctx context.Context, userType string, names []string, scope TeamScope) ([]int64, error)
	// SubjectsWithoutRoles returns the candidates that have no role.
	SubjectsWithoutRoles(ctx context.Context, userType string, candidates []int64) ([]int64, error)
	// SubjectsWithoutPermissions returns the candidates that have no permission.
	SubjectsWithoutPermissions(ctx context.Context, userType string, candidates []int64) ([]int64, error)
	// Truncate deletes every assignment, and with records also every role and
	// permission (the seeder's truncate_tables).
	Truncate(ctx context.Context, records bool) error
}

// Cache is an optional interface of a [Store]: a store that implements it gets
// the cache of roles and permissions when Settings.Cache.Enabled is set.
type Cache interface {
	// CacheGet reads entries in the order of keys; a miss is a nil pointer.
	CacheGet(ctx context.Context, keys []string) ([]*string, error)
	// CachePut writes entries that live for ttlSeconds.
	CachePut(ctx context.Context, entries map[string]string, ttlSeconds int) error
	// CacheForget removes an entry.
	CacheForget(ctx context.Context, key string) error
}

// Dispatcher is an optional interface of a [Store]: it receives the events
// (RoleAdded, RoleRemoved, RoleSynced, PermissionAdded, PermissionRemoved and
// PermissionSynced, as values) after an assignment changed.
type Dispatcher interface {
	Dispatch(ctx context.Context, event any) error
}
