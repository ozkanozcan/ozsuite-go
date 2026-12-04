package bouncer

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// RoleKind is the kind of a role entity: roles hold abilities as authorities.
const RoleKind = "roles"

// Wildcard is the kind that stands for every model.
const Wildcard = "*"

// Entity is a model of your application as Bouncer sees it: a Kind (the PHP
// package's morph class, for example "users"), an optional id and the
// attributes that ownership rules and constraints read.
//
// An entity with an id is one record; one without (see [Class]) is a whole
// class of records; [Any] is the wildcard.
type Entity struct {
	// Kind says what the record is.
	Kind string
	// ID is the record's key. Meaningful only when HasID is true.
	ID int64
	// HasID is false for a whole class of records.
	HasID bool
	// Attrs are attribute values by name.
	Attrs map[string]any
}

// NewEntity returns one record.
func NewEntity(kind string, id int64) Entity { return Entity{Kind: kind, ID: id, HasID: true} }

// Class returns a whole class of records (no id).
func Class(kind string) Entity { return Entity{Kind: kind} }

// Any returns the wildcard entity: every model.
func Any() Entity { return Entity{Kind: Wildcard} }

// RoleEntity returns a role as an authority.
func RoleEntity(id int64) Entity { return NewEntity(RoleKind, id) }

// With returns a copy with one more attribute.
func (e Entity) With(name string, value any) Entity {
	attrs := make(map[string]any, len(e.Attrs)+1)
	for k, v := range e.Attrs {
		attrs[k] = v
	}
	attrs[name] = value
	e.Attrs = attrs
	return e
}

// IsWildcard reports whether the entity is [Any].
func (e Entity) IsWildcard() bool { return e.Kind == Wildcard }

// Entity makes Entity an [Authority].
func (e Entity) Entity() Entity { return e }

// Authority is implemented by your models so they can be passed anywhere an
// entity is expected.
type Authority interface {
	Entity() Entity
}

// ErrNoID is returned when a call needs a record but got a class.
var ErrNoID = errors.New("bouncer: the entity has no id")

func (e Entity) requireID() (int64, error) {
	if !e.HasID {
		return 0, fmt.Errorf("%w (kind %q)", ErrNoID, e.Kind)
	}
	return e.ID, nil
}

// valueEqualsID compares an attribute value with an id the way PHP compares a
// key with a column.
func valueEqualsID(v any, id int64) bool {
	switch x := v.(type) {
	case int:
		return int64(x) == id
	case int32:
		return int64(x) == id
	case int64:
		return x == id
	case uint:
		return int64(x) == id
	case uint64:
		return int64(x) == id
	case float64:
		return x == float64(id)
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return err == nil && n == id
	}
	return false
}
