package bouncer

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// ErrInvalidConstraint wraps every constraint error.
var ErrInvalidConstraint = errors.New("bouncer: invalid constraint")

const (
	groupClass  = `Silber\Bouncer\Constraints\Group`
	valueClass  = `Silber\Bouncer\Constraints\ValueConstraint`
	columnClass = `Silber\Bouncer\Constraints\ColumnConstraint`
)

// Logical is how a constraint joins the result before it: "and" or "or".
type Logical string

// Logical operators.
const (
	And Logical = "and"
	Or  Logical = "or"
)

var operators = map[string]bool{"=": true, "==": true, "!=": true, "<": true, ">": true, "<=": true, ">=": true}

// ParseOperator validates a comparison operator.
func ParseOperator(op string) (string, error) {
	if !operators[op] {
		return "", fmt.Errorf("%w: %s is not a valid operator", ErrInvalidConstraint, op)
	}
	return op, nil
}

// Constraint is one condition on the target's attributes, a comparison with an
// authority attribute, or a nested group. The stored form matches the PHP
// package's, so a shared database reads the same constraints. As in the
// original, the clipboard does not evaluate constraints: call [Constraint.Check].
type Constraint struct {
	kind     string // value, column or group
	column   string // value: column; column: a
	operator string
	value    any    // value constraint
	other    string // column: b
	logical  Logical
	children []Constraint
}

// Where is `column op value`, joined with and.
func Where(column, op string, value any) (Constraint, error) {
	if _, err := ParseOperator(op); err != nil {
		return Constraint{}, err
	}
	return Constraint{kind: "value", column: column, operator: op, value: value, logical: And}, nil
}

// WhereColumn compares a target attribute with an authority attribute.
func WhereColumn(a, op, b string) (Constraint, error) {
	if _, err := ParseOperator(op); err != nil {
		return Constraint{}, err
	}
	return Constraint{kind: "column", column: a, operator: op, other: b, logical: And}, nil
}

// Group joins constraints, each by its own logical operator.
func Group(children ...Constraint) Constraint {
	return Constraint{kind: "group", logical: And, children: children}
}

// Or returns a copy joined with or.
func (c Constraint) Or() Constraint { c.logical = Or; return c }

// Logical returns the logical operator.
func (c Constraint) Logical() Logical { return c.logical }

// Children returns a group's constraints.
func (c Constraint) Children() []Constraint { return c.children }

// Check reports whether target passes. A column constraint without an
// authority fails; an empty group passes.
func (c Constraint) Check(target Entity, authority *Entity) bool {
	switch c.kind {
	case "value":
		return compare(c.operator, target.Attrs[c.column], c.value)
	case "column":
		if authority == nil {
			return false
		}
		return compare(c.operator, target.Attrs[c.column], authority.Attrs[c.other])
	}
	if len(c.children) == 0 {
		return true
	}
	var result bool
	for i, child := range c.children {
		passes := child.Check(target, authority)
		switch {
		case i == 0:
			result = passes
		case child.logical == Or:
			result = result || passes
		default:
			result = result && passes
		}
	}
	return result
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != "" && x != "0"
	}
	f, ok := toFloat(v)
	return ok && f != 0
}

