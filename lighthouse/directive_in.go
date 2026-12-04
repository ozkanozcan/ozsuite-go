package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @in adds "column in (values)" for a list argument.
func init() {
	register(&directive{
		name: "in",
		sdl: `"Use the client given list value to add an IN conditional to a database query."
directive @in(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if values, ok := c.value.([]any); ok {
				c.where(In{Column: c.column, Values: values})
			}
			return nil
		},
	})
}
