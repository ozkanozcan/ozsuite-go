package bouncer

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
)

// Decision is the result of a gate callback.
type Decision int

// Decisions. Undecided passes the question on.
const (
	Undecided Decision = iota
	Allow
	Deny
)

// DefineFunc is an ability defined in code.
type DefineFunc func(authority Entity, args []Entity) bool

// BeforeFunc runs before the defined ability; a decision ends the check.
type BeforeFunc func(authority Entity, ability string, args []Entity) Decision

// AfterFunc runs after; its answer counts only while the result is Undecided.
type AfterFunc func(authority Entity, ability string, result Decision, args []Entity) Decision

type gateState struct {
	mu         sync.RWMutex
	defined    map[string]DefineFunc
	before     []BeforeFunc
	after      []AfterFunc
	slotBefore bool
}

type shared struct {
	store       Store
	own         ownership
	gate        gateState
	cacheMu     sync.RWMutex
	cache       Cache
	autoRefresh atomic.Bool
}

// Everyone stands for every authority, including guests, as a subject.
var Everyone = everyone{}

type everyone struct{}

// Bouncer is the entry point of the fluent API. It is cheap to copy: copies
// share the store, cache, gate and ownership rules, and each has its own scope.
type Bouncer struct {
	s     *shared
	scope Scope
}

// New returns a bouncer over a store, without a cache.
func New(store Store) *Bouncer {
	s := &shared{store: store}
	s.autoRefresh.Store(true)
	return &Bouncer{s: s}
}

// WithCache sets the cache and returns the bouncer.
func (b *Bouncer) WithCache(c Cache) *Bouncer { b.SetCache(c); return b }

// SetCache sets or, with nil, removes the cache.
func (b *Bouncer) SetCache(c Cache) {
	b.s.cacheMu.Lock()
	b.s.cache = c
	b.s.cacheMu.Unlock()
}

// UsesCache reports whether the clipboard caches.
func (b *Bouncer) UsesCache() bool {
	b.s.cacheMu.RLock()
	defer b.s.cacheMu.RUnlock()
	return b.s.cache != nil
}

// SetAutoRefresh says whether changes made through the API refresh the cache by
// themselves (default true).
func (b *Bouncer) SetAutoRefresh(on bool) { b.s.autoRefresh.Store(on) }

// RunBeforePolicies runs the clipboard check before defined abilities (true)
// or after them (false, default).
func (b *Bouncer) RunBeforePolicies(before bool) {
	b.s.gate.mu.Lock()
	b.s.gate.slotBefore = before
	b.s.gate.mu.Unlock()
}

// OwnedVia sets how ownership of a model kind is decided.
func (b *Bouncer) OwnedVia(kind string, rule OwnerRule) { b.s.own.set(kind, rule) }

// OwnedViaDefault sets the rule for every kind without its own.
func (b *Bouncer) OwnedViaDefault(rule OwnerRule) { b.s.own.setDefault(rule) }

// Scope returns the current scope.
func (b *Bouncer) Scope() Scope { return b.scope }

// WithScope returns a copy with another scope.
func (b *Bouncer) WithScope(s Scope) *Bouncer { return &Bouncer{s: b.s, scope: s} }

// ScopedTo returns a copy scoped to a tenant id.
func (b *Bouncer) ScopedTo(id int64) *Bouncer { return b.WithScope(b.scope.To(id)) }

// Store returns the store.
func (b *Bouncer) Store() Store { return b.s.store }

// Clipboard returns the clipboard with the current cache setting.
func (b *Bouncer) Clipboard() *Clipboard {
	b.s.cacheMu.RLock()
	defer b.s.cacheMu.RUnlock()
	return &Clipboard{store: b.s.store, cache: b.s.cache, own: &b.s.own}
}

// Refresh forgets everything cached in the current scope.
func (b *Bouncer) Refresh(ctx context.Context) error { return b.Clipboard().Refresh(ctx, b.scope) }

// RefreshFor forgets what is cached for one authority.
func (b *Bouncer) RefreshFor(ctx context.Context, a Authority) error {
	return b.Clipboard().RefreshFor(ctx, b.scope, a.Entity())
}

func (b *Bouncer) changed(ctx context.Context) error {
	if b.s.autoRefresh.Load() {
		return b.Clipboard().Refresh(ctx, b.scope)
	}
	return nil
}

