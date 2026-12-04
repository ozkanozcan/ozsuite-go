package bouncer

import (
	"context"
	"fmt"
)

// subject resolves the `any` a caller passes as who: a string is a role name,
// [Everyone], an [Entity], or anything implementing [Authority].
type subject struct {
	everyone bool
	roleName string
	entity   Entity
	isEntity bool
}

func toSubject(v any) subject {
	switch x := v.(type) {
	case everyone:
		return subject{everyone: true}
	case string:
		return subject{roleName: x}
	case Authority:
		return subject{entity: x.Entity(), isEntity: true}
	}
	return subject{}
}

func (b *Bouncer) holder(ctx context.Context, s subject, create bool) (Holder, error) {
	switch {
	case s.everyone:
		return Holder{Everyone: true}, nil
	case s.isEntity:
		if _, err := s.entity.requireID(); err != nil {
			return Holder{}, err
		}
		return Holder{Entity: s.entity}, nil
	case s.roleName != "":
		role, err := b.FindRole(ctx, s.roleName)
		if err != nil {
			return Holder{}, err
		}
		if role == nil {
			if !create {
				return Holder{}, fmt.Errorf("%w: %s", ErrRoleNotFound, s.roleName)
			}
			r, err := b.CreateRole(ctx, s.roleName, "")
			if err != nil {
				return Holder{}, err
			}
			role = &r
		}
		return Holder{Entity: role.Entity()}, nil
	}
	return Holder{}, invalid("a subject must be a role name, an Entity, an Authority or bouncer.Everyone")
}

// roleIDs resolves role references (names, keys, Roles) to keys; names are
// created when create is set.
func (b *Bouncer) roleIDs(ctx context.Context, roles []any, create bool) ([]int64, error) {
	var ids, keys []int64
	var names []string
	for _, r := range roles {
		switch x := r.(type) {
		case string:
			names = append(names, x)
		case int:
			keys = append(keys, int64(x))
		case int64:
			keys = append(keys, x)
		case Role:
			ids = append(ids, x.ID)
		default:
			return nil, invalid("a role must be a name, a key or a Role, got %T", r)
		}
	}
	if len(names) > 0 || len(keys) > 0 {
		found, err := b.s.store.FindRoles(ctx, b.scope, names, keys)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			var hit *Role
			for i := range found {
				if found[i].Name == name {
					hit = &found[i]
				}
			}
			switch {
			case hit != nil:
				ids = append(ids, hit.ID)
			case create:
				r, err := b.s.store.InsertRole(ctx, b.scope, name, RoleTitle(name))
				if err != nil {
					return nil, err
				}
				ids = append(ids, r.ID)
			}
		}
		for _, r := range found {
			if containsInt(keys, r.ID) {
				ids = append(ids, r.ID)
			}
		}
	}
	return dedupe(ids), nil
}

