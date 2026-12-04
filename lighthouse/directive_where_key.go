package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereKey filters by the model's primary key, for one key or a list of keys.
func init() {
	register(&directive{
		name: "whereKey",
		sdl: `"Add a where clause on the primary key to the Eloquent Model query."
directive @whereKey on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			switch v := c.value.(type) {
			case nil:
				return nil
			case []any:
				c.parts.keys = append(c.parts.keys, v...)
			default:
				c.parts.keys = append(c.parts.keys, v)
			}
			c.parts.hasKeys = true
			return nil
		},
	})
}
