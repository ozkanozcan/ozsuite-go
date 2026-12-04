package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @rename reads a field from another attribute of its parent, or passes an argument to resolvers
// (and queries) under another name.
func init() {
	register(&directive{
		name: "rename",
		sdl: `"Change the internally used name of a field or argument."
directive @rename(attribute: String!) on FIELD_DEFINITION | ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			attribute, _ := dirString(d, "attribute")
			b.plan.attribute = attribute
			return nil
		},
		finalize: func(out Row, name string, value any, d *ast.Directive) bool {
			attribute, ok := dirString(d, "attribute")
			if !ok || attribute == "" {
				return false
			}
			out[attribute] = value
			return true
		},
	})
}