// cmp loosely compares like PHP: -1, 0, 1, or 2 when incomparable.
func cmp(a, b any) int {
	_, aBool := a.(bool)
	_, bBool := b.(bool)
	if a == nil || b == nil || aBool || bBool {
		if a == nil && b == nil {
			return 0
		}
		if s, ok := a.(string); ok && b == nil && s != "" {
			return -1
		}
		if s, ok := b.(string); ok && a == nil && s != "" {
			return -1
		}
		x, y := truthy(a), truthy(b)
		switch {
		case x == y:
			return 0
		case !x:
			return -1
		}
		return 1
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		af, e1 := strconv.ParseFloat(strings.TrimSpace(as), 64)
		bf, e2 := strconv.ParseFloat(strings.TrimSpace(bs), 64)
		if e1 == nil && e2 == nil {
			return cmpFloat(af, bf)
		}
		return strings.Compare(as, bs)
	}
	af, ok1 := toFloat(a)
	bf, ok2 := toFloat(b)
	if ok1 && ok2 {
		return cmpFloat(af, bf)
	}
	if reflect.DeepEqual(a, b) {
		return 0
	}
	return 2
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func compare(op string, a, b any) bool {
	c := cmp(a, b)
	switch op {
	case "=", "==":
		return c == 0
	case "!=":
		return c != 0
	case "<":
		return c == -1
	case ">":
		return c == 1
	case "<=":
		return c == -1 || c == 0
	case ">=":
		return c == 1 || c == 0
	}
	return false
}

// Data returns the stored form ({"class": ..., "params": ...}).
func (c Constraint) Data() map[string]any {
	switch c.kind {
	case "value":
		return map[string]any{"class": valueClass, "params": map[string]any{
			"column": c.column, "operator": c.operator, "value": c.value, "logicalOperator": string(c.logical)}}
	case "column":
		return map[string]any{"class": columnClass, "params": map[string]any{
			"a": c.column, "operator": c.operator, "b": c.other, "logicalOperator": string(c.logical)}}
	}
	items := make([]any, 0, len(c.children))
	for _, ch := range c.children {
		items = append(items, ch.Data())
	}
	return map[string]any{"class": groupClass, "params": map[string]any{
		"logicalOperator": string(c.logical), "constraints": items}}
}

// ConstraintFromData reads the stored form back.
func ConstraintFromData(data map[string]any) (Constraint, error) {
	class, _ := data["class"].(string)
	params, _ := data["params"].(map[string]any)
	if params == nil {
		return Constraint{}, fmt.Errorf("%w: missing params", ErrInvalidConstraint)
	}
	str := func(key string) string { s, _ := params[key].(string); return s }
	logical := Logical(str("logicalOperator"))
	if logical != And && logical != Or {
		return Constraint{}, fmt.Errorf("%w: %s is an invalid logical operator", ErrInvalidConstraint, logical)
	}
	switch class {
	case valueClass:
		op, err := ParseOperator(str("operator"))
		if err != nil {
			return Constraint{}, err
		}
		return Constraint{kind: "value", column: str("column"), operator: op, value: params["value"], logical: logical}, nil
	case columnClass:
		op, err := ParseOperator(str("operator"))
		if err != nil {
			return Constraint{}, err
		}
		return Constraint{kind: "column", column: str("a"), operator: op, other: str("b"), logical: logical}, nil
	case groupClass:
		items, _ := params["constraints"].([]any)
		g := Constraint{kind: "group", logical: logical}
		for _, item := range items {
			m, _ := item.(map[string]any)
			child, err := ConstraintFromData(m)
			if err != nil {
				return Constraint{}, err
			}
			g.children = append(g.children, child)
		}
		return g, nil
	}
	return Constraint{}, fmt.Errorf("%w: unknown class %q", ErrInvalidConstraint, class)
}

// Constraints returns the constraints stored in the ability's options (an
// empty group when there are none).
func (a Ability) Constraints() (Constraint, error) {
	raw, ok := a.Options["constraints"].(map[string]any)
	if !ok || len(raw) == 0 {
		return Group(), nil
	}
	return ConstraintFromData(raw)
}

// HasConstraints reports whether constraints are stored.
func (a Ability) HasConstraints() bool {
	raw, ok := a.Options["constraints"].(map[string]any)
	return ok && len(raw) > 0
}

// WithConstraints returns attributes that store the constraint in the options.
func (attrs AbilityAttributes) WithConstraints(c Constraint) AbilityAttributes {
	opts := make(map[string]any, len(attrs.Options)+1)
	for k, v := range attrs.Options {
		opts[k] = v
	}
	opts["constraints"] = c.Data()
	attrs.Options = opts
	return attrs
}
