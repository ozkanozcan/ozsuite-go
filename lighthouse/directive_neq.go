package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @neq adds "column != value".
func init() {
	register(&directive{
		name: "neq",
		sdl: `"Use the client given value to add a not-equal conditional to a database query."
directive @neq(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			c.where(Compare{Column: c.column, Operator: OpNe, Value: c.value})
			return nil
		},
	})
}
