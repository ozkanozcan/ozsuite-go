package lighthouse

import (
	"context"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// introspector builds the values of __schema and __type for one request. Fields with arguments
// are lazy values, so the type graph is built only as far as the query selects it.
type introspector struct {
	s     *Server
	types map[string]map[string]any
}

func (e *execution) resolveIntrospection(field string, args Row, n int) ([]any, []error) {
	if e.introspection == nil {
		e.introspection = &introspector{s: e.s, types: map[string]map[string]any{}}
	}
	var value any
	switch field {
	case "__schema":
		value = e.introspection.schemaObject()
	case "__type":
		name, _ := args["name"].(string)
		if def := e.s.schema.Types[name]; def != nil && e.s.visibleType(def) {
			value = e.introspection.named(def)
		}
	}
	values := make([]any, n)
	for i := range values {
		values[i] = value
	}
	return values, nil
}

// visibleType reports whether a type belongs to the client schema: not a helper type of the
// Lighthouse directive definitions.
func (s *Server) visibleType(def *ast.Definition) bool {
	return def.Position == nil || def.Position.Src == nil || def.Position.Src.Name != directiveSourceName
}

// visibleDirective reports whether a directive belongs to the client schema: the standard ones and
// the ones the schema declares itself. Lighthouse's directives are server-side only.
func (s *Server) visibleDirective(def *ast.DirectiveDefinition) bool {
	switch def.Name {
	case "include", "skip", "deprecated", "specifiedBy", "oneOf":
		return true
	}
	return s.info.userDirectives[def.Name]
}

func (s *Server) sortedTypes() []*ast.Definition {
	names := make([]string, 0, len(s.schema.Types))
	for name, def := range s.schema.Types {
		if s.visibleType(def) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := make([]*ast.Definition, len(names))
	for i, name := range names {
		out[i] = s.schema.Types[name]
	}
	return out
}

func (in *introspector) schemaObject() map[string]any {
	s := in.s
	var types []any
	for _, def := range s.sortedTypes() {
		types = append(types, in.named(def))
	}
	var directives []any
	names := make([]string, 0, len(s.schema.Directives))
	for name, def := range s.schema.Directives {
		if s.visibleDirective(def) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		directives = append(directives, in.directive(s.schema.Directives[name]))
	}
	obj := map[string]any{
		"description":      nilIfEmpty(s.schema.Description),
		"types":            types,
		"queryType":        in.named(s.schema.Query),
		"mutationType":     nil,
		"subscriptionType": nil,
		"directives":       directives,
	}
	if s.schema.Mutation != nil {
		obj["mutationType"] = in.named(s.schema.Mutation)
	}
	if s.schema.Subscription != nil {
		obj["subscriptionType"] = in.named(s.schema.Subscription)
	}
	return obj
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func includeDeprecated(args map[string]any) bool {
	flag, _ := args["includeDeprecated"].(bool)
	return flag
}

func deprecation(directives ast.DirectiveList) (bool, any) {
	d := directives.ForName("deprecated")
	if d == nil {
		return false, nil
	}
	return true, dirStringOr(d, "reason", "No longer supported")
}

// typeRef describes a type reference, wrapping NON_NULL and LIST around the named type.
func (in *introspector) typeRef(t *ast.Type) map[string]any {
	if t.NonNull {
		inner := *t
		inner.NonNull = false
		return in.wrapper("NON_NULL", in.typeRef(&inner))
	}
	if t.Elem != nil {
		return in.wrapper("LIST", in.typeRef(t.Elem))
	}
	def := in.s.schema.Types[t.NamedType]
	if def == nil {
		return nil
	}
	return in.named(def)
}

func (in *introspector) wrapper(kind string, of map[string]any) map[string]any {
	return map[string]any{
		"kind": kind, "name": nil, "description": nil, "specifiedByURL": nil,
		"fields": nil, "interfaces": nil, "possibleTypes": nil, "enumValues": nil,
		"inputFields": nil, "ofType": of, "isOneOf": nil,
	}
}

// named describes a named type, once per request.
func (in *introspector) named(def *ast.Definition) map[string]any {
	if found, ok := in.types[def.Name]; ok {
		return found
	}
	obj := map[string]any{
		"kind": string(def.Kind), "name": def.Name, "description": nilIfEmpty(def.Description),
		"specifiedByURL": nil, "fields": nil, "interfaces": nil, "possibleTypes": nil,
		"enumValues": nil, "inputFields": nil, "ofType": nil, "isOneOf": nil,
	}
	in.types[def.Name] = obj

	switch def.Kind {
	case ast.Scalar:
		if d := def.Directives.ForName("specifiedBy"); d != nil {
			obj["specifiedByURL"] = dirArg(d, "url")
		}
	case ast.Object, ast.Interface:
		obj["fields"] = lazyValue(func(args map[string]any) (any, error) {
			out := []any{}
			for _, field := range def.Fields {
				if strings.HasPrefix(field.Name, "__") {
					continue
				}
				deprecated, reason := deprecation(field.Directives)
				if deprecated && !includeDeprecated(args) {
					continue
				}
				out = append(out, in.field(field, deprecated, reason))
			}
			return out, nil
		})
		interfaces := []any{}
		for _, name := range def.Interfaces {
			if iface := in.s.schema.Types[name]; iface != nil {
				interfaces = append(interfaces, in.named(iface))
			}
		}
		obj["interfaces"] = interfaces
		if def.Kind == ast.Interface {
			obj["possibleTypes"] = in.possibleTypes(def)
		}
	case ast.Union:
		obj["possibleTypes"] = in.possibleTypes(def)
	case ast.Enum:
		obj["enumValues"] = lazyValue(func(args map[string]any) (any, error) {
			out := []any{}
			for _, value := range def.EnumValues {
				deprecated, reason := deprecation(value.Directives)
				if deprecated && !includeDeprecated(args) {
					continue
				}
				out = append(out, map[string]any{
					"name": value.Name, "description": nilIfEmpty(value.Description),
					"isDeprecated": deprecated, "deprecationReason": reason,
				})
			}
			return out, nil
		})
	case ast.InputObject:
		obj["isOneOf"] = def.Directives.ForName("oneOf") != nil
		obj["inputFields"] = lazyValue(func(args map[string]any) (any, error) {
			out := []any{}
			for _, field := range def.Fields {
				deprecated, reason := deprecation(field.Directives)
				if deprecated && !includeDeprecated(args) {
					continue
				}
				out = append(out, in.inputValue(field.Name, field.Description, field.Type, field.DefaultValue, deprecated, reason))
			}
			return out, nil
		})
	}
	return obj
}

func (in *introspector) possibleTypes(def *ast.Definition) []any {
	possible := in.s.schema.GetPossibleTypes(def)
	sorted := append([]*ast.Definition(nil), possible...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	out := []any{}
	for _, p := range sorted {
		if p.Kind == ast.Object {
			out = append(out, in.named(p))
		}
	}
	return out
}

func (in *introspector) field(field *ast.FieldDefinition, deprecated bool, reason any) map[string]any {
	return map[string]any{
		"name":        field.Name,
		"description": nilIfEmpty(field.Description),
		"args": lazyValue(func(args map[string]any) (any, error) {
			return in.arguments(field.Arguments, includeDeprecated(args)), nil
		}),
		"type":              in.typeRef(field.Type),
		"isDeprecated":      deprecated,
		"deprecationReason": reason,
	}
}

func (in *introspector) arguments(defs ast.ArgumentDefinitionList, withDeprecated bool) []any {
	out := []any{}
	for _, arg := range defs {
		deprecated, reason := deprecation(arg.Directives)
		if deprecated && !withDeprecated {
			continue
		}
		out = append(out, in.inputValue(arg.Name, arg.Description, arg.Type, arg.DefaultValue, deprecated, reason))
	}
	return out
}

func (in *introspector) inputValue(name, description string, t *ast.Type, def *ast.Value, deprecated bool, reason any) map[string]any {
	var defaultValue any
	if def != nil {
		defaultValue = printValue(def)
	}
	return map[string]any{
		"name": name, "description": nilIfEmpty(description), "type": in.typeRef(t),
		"defaultValue": defaultValue, "isDeprecated": deprecated, "deprecationReason": reason,
	}
}

func (in *introspector) directive(def *ast.DirectiveDefinition) map[string]any {
	locations := make([]any, len(def.Locations))
	for i, loc := range def.Locations {
		locations[i] = string(loc)
	}
	return map[string]any{
		"name":         def.Name,
		"description":  nilIfEmpty(def.Description),
		"isRepeatable": def.IsRepeatable,
		"locations":    locations,
		"args": lazyValue(func(args map[string]any) (any, error) {
			return in.arguments(def.Arguments, includeDeprecated(args)), nil
		}),
	}
}

// printValue writes a value literal as GraphQL source.
func printValue(v *ast.Value) string {
	if v == nil {
		return "null"
	}
	switch v.Kind {
	case ast.Variable:
		return "$" + v.Raw
	case ast.StringValue, ast.BlockValue:
		data, _ := json.Marshal(v.Raw)
		return string(data)
	case ast.ListValue:
		parts := make([]string, len(v.Children))
		for i, child := range v.Children {
			parts[i] = printValue(child.Value)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case ast.ObjectValue:
		parts := make([]string, len(v.Children))
		for i, child := range v.Children {
			parts[i] = child.Name + ": " + printValue(child.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case ast.NullValue:
		return "null"
	}
	return v.Raw
}

//go:embed introspection_query.graphql
var introspectionQuery string

// IntrospectionQuery is the query graphql-js's getIntrospectionQuery writes, which GraphiQL and
// most tools send.
func IntrospectionQuery() string { return introspectionQuery }

// IntrospectionJSON returns the result of the standard introspection query as JSON with a
// "__schema" key, like lighthouse:print-schema --json. It works even when introspection is
// disabled for clients.
func (s *Server) IntrospectionJSON() ([]byte, error) {
	resp := s.execute(context.Background(), Request{Query: introspectionQuery}, true)
	if len(resp.Errors) > 0 {
		return nil, resp.Errors[0]
	}
	var data struct {
		Schema json.RawMessage `json:"__schema"`
	}
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, err
	}
	return []byte(`{"__schema":` + string(data.Schema) + `}`), nil
}
