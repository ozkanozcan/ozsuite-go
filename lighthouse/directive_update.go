package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// @update changes the model that the key argument identifies and returns it.
func init() {
	register(&directive{
		name: "update",
		sdl: `"Update an Eloquent model with the input values of the field."
directive @update(model: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			b.plan.write = true
			return b.setResolver("update", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				return c.each(func(any) (any, error) { return updateRow(c, ds, c.plan.model, c.args) })
			})
		},
	})
}

// updateRow updates the model that the key in values identifies with the other values.
func updateRow(c *fieldCall, ds DataSource, model modelRef, args Row) (any, error) {
	values := copyRow(args)
	id := values[model.key]
	delete(values, model.key)
	if id == nil {
		return nil, NewClientError("The argument [%s] is required to update a %s.", model.key, model.name)
	}
	row, err := ds.Update(c.ctx, model.table, model.key, id, values)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound(model, id)
	}
	return row, nil
}

// notFound is Eloquent's ModelNotFoundException message.
func notFound(model modelRef, id any) error {
	text, ok := toString(id)
	if !ok {
		text = show(id)
	}
	return NewClientError("No query results for model [%s] %s", model.name, text)
}
