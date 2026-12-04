package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// @createMany, @updateMany and @upsertMany run @create, @update or @upsert for each input of the
// field's single list argument and return the models in order. Inside a transactional mutation a
// failure rolls back all of them.
func init() {
	register(&directive{
		name: "createMany",
		sdl: `"Create multiple new Eloquent models with the given arguments."
directive @createMany(model: String, relation: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			return manyField(b, d, func(c *fieldCall, ds DataSource, values Row) (any, error) {
				model := c.plan.model
				row, err := ds.Create(c.ctx, model.table, model.key, values)
				if err != nil || row == nil {
					return nil, err
				}
				return row, nil
			})
		},
	})
	register(&directive{
		name: "updateMany",
		sdl: `"Update multiple Eloquent models with the given arguments."
directive @updateMany(model: String, relation: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			return manyField(b, d, func(c *fieldCall, ds DataSource, values Row) (any, error) {
				return updateRow(c, ds, c.plan.model, values)
			})
		},
	})
	register(&directive{
		name: "upsertMany",
		sdl: `"Create or update multiple Eloquent models with given arguments."
directive @upsertMany(model: String, identifyingColumns: [String!], relation: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			identifying, _ := dirStrings(d, "identifyingColumns")
			return manyField(b, d, func(c *fieldCall, ds DataSource, values Row) (any, error) {
				return upsert(c, ds, c.plan.model, identifying, values)
			})
		},
	})
}

func manyField(b *fieldBuilder, d *ast.Directive, each func(c *fieldCall, ds DataSource, values Row) (any, error)) error {
	args := b.site.field.Arguments
	if len(args) != 1 || args[0].Type.Elem == nil {
		return b.errorf("@%s needs exactly one argument, a list of input objects", d.Name)
	}
	if b.site.field.Type.Elem == nil {
		return b.errorf("@%s needs a list return type", d.Name)
	}
	b.plan.write = true
	name := args[0].Name
	return b.setResolver(d.Name, func(c *fieldCall) ([]any, []error) {
		ds, err := c.source()
		if err != nil {
			return c.fail(err)
		}
		items, _ := c.args[name].([]any)
		out := make([]any, 0, len(items))
		for _, item := range items {
			values, ok := item.(Row)
			if !ok {
				continue
			}
			row, err := each(c, ds, values)
			if err != nil {
				return c.fail(err)
			}
			out = append(out, row)
		}
		return c.same(out, nil)
	})
}
