package lighthouse

import (
	"errors"
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

// directiveSourceName names the built-in source that declares Lighthouse's directives.
const directiveSourceName = "lighthouse-directives.graphql"

// schemaInfo is a validated schema plus what the manipulations recorded about it.
type schemaInfo struct {
	schema *ast.Schema
	// order lists the type names in the order they were defined, generated types last.
	order []string
	// paginated maps "Type.field" to its pagination.
	paginated map[string]*pagination
	// enums maps enum type names to their internal values.
	enums map[string]*enumValues
	// userDirectives are the directives the schema declares itself.
	userDirectives map[string]bool
	// softDeleteTypes are the types whose models soft delete (@softDeletes).
	softDeleteTypes map[string]bool
	// nodes maps the types registered with @node to their directive.
	nodes map[string]*ast.Directive
}

// enumValues maps enum value names to internal values (from @enum) and back.
type enumValues struct {
	internal map[string]any
	names    map[string]string // keyOf(internal) -> name
}

// schemaSettings are the configuration values the schema manipulation needs.
type schemaSettings struct {
	paginationDefaultCount int
	paginationMaxCount     int
	environment            string
	features               FeatureFunc
}

// buildSchemaInfo parses, checks, manipulates and validates the schema sources.
func buildSchemaInfo(sources []*ast.Source, settings schemaSettings) (*schemaInfo, error) {
	directives := &ast.Source{Name: directiveSourceName, Input: directiveSDL(), BuiltIn: true}
	all := append([]*ast.Source{validator.Prelude, directives}, sources...)

	doc, err := parser.ParseSchemas(all...)
	if err != nil {
		return nil, fmt.Errorf("lighthouse: syntax error in the GraphQL schema: %w", err)
	}
	if err := mergeExtensions(doc); err != nil {
		return nil, err
	}

	info := &schemaInfo{
		paginated:       map[string]*pagination{},
		enums:           map[string]*enumValues{},
		userDirectives:  map[string]bool{},
		softDeleteTypes: map[string]bool{},
		nodes:           map[string]*ast.Directive{},
	}
	for _, def := range doc.Directives {
		if !isBuiltInPosition(def.Position) {
			info.userDirectives[def.Name] = true
		}
	}
	if err := checkDirectives(doc, info.userDirectives); err != nil {
		return nil, err
	}

	m := &manipulator{doc: doc, settings: settings, info: info}
	if err := m.run(); err != nil {
		return nil, err
	}

	schema, err := validator.ValidateSchemaDocument(doc)
	if err != nil {
		return nil, schemaError(err)
	}
	if schema.Query == nil {
		return nil, errors.New("lighthouse: the schema must define a Query type")
	}
	info.schema = schema

	for _, def := range doc.Definitions {
		if !def.BuiltIn {
			info.order = append(info.order, def.Name)
		}
		if def.Kind == ast.Enum {
			info.enums[def.Name] = collectEnumValues(def)
		}
	}
	return info, nil
}

func schemaError(err error) error {
	var gqlErr *gqlerror.Error
	if errors.As(err, &gqlErr) {
		return fmt.Errorf("lighthouse: invalid schema: %w", gqlErr)
	}
	return fmt.Errorf("lighthouse: invalid schema: %w", err)
}

func isBuiltInPosition(pos *ast.Position) bool {
	return pos != nil && pos.Src != nil && pos.Src.BuiltIn
}

// mergeExtensions folds "extend type" definitions into their base types, so that manipulation sees
// complete types. An extension without a base type becomes the type.
func mergeExtensions(doc *ast.SchemaDocument) error {
	byName := map[string]*ast.Definition{}
	for _, def := range doc.Definitions {
		byName[def.Name] = def
	}
	for _, ext := range doc.Extensions {
		def := byName[ext.Name]
		if def == nil {
			def = &ast.Definition{Kind: ext.Kind, Name: ext.Name, Position: ext.Position}
			doc.Definitions = append(doc.Definitions, def)
			byName[def.Name] = def
		}
		if def.Kind != ext.Kind {
			return fmt.Errorf("lighthouse: cannot extend type %s because it is a %s, not %s", ext.Name, def.Kind, ext.Kind)
		}
		def.Directives = append(def.Directives, ext.Directives...)
		def.Interfaces = append(def.Interfaces, ext.Interfaces...)
		def.Fields = append(def.Fields, ext.Fields...)
		def.Types = append(def.Types, ext.Types...)
		def.TypePositions = append(def.TypePositions, ext.TypePositions...)
		def.EnumValues = append(def.EnumValues, ext.EnumValues...)
	}
	doc.Extensions = nil
	return nil
}

// checkDirectives rejects directives that are neither registered, part of the specification, nor
// declared by the schema.
func checkDirectives(doc *ast.SchemaDocument, declared map[string]bool) error {
	check := func(list ast.DirectiveList, s site) error {
		for _, d := range list {
			if specDirectives[d.Name] || declared[d.Name] || lookupDirective(d.Name) != nil {
				continue
			}
			if notYetSupported[d.Name] {
				return fmt.Errorf("lighthouse: the Lighthouse directive @%s on %s is not supported yet", d.Name, s)
			}
			return fmt.Errorf("lighthouse: no directive found for `%s` on %s", d.Name, s)
		}
		return nil
	}
	for _, def := range doc.Definitions {
		if def.BuiltIn {
			continue
		}
		if err := check(def.Directives, site{typ: def}); err != nil {
			return err
		}
		for _, field := range def.Fields {
			if err := check(field.Directives, site{typ: def, field: field}); err != nil {
				return err
			}
			for _, arg := range field.Arguments {
				if err := check(arg.Directives, site{typ: def, field: field, arg: arg}); err != nil {
					return err
				}
			}
		}
		for _, value := range def.EnumValues {
			if err := check(value.Directives, site{typ: def, field: &ast.FieldDefinition{Name: value.Name}}); err != nil {
				return err
			}
		}
	}
	return nil
}

func collectEnumValues(def *ast.Definition) *enumValues {
	values := &enumValues{internal: map[string]any{}, names: map[string]string{}}
	for _, value := range def.EnumValues {
		internal := any(value.Name)
		if d := value.Directives.ForName("enum"); d != nil {
			if v := dirArg(d, "value"); v != nil {
				internal = v
			}
		}
		values.internal[value.Name] = internal
		if key, ok := keyOf(internal); ok {
			values.names[key] = value.Name
		}
	}
	return values
}
