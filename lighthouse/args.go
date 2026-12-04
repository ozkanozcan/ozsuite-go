package lighthouse

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// The argument pipeline. Arguments are coerced from the query and variables once per field call
// (they are the same for every parent of a level), then:
//
//  1. prepared: enum names become internal values, custom scalars parse, strings are trimmed and
//     empty strings become null, and transform hooks run (@trim);
//  2. validated against @rules;
//  3. extended by @inject;
//  4. turned into query constraints by constrain hooks (@eq, @where, @orderBy, ...);
//  5. finalized into the arguments resolvers receive (@spread, @rename).

// coerceArguments computes the argument values of a field from the query and the variables,
// applying default values.
func (e *execution) coerceArguments(defs ast.ArgumentDefinitionList, args ast.ArgumentList) Row {
	out := Row{}
	for _, def := range defs {
		if arg := args.ForName(def.Name); arg != nil && arg.Value != nil {
			if arg.Value.Kind != ast.Variable {
				out[def.Name] = e.valueFromAST(arg.Value, def.Type)
				continue
			}
			if value, ok := e.vars[arg.Value.Raw]; ok {
				out[def.Name] = e.s.coerceInput(value, def.Type)
				continue
			}
		}
		if def.DefaultValue != nil {
			out[def.Name] = e.valueFromAST(def.DefaultValue, def.Type)
		}
	}
	return out
}

// valueFromAST converts a literal (or variable) of the given type to a Go value.
func (e *execution) valueFromAST(v *ast.Value, t *ast.Type) any {
	if v == nil {
		return nil
	}
	switch v.Kind {
	case ast.Variable:
		if value, ok := e.vars[v.Raw]; ok {
			return e.s.coerceInput(value, t)
		}
		if v.VariableDefinition != nil && v.VariableDefinition.DefaultValue != nil {
			return e.valueFromAST(v.VariableDefinition.DefaultValue, t)
		}
		return nil
	case ast.NullValue:
		return nil
	case ast.ListValue:
		item := t
		if t.Elem != nil {
			item = t.Elem
		}
		out := make([]any, 0, len(v.Children))
		for _, child := range v.Children {
			out = append(out, e.valueFromAST(child.Value, item))
		}
		return out
	case ast.ObjectValue:
		def := e.s.schema.Types[t.Name()]
		out := Row{}
		if def == nil || def.Kind != ast.InputObject {
			for _, child := range v.Children {
				out[child.Name] = e.valueFromAST(child.Value, &ast.Type{NamedType: "_LighthouseAny"})
			}
			return wrapList(out, t)
		}
		for _, field := range def.Fields {
			child := v.Children.ForName(field.Name)
			switch {
			case child != nil && child.Kind == ast.Variable:
				if value, ok := e.vars[child.Raw]; ok {
					out[field.Name] = e.s.coerceInput(value, field.Type)
				} else if field.DefaultValue != nil {
					out[field.Name] = e.valueFromAST(field.DefaultValue, field.Type)
				}
			case child != nil:
				out[field.Name] = e.valueFromAST(child, field.Type)
			case field.DefaultValue != nil:
				out[field.Name] = e.valueFromAST(field.DefaultValue, field.Type)
			}
		}
		return wrapList(out, t)
	}

	raw, err := v.Value(nil)
	if err != nil {
		return v.Raw
	}
	return wrapList(e.s.coerceInput(raw, t), t)
}

// wrapList turns a single value given for a list type into a list of one, as input coercion does.
func wrapList(value any, t *ast.Type) any {
	if t.Elem != nil && value != nil {
		if _, isList := value.([]any); !isList {
			return []any{value}
		}
	}
	return value
}

