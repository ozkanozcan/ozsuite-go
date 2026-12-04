package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @create inserts a model with the field's arguments as its attributes and returns it.
func init() {
	register(&directive{
		name: "create",
		sdl: `"Create a new Eloquent model with the given arguments."
directive @create(model: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			b.plan.write = true
			return b.setResolver("create", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				model := c.plan.model
				return c.each(func(any) (any, error) {
					row, err := ds.Create(c.ctx, model.table, model.key, c.args)
					if err != nil || row == nil {
						return nil, err
					}
					return row, nil
				})
			})
		},
	})
}
