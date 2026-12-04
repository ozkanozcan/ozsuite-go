package laratrust

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

type pivotRow struct {
	subject Subject
	id      int64
	team    *int64
}

type cacheEntry struct {
	value   string
	expires time.Time
}

// MemoryStore keeps roles, permissions, teams and assignments in memory. It is
// safe for concurrent use. It also implements [Cache] and [Dispatcher] (events
// are recorded and read with Events).
type MemoryStore struct {
	settings Settings

	mu          sync.Mutex
	nextID      map[Kind]int64
	records     map[Kind][]Record
	rolePerm    [][2]int64
	roleUser    []pivotRow
	permUser    []pivotRow
	cache       map[string]cacheEntry
	events      []any
	nowFunction func() time.Time
}

// NewMemoryStore returns an empty store.
func NewMemoryStore(settings Settings) *MemoryStore {
	return &MemoryStore{
		settings: settings, nextID: map[Kind]int64{}, records: map[Kind][]Record{},
		cache: map[string]cacheEntry{}, nowFunction: time.Now,
	}
}

// Settings implements Store.
func (m *MemoryStore) Settings() Settings { return m.settings }

// Events returns the events the store received, oldest first.
func (m *MemoryStore) Events() []any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]any(nil), m.events...)
}

// TakeEvents returns the recorded events and clears the list.
func (m *MemoryStore) TakeEvents() []any {
	m.mu.Lock()
	defer m.mu.Unlock()
	events := m.events
	m.events = nil
	return events
}

// CachedEntries returns how many unexpired entries the in-memory cache holds.
func (m *MemoryStore) CachedEntries() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, e := range m.cache {
		if e.expires.After(m.nowFunction()) {
			n++
		}
	}
	return n
}

func (m *MemoryStore) team(team *int64) *int64 {
	if m.settings.Teams {
		return team
	}
	return nil
}

func sameTeam(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (m *MemoryStore) scopeMatches(s TeamScope, team *int64) bool {
	if !m.settings.Teams {
		return s.Kind != ScopeUnknown
	}
	switch s.Kind {
	case ScopeAny:
		return true
	case ScopeNoTeam:
		return team == nil
	case ScopeTeam:
		return team != nil && *team == s.Team
	}
	return false
}

func (m *MemoryStore) record(kind Kind, id int64) (Record, bool) {
	for _, r := range m.records[kind] {
		if r.ID == id {
			return r, true
		}
	}
	return Record{}, false
}

func (m *MemoryStore) pivot(kind Kind) *[]pivotRow {
	if kind == KindRole {
		return &m.roleUser
	}
	return &m.permUser
}

func (m *MemoryStore) rolePermIDs(role int64) []int64 {
	var ids []int64
	for _, p := range m.rolePerm {
		if p[0] == role {
			ids = append(ids, p[1])
		}
	}
	return ids
}

// FindID implements Store.
func (m *MemoryStore) FindID(_ context.Context, kind Kind, name string) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.records[kind] {
		if r.Name == name {
			return r.ID, true, nil
		}
	}
	return 0, false, nil
}

// Assignments implements Store.
func (m *MemoryStore) Assignments(_ context.Context, s Subject) (StoredAssignments, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out StoredAssignments
	for _, row := range m.roleUser {
		if row.subject == s {
			out.Roles = append(out.Roles, RoleAssignment{ID: row.id, Team: row.team})
		}
	}
	for _, row := range m.permUser {
		if row.subject != s {
			continue
		}
		if p, ok := m.record(KindPermission, row.id); ok {
			out.Permissions = append(out.Permissions, PermissionAssignment{Name: p.Name, Team: row.team})
		}
	}
	return out, nil
}

// RolesData implements Store.
func (m *MemoryStore) RolesData(_ context.Context, ids []int64) (map[int64]RoleData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]RoleData{}
	for _, id := range ids {
		role, ok := m.record(KindRole, id)
		if !ok {
			continue
		}
		data := RoleData{Name: role.Name, Exists: true}
		for _, pid := range m.rolePermIDs(id) {
			if p, ok := m.record(KindPermission, pid); ok {
				data.Permissions = append(data.Permissions, p.Name)
			}
		}
		out[id] = data
	}
	return out, nil
}

