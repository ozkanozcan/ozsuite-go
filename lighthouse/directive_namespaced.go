package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @namespaced resolves to an empty object so that the fields of the returned type group queries
// or mutations: { post { create(...) { id } } }.
func init() {
	register(&directive{
		name: "namespaced",
		sdl: `"Provides a no-op field resolver that allows nesting of queries and mutations."
directive @namespaced on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			return b.setResolver("namespaced", func(c *fieldCall) ([]any, []error) {
				return c.each(func(any) (any, error) { return Row{}, nil })
			})
		},
	})
}
