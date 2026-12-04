package bouncer

import "strings"

// Ability is a stored ability: a name, optionally about a kind of model (or one
// record), optionally only for owned records.
type Ability struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Title      string         `json:"title"`
	EntityID   *int64         `json:"entity_id"`
	EntityType *string        `json:"entity_type"`
	OnlyOwned  bool           `json:"only_owned"`
	Options    map[string]any `json:"options"`
	Scope      *int64         `json:"scope"`
}

// Identifier is the lower-case "name[-type[-id]][-owned]" string; equal
// identifiers mean the same ability.
func (a Ability) Identifier() string {
	s := a.Name
	if a.EntityType != nil {
		s += "-" + *a.EntityType
	}
	if a.EntityID != nil {
		s += "-" + itoa(*a.EntityID)
	}
	if a.OnlyOwned {
		s += "-owned"
	}
	return strings.ToLower(s)
}

// Matches reports whether the ability answers a check of name against model
// (nil for none). owned says whether the authority owns the model.
//
// An ability named "*" covers every name, kind "*" every kind, an ability
// without an entity id every record of its kind, and an owned-only ability
// needs owned.
func (a Ability) Matches(name string, model *Entity, owned bool) bool {
	if a.OnlyOwned && !owned {
		return false
	}
	if model == nil {
		simple := a.EntityType == nil
		return (a.Name == name && simple) || (a.Name == "*" && (simple || *a.EntityType == Wildcard))
	}
	if !(a.Name == name || (name != "*" && a.Name == "*")) {
		return false
	}
	if a.EntityType == nil {
		return false
	}
	kind := *a.EntityType
	if model.IsWildcard() {
		return kind == Wildcard
	}
	if kind == Wildcard {
		return true
	}
	if kind != model.Kind {
		return false
	}
	return a.EntityID == nil || (model.HasID && model.ID == *a.EntityID)
}

// Role is a stored role.
type Role struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Title string `json:"title"`
	Scope *int64 `json:"scope"`
}

// Entity returns the role as an authority.
func (r Role) Entity() Entity { return RoleEntity(r.ID) }

// AbilityAttributes are the extra attributes of an ability created through the
// fluent API.
type AbilityAttributes struct {
	// Title overrides the generated title.
	Title string
	// OnlyOwned restricts the ability to records the authority owns.
	OnlyOwned bool
	// Options are free-form options (constraints live here).
	Options map[string]any
}

// NewAbility is an ability about to be created.
type NewAbility struct {
	Name       string
	Title      string
	EntityID   *int64
	EntityType *string
	OnlyOwned  bool
	Options    map[string]any
}

// AbilitySpec is the exact shape to look an ability up by.
type AbilitySpec struct {
	Name       string
	EntityType *string
	EntityID   *int64
	OnlyOwned  bool
}

// Holder is who holds a permission: everyone (Everyone true) or one entity.
type Holder struct {
	Everyone bool
	Entity   Entity
}

// IsRole reports whether the holder is a role.
func (h Holder) IsRole() bool { return !h.Everyone && h.Entity.Kind == RoleKind }

func itoa(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func strPtr(s string) *string { return &s }
func intPtr(n int64) *int64   { return &n }
