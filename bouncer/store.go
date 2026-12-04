package bouncer

import (
	"context"
	"sort"
	"sync"
)

// Tables are the table names, so an application can rename or prefix them.
type Tables struct {
	Abilities, Roles, AssignedRoles, Permissions string
}

// PrefixedTables returns the default names with a prefix.
func PrefixedTables(prefix string) Tables {
	return Tables{prefix + "abilities", prefix + "roles", prefix + "assigned_roles", prefix + "permissions"}
}

// EntityTarget is an ability about one specific record.
type EntityTarget struct {
	AbilityID int64
	Kind      string
	ID        int64
}

// Store is where abilities, roles, assignments and permissions live. Every
// call that touches tenant data receives the current [Scope].
type Store interface {
	FindAbility(ctx context.Context, scope Scope, spec AbilitySpec) (*Ability, error)
	FindSimpleAbilities(ctx context.Context, scope Scope, names []string) ([]Ability, error)
	InsertAbility(ctx context.Context, scope Scope, a NewAbility) (Ability, error)
	AbilitiesByIDs(ctx context.Context, scope Scope, ids []int64) ([]Ability, error)
	AllAbilities(ctx context.Context, scope Scope) ([]Ability, error)
	UpdateAbility(ctx context.Context, a Ability) error
	DeleteAbilities(ctx context.Context, ids []int64) (int64, error)

	FindRoles(ctx context.Context, scope Scope, names []string, ids []int64) ([]Role, error)
	AllRoles(ctx context.Context, scope Scope) ([]Role, error)
	InsertRole(ctx context.Context, scope Scope, name, title string) (Role, error)
	DeleteRole(ctx context.Context, id int64) error

	RolesOf(ctx context.Context, scope Scope, authority Entity) ([]Role, error)
	AttachRoles(ctx context.Context, scope Scope, roleIDs []int64, authorities []Entity) error
	DetachRoles(ctx context.Context, scope Scope, roleIDs []int64, authorities []Entity) (int64, error)
	// CountRolesByAuthority maps authority ids of a kind to how many of the named roles each has.
	CountRolesByAuthority(ctx context.Context, scope Scope, kind string, roleNames []string) (map[int64]int, error)
	AuthoritiesWithRoles(ctx context.Context, scope Scope, kind string, roleIDs []int64) ([]int64, error)

	PermissionAbilityIDs(ctx context.Context, scope Scope, h Holder, abilityIDs []int64, forbidden bool) ([]int64, error)
	AttachPermissions(ctx context.Context, scope Scope, h Holder, abilityIDs []int64, forbidden bool) error
	// DetachPermissions removes permissions; forbidden nil removes allows and forbids.
	DetachPermissions(ctx context.Context, scope Scope, h Holder, abilityIDs []int64, forbidden *bool) (int64, error)
	HolderAbilityIDs(ctx context.Context, scope Scope, h Holder, forbidden bool) ([]int64, error)

	// AbilitiesFor returns the abilities an authority has (allowed) or is forbidden: its own, its roles' and everyone's.
	AbilitiesFor(ctx context.Context, scope Scope, authority Entity, allowed bool) ([]Ability, error)

	UnassignedAbilityIDs(ctx context.Context) ([]int64, error)
	EntityTargets(ctx context.Context) ([]EntityTarget, error)
	PurgeAuthority(ctx context.Context, authority Entity) error
}

type assigned struct {
	id, roleID, entityID int64
	entityType           string
	scope                *int64
}

type permission struct {
	id, abilityID int64
	entityID      *int64
	entityType    *string
	forbidden     bool
	scope         *int64
}

