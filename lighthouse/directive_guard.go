package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @guard rejects guests with "Unauthenticated." before the field's arguments are processed. On an
// object type it guards every field that has no @guard of its own.
func init() {
	register(&directive{
		name:   "guard",
		onType: true,
		sdl: `"Run authentication through one or more guards."
directive @guard(with: [String!]) repeatable on FIELD_DEFINITION | OBJECT`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if b.onType && b.plan.guarded {
				return nil
			}
			b.plan.guarded = true
			guards, _ := dirStrings(d, "with")
			b.guard(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				user, err := CurrentUser(c.ctx, guards...)
				if err != nil {
					return c.fail(err)
				}
				if isNil(user) {
					return c.fail(&AuthenticationError{Guards: guards})
				}
				return next(c)
			})
			return nil
		},
	})
}
