package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereJsonContains matches rows whose JSON column contains the value; key may name a path such
// as "options->languages".
func init() {
	register(&directive{
		name: "whereJsonContains",
		sdl: `"Use an input value as a whereJsonContains filter."
directive @whereJsonContains(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if c.value != nil {
				c.where(JSONContains{Column: c.column, Value: c.value})
			}
			return nil
		},
	})
}