// coerceInput normalizes a variable value (decoded from JSON) for its type: numbers to int64 or
// float64, IDs to strings, input objects with their default values.
func (s *Server) coerceInput(value any, t *ast.Type) any {
	if value == nil {
		return nil
	}
	if t.Elem != nil {
		items, ok := value.([]any)
		if !ok {
			return []any{s.coerceInput(value, t.Elem)}
		}
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = s.coerceInput(item, t.Elem)
		}
		return out
	}
	def := s.schema.Types[t.NamedType]
	if def == nil {
		return normalizeJSON(value)
	}
	switch def.Kind {
	case ast.InputObject:
		input, ok := value.(map[string]any)
		if !ok {
			return value
		}
		out := Row{}
		for _, field := range def.Fields {
			if v, present := input[field.Name]; present {
				out[field.Name] = s.coerceInput(v, field.Type)
			} else if field.DefaultValue != nil {
				if v, err := field.DefaultValue.Value(nil); err == nil {
					out[field.Name] = s.coerceInput(v, field.Type)
				}
			}
		}
		return out
	case ast.Enum:
		if str, ok := toString(value); ok {
			return str
		}
		return value
	}
	switch t.NamedType {
	case "Int":
		if i, ok := toInt64(value); ok {
			return i
		}
	case "Float":
		if f, ok := toFloat64(value); ok {
			return f
		}
	case "ID", "String":
		if str, ok := toString(value); ok {
			return str
		}
	case "Boolean":
		return value
	}
	return normalizeJSON(value)
}

// normalizeJSON converts json.Number values (from decoding with UseNumber) to int64 or float64.
func normalizeJSON(value any) any {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		if f, err := v.Float64(); err == nil {
			return f
		}
		return v.String()
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = normalizeJSON(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = normalizeJSON(item)
		}
		return out
	}
	return value
}

// prepare maps enum names to internal values, parses custom scalars, trims strings, turns empty
// strings into null and runs transform hooks, in place.
func prepare(plans []*valuePlan, values Row, trim, empty bool) error {
	for _, vp := range plans {
		value, ok := values[vp.name]
		if !ok {
			continue
		}
		prepared, err := prepareValue(vp, vp.typ, value, trim || vp.has("trim"), empty || vp.has("convertEmptyStringsToNull"))
		if err != nil {
			return err
		}
		for _, bd := range vp.directives {
			if bd.spec.transform != nil {
				prepared = bd.spec.transform(prepared, bd.d)
			}
		}
		values[vp.name] = prepared
	}
	return nil
}

func prepareValue(vp *valuePlan, t *ast.Type, value any, trim, empty bool) (any, error) {
	if value == nil {
		return nil, nil
	}
	if t.Elem != nil {
		items, ok := value.([]any)
		if !ok {
			return value, nil
		}
		for i, item := range items {
			prepared, err := prepareValue(vp, t.Elem, item, trim, empty)
			if err != nil {
				return nil, err
			}
			items[i] = prepared
		}
		return items, nil
	}
	switch {
	case vp.input != nil:
		if row, ok := value.(Row); ok {
			if err := prepare(vp.input.fields, row, trim, empty); err != nil {
				return nil, err
			}
		}
		return value, nil
	case vp.enum != nil:
		if name, ok := value.(string); ok {
			if internal, found := vp.enum.internal[name]; found {
				return internal, nil
			}
		}
		return value, nil
	case vp.scalar != nil:
		parsed, err := vp.scalar.ParseValue(value)
		if err != nil {
			shown, _ := json.Marshal(value)
			return nil, &ClientError{Message: fmt.Sprintf("Expected value of type \"%s\", found %s; %s", t.NamedType, shown, err)}
		}
		return parsed, nil
	}
	if text, ok := value.(string); ok {
		if trim {
			text = strings.TrimSpace(text)
		}
		if empty && text == "" {
			return nil, nil
		}
		return text, nil
	}
	return value, nil
}

// inject sets the @inject(context:, name:) values from the request context.
func inject(c *fieldCall, values Row) error {
	for _, pair := range c.plan.injects {
		value, err := contextValue(c, pair[0])
		if err != nil {
			return err
		}
		setPath(values, pair[1], value)
	}
	return nil
}

// contextValue reads a dotted path such as "user.id" from the request context.
func contextValue(c *fieldCall, path string) (any, error) {
	segments := strings.Split(path, ".")
	var current any
	switch segments[0] {
	case "user":
		user, err := CurrentUser(c.ctx)
		if err != nil {
			return nil, err
		}
		current = user
	default:
		return nil, fmt.Errorf("lighthouse: @inject does not know the context value [%s]", path)
	}
	for _, segment := range segments[1:] {
		value, ok := attribute(current, segment)
		if !ok {
			return nil, nil
		}
		current = value
	}
	return current, nil
}