// MemoryStore is a [Store] in memory, safe for concurrent use.
type MemoryStore struct {
	mu          sync.Mutex
	abilities   []Ability
	roles       []Role
	assigned    []assigned
	permissions []permission
	next        int64
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

func (m *MemoryStore) id() int64 { m.next++; return m.next }

func eqPtr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func eqStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func containsInt(list []int64, v int64) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (m *MemoryStore) FindAbility(_ context.Context, scope Scope, s AbilitySpec) (*Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.abilities {
		if scope.SeesModel(a.Scope) && a.Name == s.Name && eqStrPtr(a.EntityType, s.EntityType) &&
			eqPtr(a.EntityID, s.EntityID) && a.OnlyOwned == s.OnlyOwned {
			c := a
			return &c, nil
		}
	}
	return nil, nil
}

func (m *MemoryStore) FindSimpleAbilities(_ context.Context, scope Scope, names []string) ([]Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Ability
	for _, a := range m.abilities {
		if scope.SeesModel(a.Scope) && a.EntityType == nil && containsStr(names, a.Name) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *MemoryStore) InsertAbility(_ context.Context, scope Scope, n NewAbility) (Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := Ability{ID: m.id(), Name: n.Name, Title: n.Title, EntityID: n.EntityID, EntityType: n.EntityType,
		OnlyOwned: n.OnlyOwned, Options: n.Options, Scope: scope.ModelScope()}
	m.abilities = append(m.abilities, a)
	return a, nil
}

func (m *MemoryStore) AbilitiesByIDs(_ context.Context, scope Scope, ids []int64) ([]Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Ability
	for _, a := range m.abilities {
		if containsInt(ids, a.ID) && scope.SeesModel(a.Scope) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *MemoryStore) AllAbilities(_ context.Context, scope Scope) ([]Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Ability
	for _, a := range m.abilities {
		if scope.SeesModel(a.Scope) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *MemoryStore) UpdateAbility(_ context.Context, a Ability) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.abilities {
		if m.abilities[i].ID == a.ID {
			m.abilities[i] = a
		}
	}
	return nil
}

func (m *MemoryStore) DeleteAbilities(_ context.Context, ids []int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var kept []Ability
	for _, a := range m.abilities {
		if !containsInt(ids, a.ID) {
			kept = append(kept, a)
		}
	}
	n := int64(len(m.abilities) - len(kept))
	m.abilities = kept
	var perms []permission
	for _, p := range m.permissions {
		if !containsInt(ids, p.abilityID) {
			perms = append(perms, p)
		}
	}
	m.permissions = perms
	return n, nil
}

func (m *MemoryStore) FindRoles(_ context.Context, scope Scope, names []string, ids []int64) ([]Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Role
	for _, r := range m.roles {
		if scope.SeesModel(r.Scope) && (containsStr(names, r.Name) || containsInt(ids, r.ID)) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *MemoryStore) AllRoles(_ context.Context, scope Scope) ([]Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Role
	for _, r := range m.roles {
		if scope.SeesModel(r.Scope) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *MemoryStore) InsertRole(_ context.Context, scope Scope, name, title string) (Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.roles {
		if r.Name == name && eqPtr(r.Scope, scope.ModelScope()) {
			return Role{}, ErrRoleExists
		}
	}
	r := Role{ID: m.id(), Name: name, Title: title, Scope: scope.ModelScope()}
	m.roles = append(m.roles, r)
	return r, nil
}

func (m *MemoryStore) DeleteRole(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var roles []Role
	for _, r := range m.roles {
		if r.ID != id {
			roles = append(roles, r)
		}
	}
	m.roles = roles
	var as []assigned
	for _, a := range m.assigned {
		if a.roleID != id {
			as = append(as, a)
		}
	}
	m.assigned = as
	var ps []permission
	for _, p := range m.permissions {
		if !(p.entityType != nil && *p.entityType == RoleKind && p.entityID != nil && *p.entityID == id) {
			ps = append(ps, p)
		}
	}
	m.permissions = ps
	return nil
}

func (m *MemoryStore) roleVisible(scope Scope, id int64) bool {
	for _, r := range m.roles {
		if r.ID == id && scope.SeesModel(r.Scope) {
			return true
		}
	}
	return false
}

func (m *MemoryStore) RolesOf(_ context.Context, scope Scope, a Entity) ([]Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Role
	seen := map[int64]bool{}
	for _, row := range m.assigned {
		if a.HasID && row.entityID == a.ID && row.entityType == a.Kind && scope.SeesRelation(row.scope) && !seen[row.roleID] {
			for _, r := range m.roles {
				if r.ID == row.roleID && scope.SeesModel(r.Scope) {
					out = append(out, r)
					seen[r.ID] = true
				}
			}
		}
	}
	return out, nil
}

func (m *MemoryStore) AttachRoles(_ context.Context, scope Scope, roleIDs []int64, authorities []Entity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rid := range roleIDs {
		for _, a := range authorities {
			id, err := a.requireID()
			if err != nil {
				return err
			}
			exists := false
			for _, row := range m.assigned {
				if row.roleID == rid && row.entityID == id && row.entityType == a.Kind && scope.SeesRelation(row.scope) {
					exists = true
				}
			}
			if !exists {
				m.assigned = append(m.assigned, assigned{id: m.id(), roleID: rid, entityID: id, entityType: a.Kind, scope: scope.AttachScope(false)})
			}
		}
	}
	return nil
}

func (m *MemoryStore) DetachRoles(_ context.Context, scope Scope, roleIDs []int64, authorities []Entity) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	attach := scope.AttachScope(false)
	var kept []assigned
	var n int64
	for _, row := range m.assigned {
		hit := containsInt(roleIDs, row.roleID) && (attach == nil || eqPtr(row.scope, attach))
		if hit {
			found := false
			for _, a := range authorities {
				if a.HasID && a.ID == row.entityID && a.Kind == row.entityType {
					found = true
				}
			}
			hit = found
		}
		if hit {
			n++
		} else {
			kept = append(kept, row)
		}
	}
	m.assigned = kept
	return n, nil
}

func (m *MemoryStore) CountRolesByAuthority(_ context.Context, scope Scope, kind string, names []string) (map[int64]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sets := map[int64]map[int64]bool{}
	for _, row := range m.assigned {
		if row.entityType != kind || !scope.SeesRelation(row.scope) {
			continue
		}
		for _, r := range m.roles {
			if r.ID == row.roleID && scope.SeesModel(r.Scope) && containsStr(names, r.Name) {
				if sets[row.entityID] == nil {
					sets[row.entityID] = map[int64]bool{}
				}
				sets[row.entityID][r.ID] = true
			}
		}
	}
	out := map[int64]int{}
	for id, s := range sets {
		out[id] = len(s)
	}
	return out, nil
}

func (m *MemoryStore) AuthoritiesWithRoles(_ context.Context, scope Scope, kind string, roleIDs []int64) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := map[int64]bool{}
	for _, row := range m.assigned {
		if row.entityType == kind && containsInt(roleIDs, row.roleID) && scope.SeesRelation(row.scope) && m.roleVisible(scope, row.roleID) {
			set[row.entityID] = true
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func holderMatches(p permission, h Holder) bool {
	if h.Everyone {
		return p.entityID == nil
	}
	return p.entityID != nil && h.Entity.HasID && *p.entityID == h.Entity.ID && p.entityType != nil && *p.entityType == h.Entity.Kind
}

func (m *MemoryStore) PermissionAbilityIDs(_ context.Context, scope Scope, h Holder, ids []int64, forbidden bool) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []int64
	for _, p := range m.permissions {
		if holderMatches(p, h) && p.forbidden == forbidden && containsInt(ids, p.abilityID) && scope.SeesRelation(p.scope) {
			out = append(out, p.abilityID)
		}
	}
	return out, nil
}

func (m *MemoryStore) AttachPermissions(_ context.Context, scope Scope, h Holder, ids []int64, forbidden bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, aid := range ids {
		p := permission{id: m.id(), abilityID: aid, forbidden: forbidden, scope: scope.AttachScope(h.IsRole())}
		if !h.Everyone {
			id, err := h.Entity.requireID()
			if err != nil {
				return err
			}
			p.entityID, p.entityType = intPtr(id), strPtr(h.Entity.Kind)
		}
		m.permissions = append(m.permissions, p)
	}
	return nil
}

func (m *MemoryStore) DetachPermissions(_ context.Context, scope Scope, h Holder, ids []int64, forbidden *bool) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var kept []permission
	var n int64
	for _, p := range m.permissions {
		hit := holderMatches(p, h) && containsInt(ids, p.abilityID) && (forbidden == nil || p.forbidden == *forbidden) && scope.SeesRelation(p.scope)
		if hit {
			n++
		} else {
			kept = append(kept, p)
		}
	}
	m.permissions = kept
	return n, nil
}

func (m *MemoryStore) HolderAbilityIDs(_ context.Context, scope Scope, h Holder, forbidden bool) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []int64
	for _, p := range m.permissions {
		if holderMatches(p, h) && p.forbidden == forbidden && scope.SeesRelation(p.scope) {
			out = append(out, p.abilityID)
		}
	}
	return out, nil
}

func (m *MemoryStore) AbilitiesFor(_ context.Context, scope Scope, a Entity, allowed bool) ([]Ability, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	roleIDs := map[int64]bool{}
	for _, row := range m.assigned {
		if a.HasID && row.entityID == a.ID && row.entityType == a.Kind && scope.SeesRelation(row.scope) && m.roleVisible(scope, row.roleID) {
			roleIDs[row.roleID] = true
		}
	}
	ids := map[int64]bool{}
	for _, p := range m.permissions {
		if p.forbidden != !allowed || !scope.SeesRelation(p.scope) {
			continue
		}
		viaRole := p.entityType != nil && *p.entityType == RoleKind && p.entityID != nil && roleIDs[*p.entityID]
		direct := p.entityID != nil && a.HasID && *p.entityID == a.ID && p.entityType != nil && *p.entityType == a.Kind
		if viaRole || direct || p.entityID == nil {
			ids[p.abilityID] = true
		}
	}
	var out []Ability
	for _, ab := range m.abilities {
		if ids[ab.ID] && scope.SeesModel(ab.Scope) {
			out = append(out, ab)
		}
	}
	return out, nil
}

func (m *MemoryStore) UnassignedAbilityIDs(context.Context) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []int64
	for _, a := range m.abilities {
		used := false
		for _, p := range m.permissions {
			if p.abilityID == a.ID {
				used = true
			}
		}
		if !used {
			out = append(out, a.ID)
		}
	}
	return out, nil
}

func (m *MemoryStore) EntityTargets(context.Context) ([]EntityTarget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []EntityTarget
	for _, a := range m.abilities {
		if a.EntityType != nil && a.EntityID != nil && *a.EntityType != Wildcard {
			out = append(out, EntityTarget{AbilityID: a.ID, Kind: *a.EntityType, ID: *a.EntityID})
		}
	}
	return out, nil
}

func (m *MemoryStore) PurgeAuthority(_ context.Context, a Entity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var as []assigned
	for _, row := range m.assigned {
		if !(a.HasID && row.entityID == a.ID && row.entityType == a.Kind) {
			as = append(as, row)
		}
	}
	m.assigned = as
	var ps []permission
	for _, p := range m.permissions {
		if !(p.entityID != nil && a.HasID && *p.entityID == a.ID && p.entityType != nil && *p.entityType == a.Kind) {
			ps = append(ps, p)
		}
	}
	m.permissions = ps
	return nil
}
