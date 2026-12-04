package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @auth returns the signed-in user, or null for guests.
func init() {
	register(&directive{
		name: "auth",
		sdl: `"Return the currently authenticated user as the result of a query."
directive @auth(guards: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			guards, _ := dirStrings(d, "guards")
			return b.setResolver("auth", func(c *fieldCall) ([]any, []error) {
				user, err := CurrentUser(c.ctx, guards...)
				if isNil(user) {
					user = nil
				}
				return c.same(user, err)
			})
		},
	})
}
