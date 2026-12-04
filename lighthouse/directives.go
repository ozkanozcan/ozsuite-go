package lighthouse

// The directive registry.
//
// Every Lighthouse directive is one value of type directive, declared and registered in its own
// file named directive_<name>.go:
//
//	func init() {
//		register(&directive{
//			name: "eq",
//			sdl:  `directive @eq(key: String, value: _LighthouseAny) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
//			field:     eqOnField,     // build time, on a field
//			constrain: eqOnArgument,  // run time, adds a query condition for an argument
//		})
//	}
//
// The sdl declares the directive (and any helper types it needs) so that the schema validates. The
// hooks decide what the directive does; a directive sets only the hooks it needs:
//
//   - manipulate changes the schema document before it is validated (@paginate adds types and
//     arguments, @orderBy generates its input and enum types).
//   - field runs once per field when the schema is built and configures the field's plan through
//     the fieldBuilder: the resolver (@all, @create, @field), middleware (@guard), query
//     constraints on the field (@eq(key:, value:)), value hooks (@rename, @method).
//   - transform, constrain, finalize and rules work on arguments and input fields at run time:
//     transform sanitizes a value (@trim), rules returns validation rules (@rules), constrain turns
//     the value into query conditions (@eq, @where, @orderBy, @limit) and finalize decides where
//     the value lands in the arguments a resolver receives (@spread, @rename).
//
// A schema that uses a directive that is neither registered nor declared in the schema fails to
// build with an error naming the directive. Directives in notYetSupported fail with a message
// saying so, until a file registers them.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// directive is one Lighthouse directive: its definition and the hooks that implement it.
type directive struct {
	// name is the directive name without "@".
	name string
	// sdl declares the directive and the helper types it needs.
	sdl string
	// onType makes the field hook also run for each field of an object type that carries the
	// directive, after the field's own directives (such as @guard on a type).
	onType bool

	// exclude reports whether the element that carries the directive is left out of the schema
	// (@show, @hide, @feature). It runs before every manipulation.
	exclude func(d *ast.Directive, settings schemaSettings) bool
	// manipulate changes the schema document before validation; site tells where the directive is.
	// It runs for directives on types, fields and arguments.
	manipulate func(m *manipulator, s site, d *ast.Directive) error
	// field configures the plan of a field that carries the directive.
	field func(b *fieldBuilder, d *ast.Directive) error

	// check validates the directive's own arguments on an argument or input field when the schema
	// is built.
	check func(d *ast.Directive) error
	// transform sanitizes an argument value before validation.
	transform func(value any, d *ast.Directive) any
	// rules returns the validation rules for an argument.
	rules func(d *ast.Directive) (ruleSet, error)
	// arrayRules makes the rules apply to a list value itself instead of each item
	// (@rulesForArray).
	arrayRules bool
	// validated transforms a value after validation, such as @hash.
	validated func(c *fieldCall, value any, d *ast.Directive) (any, error)
	// constrain adds query conditions for an argument value.
	constrain func(c *constraint, d *ast.Directive) error
	// finalize places an argument value into the arguments resolvers receive. It returns false to
	// leave the default placement (under the argument name).
	finalize func(out Row, name string, value any, d *ast.Directive) bool
}

var registry = map[string]*directive{}

// register adds a directive to the registry. It panics on a duplicate name, which is a programming
// error.
func register(d *directive) {
	if _, exists := registry[d.name]; exists {
		panic("lighthouse: directive @" + d.name + " is registered twice")
	}
	registry[d.name] = d
}

// lookupDirective returns the registered directive with the name.
func lookupDirective(name string) *directive {
	return registry[name]
}

// notYetSupported lists Lighthouse directives this version does not implement. Using one fails the
// schema with a message that says so.
var notYetSupported = map[string]bool{
	"async": true, "bind": true, "broadcast": true, "cache": true, "cacheControl": true,
	"cacheKey": true, "clearCache": true, "namespace": true, "search": true, "subscription": true,
	"upload": true,
}

// specDirectives are defined by the GraphQL specification and need no registration.
var specDirectives = map[string]bool{
	"skip": true, "include": true, "deprecated": true, "specifiedBy": true, "oneOf": true, "defer": true,
}

// directiveSDL returns the definitions of every registered directive, in name order.
func directiveSDL() string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(sharedDirectiveTypes)
	for _, name := range names {
		b.WriteString(registry[name].sdl)
		b.WriteString("\n")
	}
	return b.String()
}

// sharedDirectiveTypes are helper types that several directive definitions use. They are hidden
// from the client schema.
const sharedDirectiveTypes = `
"Any value; directive arguments of this type are not checked."
scalar _LighthouseAny
`

// Helpers that read directive arguments.

// dirArg returns the value of a directive argument, or nil when it is absent.
func dirArg(d *ast.Directive, name string) any {
	if d == nil {
		return nil
	}
	arg := d.Arguments.ForName(name)
	if arg == nil || arg.Value == nil {
		return nil
	}
	value, err := arg.Value.Value(nil)
	if err != nil {
		return nil
	}
	return value
}

// dirHas reports whether a directive sets an argument.
func dirHas(d *ast.Directive, name string) bool {
	return d != nil && d.Arguments.ForName(name) != nil
}

// dirString returns a string argument (or enum value) of a directive.
func dirString(d *ast.Directive, name string) (string, bool) {
	s, ok := dirArg(d, name).(string)
	return s, ok
}

// dirStringOr returns a string argument, or fallback when it is absent.
func dirStringOr(d *ast.Directive, name, fallback string) string {
	if s, ok := dirString(d, name); ok {
		return s
	}
	return fallback
}

// dirStrings returns a list of strings, accepting a single string as a list of one.
func dirStrings(d *ast.Directive, name string) ([]string, bool) {
	switch v := dirArg(d, name).(type) {
	case string:
		return []string{v}, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	}
	return nil, false
}

// dirInt returns an integer argument.
func dirInt(d *ast.Directive, name string) (int, bool) {
	i, ok := toInt64(dirArg(d, name))
	if !ok || dirArg(d, name) == nil {
		return 0, false
	}
	return int(i), true
}

// dirBool returns a boolean argument.
func dirBool(d *ast.Directive, name string) bool {
	b, _ := dirArg(d, name).(bool)
	return b
}

// site describes where a directive appears, for manipulation and error messages.
type site struct {
	typ   *ast.Definition
	field *ast.FieldDefinition
	arg   *ast.ArgumentDefinition
}

// String names the site like Lighthouse's messages: [Type.field] or [Type.field(arg:)].
func (s site) String() string {
	switch {
	case s.arg != nil && s.field != nil:
		return fmt.Sprintf("[%s.%s(%s:)]", s.typ.Name, s.field.Name, s.arg.Name)
	case s.field != nil:
		return fmt.Sprintf("[%s.%s]", s.typ.Name, s.field.Name)
	default:
		return fmt.Sprintf("type [%s]", s.typ.Name)
	}
}