func dedupe(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := ids[:0:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// abilityIDs resolves abilities (names, keys, Abilities) with optional
// targets to keys, creating what is missing when create is set.
func (b *Bouncer) abilityIDs(ctx context.Context, abilities []any, targets []Entity, attrs AbilityAttributes, create bool) ([]int64, error) {
	var ids []int64
	var names []string
	for _, a := range abilities {
		switch x := a.(type) {
		case string:
			names = append(names, x)
		case int:
			ids = append(ids, int64(x))
		case int64:
			ids = append(ids, x)
		case Ability:
			ids = append(ids, x.ID)
		default:
			return nil, invalid("an ability must be a name, a key or an Ability, got %T", a)
		}
	}
	if targets != nil {
		for _, name := range names {
			for _, t := range targets {
				id, ok, err := b.modelAbilityID(ctx, name, t, attrs, create)
				if err != nil {
					return nil, err
				}
				if ok {
					ids = append(ids, id)
				}
			}
		}
		return dedupe(ids), nil
	}
	var unique []string
	for _, n := range names {
		if !containsStr(unique, n) {
			unique = append(unique, n)
		}
	}
	if len(unique) > 0 {
		existing, err := b.s.store.FindSimpleAbilities(ctx, b.scope, unique)
		if err != nil {
			return nil, err
		}
		have := map[string]bool{}
		for _, a := range existing {
			ids = append(ids, a.ID)
			have[a.Name] = true
		}
		if create {
			for _, n := range unique {
				if !have[n] {
					a, err := b.CreateAbility(ctx, n, nil, attrs)
					if err != nil {
						return nil, err
					}
					ids = append(ids, a.ID)
				}
			}
		}
	}
	return dedupe(ids), nil
}

func (b *Bouncer) modelAbilityID(ctx context.Context, name string, t Entity, attrs AbilityAttributes, create bool) (int64, bool, error) {
	spec := AbilitySpec{Name: name, EntityType: strPtr(t.Kind), OnlyOwned: attrs.OnlyOwned}
	if t.HasID {
		spec.EntityID = intPtr(t.ID)
	}
	if found, err := b.s.store.FindAbility(ctx, b.scope, spec); err != nil {
		return 0, false, err
	} else if found != nil {
		return found.ID, true, nil
	}
	if !create {
		return 0, false, nil
	}
	a, err := b.CreateAbility(ctx, name, &t, attrs)
	return a.ID, err == nil, err
}

type mode int

const (
	modeGive mode = iota
	modeForbid
	modeRemove
	modeUnforbid
)

// Conductor gives, forbids, removes or unforbids abilities. Start one with
// [Bouncer.Allow], [Bouncer.Forbid], [Bouncer.Disallow] or [Bouncer.Unforbid]
// and finish the chain with one of its methods.
type Conductor struct {
	b    *Bouncer
	who  subject
	mode mode
}

// Allow gives abilities. who is a role name, an [Entity] or [Authority], or [Everyone].
func (b *Bouncer) Allow(who any) *Conductor { return &Conductor{b, toSubject(who), modeGive} }

// Disallow removes abilities.
func (b *Bouncer) Disallow(who any) *Conductor { return &Conductor{b, toSubject(who), modeRemove} }

// Forbid forbids abilities; a forbidden ability cannot be allowed by anything else.
func (b *Bouncer) Forbid(who any) *Conductor { return &Conductor{b, toSubject(who), modeForbid} }

// Unforbid lifts a forbid.
func (b *Bouncer) Unforbid(who any) *Conductor { return &Conductor{b, toSubject(who), modeUnforbid} }

// To applies simple abilities: names, keys or [Ability] values.
func (c *Conductor) To(ctx context.Context, abilities ...any) error {
	return c.run(ctx, abilities, nil, AbilityAttributes{})
}

// ToWith applies simple abilities with extra attributes.
func (c *Conductor) ToWith(ctx context.Context, abilities []any, attrs AbilityAttributes) error {
	return c.run(ctx, abilities, nil, attrs)
}

// ToOn applies abilities on models: every ability on every target. Use [Class]
// for all records of a kind, [NewEntity] for one record, [Any] for everything.
func (c *Conductor) ToOn(ctx context.Context, abilities []any, targets ...Entity) error {
	return c.run(ctx, abilities, nonNil(targets), AbilityAttributes{})
}

// ToOnWith is [Conductor.ToOn] with extra attributes.
func (c *Conductor) ToOnWith(ctx context.Context, abilities []any, targets []Entity, attrs AbilityAttributes) error {
	return c.run(ctx, abilities, nonNil(targets), attrs)
}

// Everything applies every ability on everything.
func (c *Conductor) Everything(ctx context.Context) error {
	return c.run(ctx, []any{"*"}, []Entity{Any()}, AbilityAttributes{})
}

// ToManage applies every ability on these models.
func (c *Conductor) ToManage(ctx context.Context, models ...Entity) error {
	return c.run(ctx, []any{"*"}, nonNil(models), AbilityAttributes{})
}

// ToOwn starts an ownership chain: only records the authority owns.
func (c *Conductor) ToOwn(model Entity) *Owning { return &Owning{c: c, model: model} }

// ToOwnEverything applies every ability on everything the authority owns.
func (c *Conductor) ToOwnEverything(ctx context.Context) error { return c.ToOwn(Any()).All(ctx) }

func nonNil(t []Entity) []Entity {
	if t == nil {
		return []Entity{}
	}
	return t
}

func (c *Conductor) run(ctx context.Context, abilities []any, targets []Entity, attrs AbilityAttributes) error {
	create := c.mode == modeGive || c.mode == modeForbid
	ids, err := c.b.abilityIDs(ctx, abilities, targets, attrs, create)
	if err != nil {
		return err
	}
	store, scope := c.b.s.store, c.b.scope
	if create {
		forbidding := c.mode == modeForbid
		h, err := c.b.holder(ctx, c.who, true)
		if err != nil {
			return err
		}
		existing, err := store.PermissionAbilityIDs(ctx, scope, h, ids, forbidding)
		if err != nil {
			return err
		}
		var missing []int64
		for _, id := range ids {
			if !containsInt(existing, id) {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			if err := store.AttachPermissions(ctx, scope, h, missing, forbidding); err != nil {
				return err
			}
		}
	} else {
		if len(ids) == 0 {
			return nil
		}
		h, err := c.b.holder(ctx, c.who, false)
		if err != nil {
			return err
		}
		forbidden := c.mode == modeUnforbid
		if _, err := store.DetachPermissions(ctx, scope, h, ids, &forbidden); err != nil {
			return err
		}
	}
	return c.b.changed(ctx)
}

// Owning is a ToOwn chain waiting for its abilities.
type Owning struct {
	c     *Conductor
	model Entity
	attrs AbilityAttributes
}

// With sets extra attributes (a title, options) for the abilities.
func (o *Owning) With(attrs AbilityAttributes) *Owning { o.attrs = attrs; return o }

// To applies these abilities on owned records.
func (o *Owning) To(ctx context.Context, abilities ...any) error {
	attrs := o.attrs
	attrs.OnlyOwned = true
	return o.c.run(ctx, abilities, []Entity{o.model}, attrs)
}

// All applies every ability on owned records.
func (o *Owning) All(ctx context.Context) error { return o.To(ctx, "*") }

// AssignsRoles assigns roles: b.Assign("admin").To(ctx, user).
type AssignsRoles struct {
	b     *Bouncer
	roles []any
}

// Assign starts a role assignment. Roles are names (created when missing),
// keys or [Role] values.
func (b *Bouncer) Assign(roles ...any) *AssignsRoles { return &AssignsRoles{b, roles} }

// To assigns the roles to authorities.
func (a *AssignsRoles) To(ctx context.Context, authorities ...Authority) error {
	ids, err := a.b.roleIDs(ctx, a.roles, true)
	if err != nil {
		return err
	}
	if err := a.b.s.store.AttachRoles(ctx, a.b.scope, ids, entities(authorities)); err != nil {
		return err
	}
	return a.b.changed(ctx)
}

func entities(as []Authority) []Entity {
	out := make([]Entity, 0, len(as))
	for _, a := range as {
		out = append(out, a.Entity())
	}
	return out
}

// RemovesRoles retracts roles: b.Retract("admin").From(ctx, user).
type RemovesRoles struct {
	b     *Bouncer
	roles []any
}

// Retract starts a role removal.
func (b *Bouncer) Retract(roles ...any) *RemovesRoles { return &RemovesRoles{b, roles} }

// From retracts the roles from authorities. Roles that do not exist are ignored.
func (r *RemovesRoles) From(ctx context.Context, authorities ...Authority) error {
	ids, err := r.b.roleIDs(ctx, r.roles, false)
	if err != nil || len(ids) == 0 {
		return err
	}
	if _, err := r.b.s.store.DetachRoles(ctx, r.b.scope, ids, entities(authorities)); err != nil {
		return err
	}
	return r.b.changed(ctx)
}

// Syncs makes an authority's roles or abilities exactly what you list.
type Syncs struct {
	b   *Bouncer
	who subject
}

// Sync starts a sync for a role name, an entity or an authority.
func (b *Bouncer) Sync(who any) *Syncs { return &Syncs{b, toSubject(who)} }

// Roles syncs the roles. Names without a role are skipped, not created.
func (s *Syncs) Roles(ctx context.Context, roles ...any) error {
	if !s.who.isEntity {
		return invalid("roles can only be synced for an entity")
	}
	store, scope := s.b.s.store, s.b.scope
	wanted, err := s.b.roleIDs(ctx, roles, false)
	if err != nil {
		return err
	}
	current, err := store.RolesOf(ctx, scope, s.who.entity)
	if err != nil {
		return err
	}
	var stale, missing []int64
	have := map[int64]bool{}
	for _, r := range current {
		have[r.ID] = true
		if !containsInt(wanted, r.ID) {
			stale = append(stale, r.ID)
		}
	}
	for _, id := range wanted {
		if !have[id] {
			missing = append(missing, id)
		}
	}
	if len(stale) > 0 {
		if _, err := store.DetachRoles(ctx, scope, stale, []Entity{s.who.entity}); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		if err := store.AttachRoles(ctx, scope, missing, []Entity{s.who.entity}); err != nil {
			return err
		}
	}
	return s.b.changed(ctx)
}

// Abilities syncs the allowed abilities.
func (s *Syncs) Abilities(ctx context.Context, abilities ...any) error {
	return s.abilities(ctx, abilities, nil, false)
}

// AbilitiesOn syncs the allowed abilities on models.
func (s *Syncs) AbilitiesOn(ctx context.Context, abilities []any, targets ...Entity) error {
	return s.abilities(ctx, abilities, nonNil(targets), false)
}

// ForbiddenAbilities syncs the forbidden abilities.
func (s *Syncs) ForbiddenAbilities(ctx context.Context, abilities ...any) error {
	return s.abilities(ctx, abilities, nil, true)
}

func (s *Syncs) abilities(ctx context.Context, abilities []any, targets []Entity, forbidden bool) error {
	store, scope := s.b.s.store, s.b.scope
	ids, err := s.b.abilityIDs(ctx, abilities, targets, AbilityAttributes{}, true)
	if err != nil {
		return err
	}
	h, err := s.b.holder(ctx, s.who, true)
	if err != nil {
		return err
	}
	current, err := store.HolderAbilityIDs(ctx, scope, h, forbidden)
	if err != nil {
		return err
	}
	var stale, missing []int64
	for _, id := range current {
		if !containsInt(ids, id) {
			stale = append(stale, id)
		}
	}
	for _, id := range ids {
		if !containsInt(current, id) {
			missing = append(missing, id)
		}
	}
	if len(stale) > 0 {
		if _, err := store.DetachPermissions(ctx, scope, h, stale, &forbidden); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		if err := store.AttachPermissions(ctx, scope, h, missing, forbidden); err != nil {
			return err
		}
	}
	return s.b.changed(ctx)
}
