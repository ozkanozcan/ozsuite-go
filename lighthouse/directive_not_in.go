package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @notIn adds "column not in (values)" for a list argument.
func init() {
	register(&directive{
		name: "notIn",
		sdl: `"Use the client given list value to add an NOT IN conditional to a database query."
directive @notIn(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if values, ok := c.value.([]any); ok {
				c.where(In{Column: c.column, Values: values, Negate: true})
			}
			return nil
		},
	})
}
