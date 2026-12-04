package laratrust

import "sort"

// ScopeKind says which assignments a check looks at.
type ScopeKind int

const (
	// ScopeAny ignores teams: any assignment counts.
	ScopeAny ScopeKind = iota
	// ScopeNoTeam counts only assignments without a team.
	ScopeNoTeam
	// ScopeTeam counts only assignments in one team.
	ScopeTeam
	// ScopeUnknown is a team that does not exist: nothing is assigned in it.
	ScopeUnknown
)

// TeamScope is the team part of a check.
type TeamScope struct {
	Kind ScopeKind
	Team int64
}

func scopeKey(team *int64) TeamScope {
	if team == nil {
		return TeamScope{Kind: ScopeNoTeam}
	}
	return TeamScope{Kind: ScopeTeam, Team: *team}
}

type scope struct {
	roles       map[string]bool
	roleIDs     map[int64]bool
	permissions map[string]bool
}

type assigned struct {
	name  string
	scope TeamScope
}

// PermissionLookup is a lookup table of a subject's roles and permissions, so a
// check is a hash lookup.
type PermissionLookup struct {
	assigned        []assigned
	scopes          map[TeamScope]*scope
	rolePermissions map[int64]map[string]bool
}

func (l *PermissionLookup) at(s TeamScope) *scope {
	if sc, ok := l.scopes[s]; ok {
		return sc
	}
	sc := &scope{roles: map[string]bool{}, roleIDs: map[int64]bool{}, permissions: map[string]bool{}}
	l.scopes[s] = sc
	return sc
}

// BuildLookup builds the lookup from a subject's stored assignments and the
// data of the roles they reference. A role that no longer exists is skipped.
func BuildLookup(a StoredAssignments, roles map[int64]RoleData) *PermissionLookup {
	l := &PermissionLookup{scopes: map[TeamScope]*scope{}, rolePermissions: map[int64]map[string]bool{}}
	for id, data := range roles {
		set := make(map[string]bool, len(data.Permissions))
		for _, p := range data.Permissions {
			set[p] = true
		}
		l.rolePermissions[id] = set
	}
	for _, role := range a.Roles {
		data, ok := roles[role.ID]
		if !ok || !data.Exists {
			continue
		}
		s := scopeKey(role.Team)
		l.assigned = append(l.assigned, assigned{name: data.Name, scope: s})
		for _, key := range []TeamScope{s, {Kind: ScopeAny}} {
			sc := l.at(key)
			sc.roles[data.Name] = true
			sc.roleIDs[role.ID] = true
		}
	}
	for _, p := range a.Permissions {
		for _, key := range []TeamScope{scopeKey(p.Team), {Kind: ScopeAny}} {
			l.at(key).permissions[p.Name] = true
		}
	}
	return l
}

// grants reports whether granted includes permission. An exact name is a hash
// lookup; a wildcard in the requested name ("posts.*") is matched against the
// granted names.
func grants(granted map[string]bool, permission string) bool {
	if !containsStar(permission) {
		return granted[permission]
	}
	for name := range granted {
		if WildcardMatches(permission, name) {
			return true
		}
	}
	return false
}

func containsStar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '*' {
			return true
		}
	}
	return false
}

func (l *PermissionLookup) scope(s TeamScope) *scope {
	if s.Kind == ScopeUnknown {
		return nil
	}
	return l.scopes[s]
}

// RoleNames returns the names of the assigned roles, in assignment order,
// within the scope.
func (l *PermissionLookup) RoleNames(s TeamScope) []string {
	if s.Kind == ScopeUnknown {
		return nil
	}
	var names []string
	for _, a := range l.assigned {
		if s.Kind == ScopeAny || s == a.scope {
			names = append(names, a.name)
		}
	}
	return names
}

// HasRole reports whether a role with this name is assigned within the scope.
func (l *PermissionLookup) HasRole(name string, s TeamScope) bool {
	sc := l.scope(s)
	return sc != nil && sc.roles[name]
}

// HasPermission reports whether the permission is given directly or through a
// role within the scope.
func (l *PermissionLookup) HasPermission(name string, s TeamScope) bool {
	sc := l.scope(s)
	if sc == nil {
		return false
	}
	if grants(sc.permissions, name) {
		return true
	}
	for id := range sc.roleIDs {
		if grants(l.rolePermissions[id], name) {
			return true
		}
	}
	return false
}

// PermissionNames returns every permission name the subject has within the
// scope, direct and through roles, sorted.
func (l *PermissionLookup) PermissionNames(s TeamScope) []string {
	sc := l.scope(s)
	if sc == nil {
		return nil
	}
	set := map[string]bool{}
	for p := range sc.permissions {
		set[p] = true
	}
	for id := range sc.roleIDs {
		for p := range l.rolePermissions[id] {
			set[p] = true
		}
	}
	names := make([]string, 0, len(set))
	for p := range set {
		names = append(names, p)
	}
	sort.Strings(names)
	return names
}
