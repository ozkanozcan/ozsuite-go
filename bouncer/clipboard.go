package bouncer

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

const cacheTag = "silber-bouncer"

// Check is the outcome of a clipboard check.
type Check struct {
	// Allowed is true when an ability allows it; AbilityID is the first one found.
	Allowed   bool
	AbilityID int64
	// Forbidden is true when an ability explicitly forbids it.
	Forbidden bool
}

// RoleMode combines roles in a role check.
type RoleMode int

// Role check modes.
const (
	// AnyRole needs at least one of the roles.
	AnyRole RoleMode = iota
	// AllRoles needs all of them.
	AllRoles
	// NoRole needs none.
	NoRole
)

// Clipboard answers ability and role questions from a [Store], through the
// cache when one is set.
type Clipboard struct {
	store Store
	cache Cache
	own   *ownership
}

// IsCached reports whether the clipboard caches.
func (c *Clipboard) IsCached() bool { return c.cache != nil }

func (c *Clipboard) owned(authority Entity, model *Entity) bool {
	return model != nil && c.own.isOwnedBy(authority, *model)
}

// CheckGetID checks an ability: forbidden abilities first, then allowing ones.
func (c *Clipboard) CheckGetID(ctx context.Context, scope Scope, authority Entity, ability string, model *Entity) (Check, error) {
	owned := c.owned(authority, model)
	forbidden, err := c.Abilities(ctx, scope, authority, false)
	if err != nil {
		return Check{}, err
	}
	for _, a := range forbidden {
		if a.Matches(ability, model, owned) {
			return Check{Forbidden: true}, nil
		}
	}
	allowed, err := c.Abilities(ctx, scope, authority, true)
	if err != nil {
		return Check{}, err
	}
	for _, a := range allowed {
		if a.Matches(ability, model, owned) {
			return Check{Allowed: true, AbilityID: a.ID}, nil
		}
	}
	return Check{}, nil
}

// Check reports whether the authority has the ability.
func (c *Clipboard) Check(ctx context.Context, scope Scope, authority Entity, ability string, model *Entity) (bool, error) {
	r, err := c.CheckGetID(ctx, scope, authority, ability, model)
	return r.Allowed, err
}

// Abilities returns an authority's allowed or forbidden abilities.
func (c *Clipboard) Abilities(ctx context.Context, scope Scope, authority Entity, allowed bool) ([]Ability, error) {
	if c.cache == nil {
		return c.store.AbilitiesFor(ctx, scope, authority, allowed)
	}
	flag := "f"
	if allowed {
		flag = "a"
	}
	key, err := c.key(ctx, scope, authority, "abilities", flag)
	if err != nil {
		return nil, err
	}
	if text, ok, err := c.cache.Get(ctx, key); err != nil {
		return nil, err
	} else if ok {
		var out []Ability
		if json.Unmarshal([]byte(text), &out) == nil {
			return out, nil
		}
	}
	fresh, err := c.store.AbilitiesFor(ctx, scope, authority, allowed)
	if err != nil {
		return nil, err
	}
	return fresh, c.put(ctx, key, fresh)
}

// Roles returns an authority's roles.
func (c *Clipboard) Roles(ctx context.Context, scope Scope, authority Entity) ([]Role, error) {
	if c.cache == nil {
		return c.store.RolesOf(ctx, scope, authority)
	}
	key, err := c.key(ctx, scope, authority, "roles", "a")
	if err != nil {
		return nil, err
	}
	if text, ok, err := c.cache.Get(ctx, key); err != nil {
		return nil, err
	} else if ok {
		var out []Role
		if json.Unmarshal([]byte(text), &out) == nil {
			return out, nil
		}
	}
	fresh, err := c.store.RolesOf(ctx, scope, authority)
	if err != nil {
		return nil, err
	}
	return fresh, c.put(ctx, key, fresh)
}

// CheckRole checks the authority's roles. Each wanted role is a name (string),
// a key (int, int64) or a [Role].
func (c *Clipboard) CheckRole(ctx context.Context, scope Scope, authority Entity, wanted []any, mode RoleMode) (bool, error) {
	owned, err := c.Roles(ctx, scope, authority)
	if err != nil {
		return false, err
	}
	count := 0
	for _, w := range wanted {
		for _, r := range owned {
			if roleMatches(r, w) {
				count++
				break
			}
		}
	}
	switch mode {
	case NoRole:
		return count == 0, nil
	case AllRoles:
		return count == len(wanted), nil
	}
	return count > 0, nil
}

func roleMatches(r Role, w any) bool {
	switch x := w.(type) {
	case string:
		return r.Name == x
	case int:
		return r.ID == int64(x)
	case int64:
		return r.ID == x
	case Role:
		return r.ID == x.ID
	}
	return false
}

// Refresh forgets everything cached in the current scope.
func (c *Clipboard) Refresh(ctx context.Context, scope Scope) error {
	if c.cache == nil {
		return nil
	}
	key := genKey(scope)
	g, err := c.generation(ctx, key)
	if err != nil {
		return err
	}
	return c.cache.Put(ctx, key, strconv.FormatInt(g+1, 10))
}

// RefreshFor forgets what is cached for one authority.
func (c *Clipboard) RefreshFor(ctx context.Context, scope Scope, authority Entity) error {
	if c.cache == nil {
		return nil
	}
	for _, p := range [][2]string{{"abilities", "a"}, {"abilities", "f"}, {"roles", "a"}} {
		key, err := c.key(ctx, scope, authority, p[0], p[1])
		if err != nil {
			return err
		}
		if err := c.cache.Forget(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

func genKey(scope Scope) string { return scope.AppendToCacheKey(cacheTag) + "-generation" }

func (c *Clipboard) generation(ctx context.Context, key string) (int64, error) {
	text, ok, err := c.cache.Get(ctx, key)
	if err != nil || !ok {
		return 0, err
	}
	n, _ := strconv.ParseInt(text, 10, 64)
	return n, nil
}

func (c *Clipboard) key(ctx context.Context, scope Scope, a Entity, kind, flag string) (string, error) {
	g, err := c.generation(ctx, genKey(scope))
	if err != nil {
		return "", err
	}
	id := ""
	if a.HasID {
		id = strconv.FormatInt(a.ID, 10)
	}
	return fmt.Sprintf("%s-g%d-%s-%s-%s-%s", scope.AppendToCacheKey(cacheTag), g, kind, a.Kind, id, flag), nil
}

func (c *Clipboard) put(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.cache.Put(ctx, key, string(b))
}
