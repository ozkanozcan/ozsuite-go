package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @complexity computes a field's complexity with a registered function (Builder.Complexity) from
// the complexity of its selection and its arguments, for Config.MaxQueryComplexity.
func init() {
	register(&directive{
		name: "complexity",
		sdl: `"Customize the calculation of a fields complexity score before execution."
directive @complexity(resolver: String!) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "resolver")
			if _, ok := lookupByName(b.s.complexities, name); !ok {
				return b.errorf("no complexity function [%s] is registered for @complexity", name)
			}
			return nil
		},
	})
}
