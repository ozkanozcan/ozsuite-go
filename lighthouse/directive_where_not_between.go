package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereNotBetween adds "column not between low and high" for an input with two fields (or a list
// of two values).
func init() {
	register(&directive{
		name: "whereNotBetween",
		sdl: `"Verify that a column's value lies outside two values. The type of the argument or input field should be an input object with two fields."
directive @whereNotBetween(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if low, high, ok := rangeOf(c.plan, c.value); ok {
				c.where(Between{Column: c.column, Low: low, High: high, Negate: true})
			}
			return nil
		},
	})
}