func setPath(values Row, path string, value any) {
	segments := strings.Split(path, ".")
	current := values
	for _, segment := range segments[:len(segments)-1] {
		next, ok := current[segment].(Row)
		if !ok {
			next = Row{}
			current[segment] = next
		}
		current = next
	}
	current[segments[len(segments)-1]] = value
}

// queryParts are the query constraints that argument directives ask for.
type queryParts struct {
	conditions []Condition
	orders     []Order
	limit      int
	keys       []any
	hasKeys    bool
	// trashed is "with", "only" or "without" (the default) for soft deleting models (@trashed).
	trashed string
	// withoutScopes are global scopes that @withoutGlobalScopes removes.
	withoutScopes map[string]bool
	// apply changes the query after the conditions are added (@scope, @builder).
	apply []func(q *Query)
}

// empty reports whether the arguments constrain the query at all.
func (p *queryParts) empty() bool {
	return len(p.conditions) == 0 && len(p.orders) == 0 && p.limit == 0 && !p.hasKeys && len(p.apply) == 0
}

// constraint is what a constrain hook receives: the argument and where to add its constraints.
type constraint struct {
	parts *queryParts
	// name is the argument name.
	name string
	// column is the column the argument filters: the directive's key, the argument's @rename
	// attribute or its name.
	column string
	// value is the prepared argument value.
	value any
	// plan is the argument's plan.
	plan *valuePlan
	// call is the field call whose arguments are processed.
	call *fieldCall
}

func (c *constraint) where(condition Condition) {
	c.parts.conditions = append(c.parts.conditions, condition)
}

func columnOf(vp *valuePlan, d *ast.Directive) string {
	if key, ok := dirString(d, "key"); ok && key != "" {
		return key
	}
	if attr, ok := dirString(vp.directive("rename"), "attribute"); ok {
		return attr
	}
	return vp.name
}

// collectConstraints runs the constrain hooks of the given arguments, following @spread and @nest
// inputs.
func collectConstraints(call *fieldCall, plans []*valuePlan, values Row, parts *queryParts) error {
	for _, vp := range plans {
		value, ok := values[vp.name]
		if !ok {
			continue
		}
		for _, bd := range vp.directives {
			if bd.spec.constrain == nil {
				continue
			}
			c := &constraint{parts: parts, name: vp.name, column: columnOf(vp, bd.d), value: value, plan: vp, call: call}
			if err := bd.spec.constrain(c, bd.d); err != nil {
				return err
			}
		}
		if vp.input != nil && (vp.has("spread") || vp.has("nest")) {
			if row, ok := value.(Row); ok {
				if err := collectConstraints(call, vp.input.fields, row, parts); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// hasConstraints reports whether any argument (or field of a spread input) has a constrain hook.
func hasConstraints(plans []*valuePlan) bool {
	for _, vp := range plans {
		for _, bd := range vp.directives {
			if bd.spec.constrain != nil {
				return true
			}
		}
		if vp.input != nil && (vp.has("spread") || vp.has("nest")) && hasConstraints(vp.input.fields) {
			return true
		}
	}
	return false
}

// finalize builds the arguments resolvers receive: finalize hooks place values (@spread, @rename),
// nested inputs are finalized too, and values without a plan (from @inject) are kept.
func finalize(plans []*valuePlan, values Row) Row {
	out := Row{}
	planned := map[string]bool{}
	for _, vp := range plans {
		planned[vp.name] = true
		value, ok := values[vp.name]
		if !ok {
			continue
		}
		if vp.input != nil {
			value = finalizeInput(vp.input, value)
		}
		placed := false
		for _, bd := range vp.directives {
			if bd.spec.finalize != nil && bd.spec.finalize(out, vp.name, value, bd.d) {
				placed = true
				break
			}
		}
		if !placed {
			out[vp.name] = value
		}
	}
	for key, value := range values {
		if !planned[key] {
			out[key] = value
		}
	}
	return out
}

func finalizeInput(input *inputPlan, value any) any {
	switch v := value.(type) {
	case Row:
		return finalize(input.fields, v)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = finalizeInput(input, item)
		}
		return out
	}
	return value
}