// Define defines an ability in code, for the gate.
func (b *Bouncer) Define(ability string, fn DefineFunc) {
	b.s.gate.mu.Lock()
	defer b.s.gate.mu.Unlock()
	if b.s.gate.defined == nil {
		b.s.gate.defined = map[string]DefineFunc{}
	}
	b.s.gate.defined[ability] = fn
}

// Before registers a gate callback that runs before the defined ability.
func (b *Bouncer) Before(fn BeforeFunc) {
	b.s.gate.mu.Lock()
	b.s.gate.before = append(b.s.gate.before, fn)
	b.s.gate.mu.Unlock()
}

// After registers a gate callback that runs after.
func (b *Bouncer) After(fn AfterFunc) {
	b.s.gate.mu.Lock()
	b.s.gate.after = append(b.s.gate.after, fn)
	b.s.gate.mu.Unlock()
}

func (b *Bouncer) inspect(ctx context.Context, authority Entity, ability string, args []Entity) (Decision, error) {
	g := &b.s.gate
	g.mu.RLock()
	slotBefore := g.slotBefore
	before := append([]BeforeFunc(nil), g.before...)
	after := append([]AfterFunc(nil), g.after...)
	defined := g.defined[ability]
	g.mu.RUnlock()

	atClipboard := len(args) <= 2
	var model *Entity
	if len(args) > 0 {
		model = &args[0]
	}
	decide := func() (Decision, error) {
		r, err := b.Clipboard().CheckGetID(ctx, b.scope, authority, ability, model)
		switch {
		case err != nil:
			return Undecided, err
		case r.Allowed:
			return Allow, nil
		case r.Forbidden:
			return Deny, nil
		}
		return Undecided, nil
	}
	result := Undecided
	var err error
	if slotBefore && atClipboard {
		if result, err = decide(); err != nil {
			return Undecided, err
		}
	}
	for i := 0; result == Undecided && i < len(before); i++ {
		result = before[i](authority, ability, args)
	}
	if result == Undecided && defined != nil {
		result = Deny
		if defined(authority, args) {
			result = Allow
		}
	}
	if result == Undecided && !slotBefore && atClipboard {
		if result, err = decide(); err != nil {
			return Undecided, err
		}
	}
	for _, fn := range after {
		if answer := fn(authority, ability, result, args); result == Undecided {
			result = answer
		}
	}
	return result, nil
}

// Can checks an ability through the gate: before callbacks, the defined
// ability, after callbacks, and the clipboard in its slot. args are the models
// the ability is about; the clipboard looks at the first, and only when there
// are at most two.
func (b *Bouncer) Can(ctx context.Context, authority Authority, ability string, args ...Entity) (bool, error) {
	d, err := b.inspect(ctx, authority.Entity(), ability, args)
	return d == Allow, err
}

