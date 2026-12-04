package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @first returns the first model that matches the field's query constraints, or null.
func init() {
	register(&directive{
		name: "first",
		sdl: `"Get the first query result from a collection of Eloquent models."
directive @first(model: String, scopes: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if err := b.scopesFrom(d); err != nil {
				return err
			}
			return b.setResolver("first", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				q := c.modelQuery(c.plan.model)
				q.Limit = 1
				rows, err := ds.Select(c.ctx, q)
				if err != nil || len(rows) == 0 {
					return c.same(nil, err)
				}
				return c.same(rows[0], nil)
			})
		},
	})
}