// Attach implements Store.
func (m *MemoryStore) Attach(_ context.Context, s Subject, kind Kind, id int64, team *int64) (bool, error) {
	team = m.team(team)
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pivot(kind)
	for _, row := range *p {
		if row.subject == s && row.id == id && (!m.settings.Teams || sameTeam(row.team, team)) {
			return false, nil
		}
	}
	*p = append(*p, pivotRow{subject: s, id: id, team: team})
	return true, nil
}

// Detach implements Store.
func (m *MemoryStore) Detach(_ context.Context, s Subject, kind Kind, id int64, team *int64) (bool, error) {
	team = m.team(team)
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pivot(kind)
	kept := (*p)[:0:0]
	for _, row := range *p {
		if row.subject == s && row.id == id && (!m.settings.Teams || sameTeam(row.team, team)) {
			continue
		}
		kept = append(kept, row)
	}
	removed := len(kept) != len(*p)
	*p = kept
	return removed, nil
}

// Sync implements Store.
func (m *MemoryStore) Sync(_ context.Context, s Subject, kind Kind, ids []int64, team *int64, detaching bool) (SyncChanges, error) {
	team = m.team(team)
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pivot(kind)
	in := func(row pivotRow) bool {
		return row.subject == s && (!m.settings.Teams || sameTeam(row.team, team))
	}
	current := map[int64]bool{}
	for _, row := range *p {
		if in(row) {
			current[row.id] = true
		}
	}
	wanted := map[int64]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var changes SyncChanges
	if detaching {
		var gone []int64
		for id := range current {
			if !wanted[id] {
				gone = append(gone, id)
			}
		}
		sort.Slice(gone, func(i, j int) bool { return gone[i] < gone[j] })
		changes.Detached = gone
		kept := (*p)[:0:0]
		for _, row := range *p {
			if in(row) && !wanted[row.id] {
				continue
			}
			kept = append(kept, row)
		}
		*p = kept
	}
	added := map[int64]bool{}
	for _, id := range ids {
		if current[id] || added[id] {
			continue
		}
		added[id] = true
		changes.Attached = append(changes.Attached, id)
		*p = append(*p, pivotRow{subject: s, id: id, team: team})
	}
	return changes, nil
}

// RoleAttach implements Store.
func (m *MemoryStore) RoleAttach(_ context.Context, role, permission int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.rolePerm {
		if p == [2]int64{role, permission} {
			return false, nil
		}
	}
	m.rolePerm = append(m.rolePerm, [2]int64{role, permission})
	return true, nil
}

// RoleDetach implements Store.
func (m *MemoryStore) RoleDetach(_ context.Context, role, permission int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.rolePerm[:0:0]
	for _, p := range m.rolePerm {
		if p != [2]int64{role, permission} {
			kept = append(kept, p)
		}
	}
	removed := len(kept) != len(m.rolePerm)
	m.rolePerm = kept
	return removed, nil
}

// RoleSync implements Store.
func (m *MemoryStore) RoleSync(_ context.Context, role int64, ids []int64) (SyncChanges, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := map[int64]bool{}
	for _, id := range m.rolePermIDs(role) {
		current[id] = true
	}
	wanted := map[int64]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var changes SyncChanges
	for id := range current {
		if !wanted[id] {
			changes.Detached = append(changes.Detached, id)
		}
	}
	sort.Slice(changes.Detached, func(i, j int) bool { return changes.Detached[i] < changes.Detached[j] })
	kept := m.rolePerm[:0:0]
	for _, p := range m.rolePerm {
		if p[0] == role && !wanted[p[1]] {
			continue
		}
		kept = append(kept, p)
	}
	m.rolePerm = kept
	added := map[int64]bool{}
	for _, id := range ids {
		if current[id] || added[id] {
			continue
		}
		added[id] = true
		changes.Attached = append(changes.Attached, id)
		m.rolePerm = append(m.rolePerm, [2]int64{role, id})
	}
	return changes, nil
}

