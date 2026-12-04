package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @upsert updates the model that the identifying columns (the key by default) find, or creates it.
func init() {
	register(&directive{
		name: "upsert",
		sdl: `"Create or update an Eloquent model with the input values of the field."
directive @upsert(model: String, identifyingColumns: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			b.plan.write = true
			identifying, _ := dirStrings(d, "identifyingColumns")
			return b.setResolver("upsert", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				return c.each(func(any) (any, error) {
					return upsert(c, ds, c.plan.model, identifying, c.args)
				})
			})
		},
	})
}

func upsert(c *fieldCall, ds DataSource, model modelRef, identifying []string, values Row) (any, error) {
	columns := identifying
	if len(columns) == 0 {
		columns = []string{model.key}
	}
	q := Query{Table: model.table, Limit: 1}
	complete := true
	for _, column := range columns {
		value := values[column]
		if value == nil {
			complete = false
			break
		}
		q.Conditions = append(q.Conditions, Eq(column, value))
	}
	if complete {
		existing, err := ds.Select(c.ctx, q)
		if err != nil {
			return nil, err
		}
		if len(existing) > 0 {
			update := copyRow(values)
			delete(update, model.key)
			row, err := ds.Update(c.ctx, model.table, model.key, existing[0][model.key], update)
			if err != nil || row == nil {
				return nil, err
			}
			return row, nil
		}
	}
	create := copyRow(values)
	if create[model.key] == nil {
		delete(create, model.key)
	}
	row, err := ds.Create(c.ctx, model.table, model.key, create)
	if err != nil || row == nil {
		return nil, err
	}
	return row, nil
}
