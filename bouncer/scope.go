package bouncer

import "strconv"

// Scope says which tenant Bouncer's rows belong to. New rows are stamped with
// it, and queries see rows of that scope plus rows with none. A Scope is a
// plain value held by a [Bouncer]; use [Bouncer.WithScope] to get a copy with
// another one, so one request's tenant never leaks into another's.
type Scope struct {
	id                 int64
	set                bool
	onlyRelations      bool
	noRoleAbilityScope bool
}

// ScopeTo returns a scope for a tenant id.
func ScopeTo(id int64) Scope { return Scope{id: id, set: true} }

// To returns a copy scoped to id.
func (s Scope) To(id int64) Scope { s.id, s.set = id, true; return s }

// Remove returns a copy without a tenant.
func (s Scope) Remove() Scope { s.id, s.set = 0, false; return s }

// OnlyRelations returns a copy that scopes only assignments and permissions,
// so roles and abilities are shared by all tenants.
func (s Scope) OnlyRelations(only bool) Scope { s.onlyRelations = only; return s }

// DontScopeRoleAbilities returns a copy that does not stamp the abilities given
// to roles.
func (s Scope) DontScopeRoleAbilities() Scope { s.noRoleAbilityScope = true; return s }

// Get returns the tenant id, if any.
func (s Scope) Get() (int64, bool) { return s.id, s.set }

// IsOnlyRelations reports whether only relationships are scoped.
func (s Scope) IsOnlyRelations() bool { return s.onlyRelations }

// AppendToCacheKey appends the tenant to a cache key.
func (s Scope) AppendToCacheKey(key string) string {
	if !s.set {
		return key
	}
	return key + "-" + strconv.FormatInt(s.id, 10)
}

// ModelScope is the scope stamped on a new abilities or roles row.
func (s Scope) ModelScope() *int64 {
	if s.onlyRelations || !s.set {
		return nil
	}
	return intPtr(s.id)
}

// AttachScope is the scope stamped on a new assignment or permission row.
func (s Scope) AttachScope(holderIsRole bool) *int64 {
	if s.noRoleAbilityScope && holderIsRole || !s.set {
		return nil
	}
	return intPtr(s.id)
}

// SeesModel reports whether an abilities or roles row with this scope is visible.
func (s Scope) SeesModel(row *int64) bool { return s.onlyRelations || s.SeesRelation(row) }

// SeesRelation reports whether an assignment or permission row is visible.
func (s Scope) SeesRelation(row *int64) bool {
	return row == nil || (s.set && *row == s.id)
}
