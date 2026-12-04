package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @all returns every model that matches the field's query constraints.
func init() {
	register(&directive{
		name: "all",
		sdl: `"Fetch all Eloquent models and return the collection as the result."
directive @all(model: String, scopes: [String!], builder: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if err := b.scopesFrom(d); err != nil {
				return err
			}
			if err := b.builderFrom(d); err != nil {
				return err
			}
			return b.setResolver("all", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				rows, err := ds.Select(c.ctx, c.modelQuery(c.plan.model))
				return c.same(rowsToAny(rows), err)
			})
		},
	})
}