// CanAny reports whether the authority has at least one of the abilities.
func (b *Bouncer) CanAny(ctx context.Context, authority Authority, abilities []string, args ...Entity) (bool, error) {
	for _, a := range abilities {
		ok, err := b.Can(ctx, authority, a, args...)
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

// Cannot is the opposite of Can.
func (b *Bouncer) Cannot(ctx context.Context, authority Authority, ability string, args ...Entity) (bool, error) {
	ok, err := b.Can(ctx, authority, ability, args...)
	return !ok, err
}

// Authorize returns [ErrUnauthorized] unless Can passes.
func (b *Bouncer) Authorize(ctx context.Context, authority Authority, ability string, args ...Entity) error {
	ok, err := b.Can(ctx, authority, ability, args...)
	if err != nil {
		return err
	}
	if !ok {
		return ErrUnauthorized
	}
	return nil
}

// Check asks the clipboard directly, skipping the gate.
func (b *Bouncer) Check(ctx context.Context, authority Authority, ability string, model *Entity) (bool, error) {
	return b.Clipboard().Check(ctx, b.scope, authority.Entity(), ability, model)
}

// AbilitiesOf returns the abilities an authority has.
func (b *Bouncer) AbilitiesOf(ctx context.Context, a Authority) ([]Ability, error) {
	return b.Clipboard().Abilities(ctx, b.scope, a.Entity(), true)
}

// ForbiddenAbilitiesOf returns the abilities forbidden for an authority.
func (b *Bouncer) ForbiddenAbilitiesOf(ctx context.Context, a Authority) ([]Ability, error) {
	return b.Clipboard().Abilities(ctx, b.scope, a.Entity(), false)
}

// RolesOf returns the names of an authority's roles.
func (b *Bouncer) RolesOf(ctx context.Context, a Authority) ([]string, error) {
	roles, err := b.Clipboard().Roles(ctx, b.scope, a.Entity())
	names := make([]string, 0, len(roles))
	for _, r := range roles {
		names = append(names, r.Name)
	}
	return names, err
}

// Is returns the role checks of an authority: b.Is(u).A(ctx, "admin").
func (b *Bouncer) Is(a Authority) RoleChecks { return RoleChecks{b: b, authority: a.Entity()} }

// RoleChecks checks one authority's roles.
type RoleChecks struct {
	b         *Bouncer
	authority Entity
}

func (c RoleChecks) check(ctx context.Context, roles []any, mode RoleMode) (bool, error) {
	return c.b.Clipboard().CheckRole(ctx, c.b.scope, c.authority, roles, mode)
}

// A reports whether the authority has at least one of the roles.
func (c RoleChecks) A(ctx context.Context, roles ...any) (bool, error) {
	return c.check(ctx, roles, AnyRole)
}

// NotA reports whether the authority has none of the roles.
func (c RoleChecks) NotA(ctx context.Context, roles ...any) (bool, error) {
	return c.check(ctx, roles, NoRole)
}

// All reports whether the authority has all of the roles.
func (c RoleChecks) All(ctx context.Context, roles ...any) (bool, error) {
	return c.check(ctx, roles, AllRoles)
}

// ----------------------------------------------------------------- models

// CreateRole creates a role, or returns the existing one with the name. An
// empty title is generated from the name.
func (b *Bouncer) CreateRole(ctx context.Context, name, title string) (Role, error) {
	if found, err := b.FindRole(ctx, name); err != nil || found != nil {
		if found != nil {
			return *found, nil
		}
		return Role{}, err
	}
	if title == "" {
		title = RoleTitle(name)
	}
	r, err := b.s.store.InsertRole(ctx, b.scope, name, title)
	if err != nil {
		return Role{}, err
	}
	return r, b.changed(ctx)
}

// FindRole returns the role with the name, or nil.
func (b *Bouncer) FindRole(ctx context.Context, name string) (*Role, error) {
	roles, err := b.s.store.FindRoles(ctx, b.scope, []string{name}, nil)
	if err != nil || len(roles) == 0 {
		return nil, err
	}
	return &roles[0], nil
}

// Roles returns every role.
func (b *Bouncer) Roles(ctx context.Context) ([]Role, error) { return b.s.store.AllRoles(ctx, b.scope) }

// DeleteRole deletes a role with its assignments and permissions.
func (b *Bouncer) DeleteRole(ctx context.Context, r Role) error {
	if err := b.s.store.DeleteRole(ctx, r.ID); err != nil {
		return err
	}
	return b.changed(ctx)
}

// Abilities returns every ability.
func (b *Bouncer) Abilities(ctx context.Context) ([]Ability, error) {
	return b.s.store.AllAbilities(ctx, b.scope)
}

// CreateAbility creates an ability, or returns the existing one of the same
// shape. target is nil for a simple ability, a class, one record, or [Any].
func (b *Bouncer) CreateAbility(ctx context.Context, name string, target *Entity, attrs AbilityAttributes) (Ability, error) {
	var kind *string
	var id *int64
	if target != nil {
		kind = strPtr(target.Kind)
		if target.HasID {
			id = intPtr(target.ID)
		}
	}
	spec := AbilitySpec{Name: name, EntityType: kind, EntityID: id, OnlyOwned: attrs.OnlyOwned}
	if found, err := b.s.store.FindAbility(ctx, b.scope, spec); err != nil {
		return Ability{}, err
	} else if found != nil {
		return *found, nil
	}
	n := NewAbility{Name: name, Title: attrs.Title, EntityID: id, EntityType: kind, OnlyOwned: attrs.OnlyOwned, Options: attrs.Options}
	if n.Title == "" {
		n.Title = AbilityTitle(Ability{Name: name, EntityID: id, EntityType: kind, OnlyOwned: attrs.OnlyOwned})
	}
	a, err := b.s.store.InsertAbility(ctx, b.scope, n)
	if err != nil {
		return Ability{}, err
	}
	return a, b.changed(ctx)
}

// SaveAbility persists a changed ability.
func (b *Bouncer) SaveAbility(ctx context.Context, a Ability) error {
	if err := b.s.store.UpdateAbility(ctx, a); err != nil {
		return err
	}
	return b.changed(ctx)
}

// DeleteAbilities deletes abilities and every permission that refers to them.
func (b *Bouncer) DeleteAbilities(ctx context.Context, abilities ...Ability) (int64, error) {
	ids := make([]int64, 0, len(abilities))
	for _, a := range abilities {
		ids = append(ids, a.ID)
	}
	n, err := b.s.store.DeleteAbilities(ctx, ids)
	if err != nil {
		return n, err
	}
	return n, b.changed(ctx)
}

// ForgetAuthority removes every role and permission of a deleted authority.
func (b *Bouncer) ForgetAuthority(ctx context.Context, a Authority) error {
	if err := b.s.store.PurgeAuthority(ctx, a.Entity()); err != nil {
		return err
	}
	return b.changed(ctx)
}

// WhereIs returns the ids of the authorities of a kind that have at least one
// of the roles.
func (b *Bouncer) WhereIs(ctx context.Context, kind string, roles ...any) ([]int64, error) {
	ids, err := b.roleIDs(ctx, roles, false)
	if err != nil {
		return nil, err
	}
	return b.s.store.AuthoritiesWithRoles(ctx, b.scope, kind, ids)
}

// WhereIsAll returns the ids of the authorities of a kind that have all of the roles.
func (b *Bouncer) WhereIsAll(ctx context.Context, kind string, roles ...any) ([]int64, error) {
	ids, err := b.roleIDs(ctx, roles, false)
	if err != nil || len(ids) < len(roles) {
		return nil, err
	}
	found, err := b.s.store.FindRoles(ctx, b.scope, nil, ids)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(found))
	for _, r := range found {
		names = append(names, r.Name)
	}
	counts, err := b.s.store.CountRolesByAuthority(ctx, b.scope, kind, names)
	if err != nil {
		return nil, err
	}
	var out []int64
	for id, n := range counts {
		if n == len(names) {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// EntityLookup tells which records of a kind still exist.
type EntityLookup interface {
	Existing(ctx context.Context, kind string, ids []int64) (map[int64]bool, error)
}

// RecordKey identifies one record by kind and id.
type RecordKey struct {
	Kind string
	ID   int64
}

// StaticLookup is an [EntityLookup] over a fixed set of records.
type StaticLookup map[RecordKey]bool

// Existing implements [EntityLookup].
func (l StaticLookup) Existing(_ context.Context, kind string, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, id := range ids {
		if l[RecordKey{kind, id}] {
			out[id] = true
		}
	}
	return out, nil
}

// CleanOptions picks the clean-ups; with both false, both run.
type CleanOptions struct{ Unassigned, Orphaned bool }

// CleanReport says what [Bouncer.Clean] deleted.
type CleanReport struct{ Unassigned, Orphaned int64 }

// Clean deletes abilities that are no longer in use (bouncer:clean).
func (b *Bouncer) Clean(ctx context.Context, opts CleanOptions, lookup EntityLookup) (CleanReport, error) {
	both := !opts.Unassigned && !opts.Orphaned
	var rep CleanReport
	if opts.Unassigned || both {
		ids, err := b.s.store.UnassignedAbilityIDs(ctx)
		if err != nil {
			return rep, err
		}
		if rep.Unassigned, err = b.s.store.DeleteAbilities(ctx, ids); err != nil {
			return rep, err
		}
	}
	if opts.Orphaned || both {
		targets, err := b.s.store.EntityTargets(ctx)
		if err != nil {
			return rep, err
		}
		byKind := map[string][]int64{}
		for _, t := range targets {
			byKind[t.Kind] = append(byKind[t.Kind], t.ID)
		}
		existing := map[RecordKey]bool{}
		for kind, ids := range byKind {
			found, err := lookup.Existing(ctx, kind, ids)
			if err != nil {
				return rep, err
			}
			for id := range found {
				existing[RecordKey{kind, id}] = true
			}
		}
		var orphaned []int64
		for _, t := range targets {
			if !existing[RecordKey{t.Kind, t.ID}] {
				orphaned = append(orphaned, t.AbilityID)
			}
		}
		if rep.Orphaned, err = b.s.store.DeleteAbilities(ctx, orphaned); err != nil {
			return rep, err
		}
	}
	return rep, b.changed(ctx)
}