// Create implements Store.
func (m *MemoryStore) Create(_ context.Context, kind Kind, r NewRecord) (Record, error) {
	if strings.TrimSpace(r.Name) == "" {
		return Record{}, ErrInvalidName
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.records[kind] {
		if existing.Name == r.Name {
			return Record{}, duplicate(kind, r.Name)
		}
	}
	m.nextID[kind]++
	now := m.nowFunction().Unix()
	rec := Record{ID: m.nextID[kind], Name: r.Name, DisplayName: r.DisplayName, Description: r.Description, CreatedAt: now, UpdatedAt: now}
	m.records[kind] = append(m.records[kind], rec)
	return rec, nil
}

// Update implements Store.
func (m *MemoryStore) Update(_ context.Context, kind Kind, id int64, r NewRecord) (Record, error) {
	if strings.TrimSpace(r.Name) == "" {
		return Record{}, ErrInvalidName
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.records[kind] {
		if existing.ID != id && existing.Name == r.Name {
			return Record{}, duplicate(kind, r.Name)
		}
	}
	for i, existing := range m.records[kind] {
		if existing.ID == id {
			existing.Name, existing.DisplayName, existing.Description = r.Name, r.DisplayName, r.Description
			existing.UpdatedAt = m.nowFunction().Unix()
			m.records[kind][i] = existing
			return existing, nil
		}
	}
	return Record{}, notFound(kind, Ref{ID: id, ByKey: true}.String())
}

// Delete implements Store.
func (m *MemoryStore) Delete(_ context.Context, kind Kind, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.records[kind][:0:0]
	for _, r := range m.records[kind] {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	if len(kept) == len(m.records[kind]) {
		return false, nil
	}
	m.records[kind] = kept
	filter := func(rows []pivotRow, drop func(pivotRow) bool) []pivotRow {
		out := rows[:0:0]
		for _, row := range rows {
			if !drop(row) {
				out = append(out, row)
			}
		}
		return out
	}
	switch kind {
	case KindRole:
		m.roleUser = filter(m.roleUser, func(r pivotRow) bool { return r.id == id })
		m.rolePerm = dropPairs(m.rolePerm, func(p [2]int64) bool { return p[0] == id })
	case KindPermission:
		m.permUser = filter(m.permUser, func(r pivotRow) bool { return r.id == id })
		m.rolePerm = dropPairs(m.rolePerm, func(p [2]int64) bool { return p[1] == id })
	case KindTeam:
		isTeam := func(r pivotRow) bool { return r.team != nil && *r.team == id }
		m.roleUser = filter(m.roleUser, isTeam)
		m.permUser = filter(m.permUser, isTeam)
	}
	return true, nil
}

func dropPairs(pairs [][2]int64, drop func([2]int64) bool) [][2]int64 {
	out := pairs[:0:0]
	for _, p := range pairs {
		if !drop(p) {
			out = append(out, p)
		}
	}
	return out
}

// Find implements Store.
func (m *MemoryStore) Find(_ context.Context, kind Kind, id int64) (Record, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.record(kind, id)
	return r, ok, nil
}

// FindByName implements Store.
func (m *MemoryStore) FindByName(_ context.Context, kind Kind, name string) (Record, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.records[kind] {
		if r.Name == name {
			return r, true, nil
		}
	}
	return Record{}, false, nil
}

// All implements Store.
func (m *MemoryStore) All(_ context.Context, kind Kind) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]Record(nil), m.records[kind]...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Dependents implements Store.
func (m *MemoryStore) Dependents(_ context.Context, kind Kind, id int64) (Dependents, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var d Dependents
	seen := map[Subject]bool{}
	push := func(s Subject) {
		if !seen[s] {
			seen[s] = true
			d.Subjects = append(d.Subjects, s)
		}
	}
	switch kind {
	case KindRole:
		for _, row := range m.roleUser {
			if row.id == id {
				push(row.subject)
			}
		}
	case KindPermission:
		for _, row := range m.permUser {
			if row.id == id {
				push(row.subject)
			}
		}
		for _, p := range m.rolePerm {
			if p[1] != id {
				continue
			}
			d.Roles = append(d.Roles, p[0])
			for _, row := range m.roleUser {
				if row.id == p[0] {
					push(row.subject)
				}
			}
		}
	case KindTeam:
		for _, row := range append(append([]pivotRow(nil), m.roleUser...), m.permUser...) {
			if row.team != nil && *row.team == id {
				push(row.subject)
			}
		}
	}
	return d, nil
}

// RolePermissions implements Store.
func (m *MemoryStore) RolePermissions(_ context.Context, role int64) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	for _, id := range m.rolePermIDs(role) {
		if p, ok := m.record(KindPermission, id); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// AllPermissions implements Store.
func (m *MemoryStore) AllPermissions(_ context.Context, s Subject, scope TeamScope) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	seen := map[int64]bool{}
	push := func(r Record) {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
		}
	}
	for _, row := range m.permUser {
		if row.subject == s && m.scopeMatches(scope, row.team) {
			if p, ok := m.record(KindPermission, row.id); ok {
				push(p)
			}
		}
	}
	for _, row := range m.roleUser {
		if row.subject != s || !m.scopeMatches(scope, row.team) {
			continue
		}
		if _, ok := m.record(KindRole, row.id); !ok {
			continue
		}
		for _, pid := range m.rolePermIDs(row.id) {
			if p, ok := m.record(KindPermission, pid); ok {
				push(p)
			}
		}
	}
	return out, nil
}

// TeamsOf implements Store.
func (m *MemoryStore) TeamsOf(_ context.Context, s Subject) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	seen := map[int64]bool{}
	for _, row := range append(append([]pivotRow(nil), m.roleUser...), m.permUser...) {
		if row.subject != s || row.team == nil || seen[*row.team] {
			continue
		}
		if t, ok := m.record(KindTeam, *row.team); ok {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func sortedKeys(set map[int64]bool) []int64 {
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// SubjectsWithRole implements Store.
func (m *MemoryStore) SubjectsWithRole(_ context.Context, userType string, names []string, scope TeamScope) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := map[int64]bool{}
	for _, row := range m.roleUser {
		r, ok := m.record(KindRole, row.id)
		if row.subject.Type == userType && ok && contains(names, r.Name) && m.scopeMatches(scope, row.team) {
			found[row.subject.ID] = true
		}
	}
	return sortedKeys(found), nil
}

// SubjectsWithPermission implements Store.
func (m *MemoryStore) SubjectsWithPermission(_ context.Context, userType string, names []string, scope TeamScope) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := map[int64]bool{}
	for _, row := range m.permUser {
		p, ok := m.record(KindPermission, row.id)
		if row.subject.Type == userType && ok && contains(names, p.Name) && m.scopeMatches(scope, row.team) {
			found[row.subject.ID] = true
		}
	}
	for _, row := range m.roleUser {
		if row.subject.Type != userType || !m.scopeMatches(scope, row.team) {
			continue
		}
		if _, ok := m.record(KindRole, row.id); !ok {
			continue
		}
		for _, pid := range m.rolePermIDs(row.id) {
			if p, ok := m.record(KindPermission, pid); ok && contains(names, p.Name) {
				found[row.subject.ID] = true
			}
		}
	}
	return sortedKeys(found), nil
}

// SubjectsWithoutRoles implements Store.
func (m *MemoryStore) SubjectsWithoutRoles(_ context.Context, userType string, candidates []int64) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	with := map[int64]bool{}
	for _, row := range m.roleUser {
		if row.subject.Type == userType {
			with[row.subject.ID] = true
		}
	}
	var out []int64
	for _, id := range candidates {
		if !with[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// SubjectsWithoutPermissions implements Store.
func (m *MemoryStore) SubjectsWithoutPermissions(_ context.Context, userType string, candidates []int64) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	with := map[int64]bool{}
	for _, row := range m.permUser {
		if row.subject.Type == userType {
			with[row.subject.ID] = true
		}
	}
	for _, row := range m.roleUser {
		if row.subject.Type == userType && len(m.rolePermIDs(row.id)) > 0 {
			with[row.subject.ID] = true
		}
	}
	var out []int64
	for _, id := range candidates {
		if !with[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// Truncate implements Store.
func (m *MemoryStore) Truncate(_ context.Context, records bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rolePerm, m.roleUser, m.permUser = nil, nil, nil
	if records {
		delete(m.records, KindRole)
		delete(m.records, KindPermission)
		delete(m.nextID, KindRole)
		delete(m.nextID, KindPermission)
	}
	return nil
}

// CacheGet implements Cache.
func (m *MemoryStore) CacheGet(_ context.Context, keys []string) ([]*string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*string, len(keys))
	for i, key := range keys {
		if e, ok := m.cache[key]; ok && e.expires.After(m.nowFunction()) {
			v := e.value
			out[i] = &v
		}
	}
	return out, nil
}

// CachePut implements Cache.
func (m *MemoryStore) CachePut(_ context.Context, entries map[string]string, ttlSeconds int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	expires := m.nowFunction().Add(time.Duration(ttlSeconds) * time.Second)
	for k, v := range entries {
		m.cache[k] = cacheEntry{value: v, expires: expires}
	}
	return nil
}

// CacheForget implements Cache.
func (m *MemoryStore) CacheForget(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.cache, key)
	return nil
}

// Dispatch implements Dispatcher.
func (m *MemoryStore) Dispatch(_ context.Context, event any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, event)
	return nil
}
