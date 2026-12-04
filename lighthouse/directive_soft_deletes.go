package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// @softDeletes adds the argument trashed: Trashed @trashed to a field and marks the model it
// returns as soft deleting. On a type (an extension of this port) it only marks the type's model.
// @trashed selects which rows of a soft deleting model a query sees: WITHOUT (the default), WITH or
// ONLY trashed rows.
func init() {
	register(&directive{
		name: "softDeletes",
		sdl: `"Allows to filter if trashed elements should be fetched. This adds the argument trashed: Trashed @trashed to the field."
directive @softDeletes on FIELD_DEFINITION | OBJECT`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error {
			if s.field == nil {
				m.info.softDeleteTypes[s.typ.Name] = true
				return nil
			}
			returned := s.field.Type.Name()
			if p := m.info.paginated[s.typ.Name+"."+s.field.Name]; p != nil {
				returned = p.node
			}
			m.info.softDeleteTypes[returned] = true
			m.ensureTrashed()
			if s.field.Arguments.ForName("trashed") == nil {
				s.field.Arguments = append(s.field.Arguments, &ast.ArgumentDefinition{
					Name:        "trashed",
					Description: "Allows to filter if trashed elements should be fetched.",
					Type:        ast.NamedType("Trashed", nil),
					Directives:  ast.DirectiveList{{Name: "trashed", Location: ast.LocationArgumentDefinition}},
				})
			}
			return nil
		},
	})
	register(&directive{
		name: "trashed",
		sdl: `"Allows to filter if trashed elements should be fetched."
directive @trashed on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error {
			m.ensureTrashed()
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			if mode, ok := c.value.(string); ok {
				c.parts.trashed = mode
			}
			return nil
		},
	})
}

// ensureTrashed adds Lighthouse's Trashed enum.
func (m *manipulator) ensureTrashed() {
	value := func(name, internal, description string) *ast.EnumValueDefinition {
		return &ast.EnumValueDefinition{Name: name, Description: description, Directives: ast.DirectiveList{enumDirective(internal)}}
	}
	m.ensure(&ast.Definition{
		Kind: ast.Enum, Name: "Trashed", Description: "Specify if you want to include or exclude trashed results from a query.",
		EnumValues: ast.EnumValueList{
			value("ONLY", "only", "Only return trashed results."),
			value("WITH", "with", "Return both trashed and non-trashed results."),
			value("WITHOUT", "without", "Only return non-trashed results."),
		},
	})
}
