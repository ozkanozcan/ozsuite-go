package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereAuth keeps the models whose relation leads to the signed-in user (whereHas on the relation
// with the user's key). Guests see nothing.
func init() {
	register(&directive{
		name: "whereAuth",
		sdl: `"Filter a type to only return instances owned by the current user."
directive @whereAuth(relation: String!, guards: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "relation")
			guards, _ := dirStrings(d, "guards")
			r := b.s.relationNamed(b.plan.returnType, name)
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				user, err := CurrentUser(c.ctx, guards...)
				if err != nil {
					return c.fail(err)
				}
				var condition Condition = In{Column: c.plan.model.key}
				if !isNil(user) {
					id, ok := attribute(user, r.related.key)
					if !ok {
						id, _ = attribute(user, "id")
					}
					inner := append([]Condition{Eq(r.related.key, id)}, c.e.s.baseConditions(r.related, "", nil)...)
					condition = r.exists(inner, nil)
				}
				c.parts.conditions = append(c.parts.conditions, condition)
				return next(c)
			})
			return nil
		},
	})
}
