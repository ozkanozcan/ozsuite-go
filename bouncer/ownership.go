package bouncer

import (
	"strings"
	"sync"
)

// OwnerRule says whether an authority owns a model: either the model's
// attribute Attribute holds the owner's id, or Func decides.
type OwnerRule struct {
	Attribute string
	Func      func(model, authority Entity) bool
}

type ownership struct {
	mu     sync.RWMutex
	def    *OwnerRule
	byKind map[string]OwnerRule
}

func (o *ownership) set(kind string, r OwnerRule) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.byKind == nil {
		o.byKind = map[string]OwnerRule{}
	}
	o.byKind[kind] = r
}

func (o *ownership) setDefault(r OwnerRule) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.def = &r
}

func (o *ownership) isOwnedBy(authority, model Entity) bool {
	o.mu.RLock()
	rule, ok := o.byKind[model.Kind]
	if !ok && o.def != nil {
		rule, ok = *o.def, true
	}
	o.mu.RUnlock()
	if !ok {
		rule = OwnerRule{Attribute: defaultAttribute(authority.Kind)}
	}
	if rule.Func != nil {
		return rule.Func(model, authority)
	}
	v, present := model.Attrs[rule.Attribute]
	return authority.HasID && present && valueEqualsID(v, authority.ID)
}

// defaultAttribute is "users" -> "user_id".
func defaultAttribute(kind string) string {
	base := strings.ToLower(basename(kind))
	switch {
	case strings.HasSuffix(base, "ies"):
		base = strings.TrimSuffix(base, "ies") + "y"
	case strings.HasSuffix(base, "ss"):
	case strings.HasSuffix(base, "s"):
		base = strings.TrimSuffix(base, "s")
	}
	return base + "_id"
}
