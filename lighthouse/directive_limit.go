package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @limit limits the number of results; on relation fields it applies per parent.
func init() {
	register(&directive{
		name: "limit",
		sdl: `"Allow clients to specify the maximum number of results to return."
directive @limit on ARGUMENT_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if n, ok := toInt64(c.value); ok && c.value != nil && n > 0 {
				c.parts.limit = int(n)
			}
			return nil
		},
	})
}
