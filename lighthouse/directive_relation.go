package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// relationField configures a field with a relation directive: the relation, the model it
// queries and the batched resolver.
func relationField(kind relationKind, b *fieldBuilder, d *ast.Directive) error {
	r := b.s.relationOf(kind, b.site.typ.Name, b.site.field, d, b.plan.returnType)
	b.plan.model = r.related
	if err := b.scopesFrom(d); err != nil {
		return err
	}
	return b.setResolver(d.Name, relationResolver(r, b.plan.pagination))
}

// relationResolver loads the related rows of every parent with one query (two through a pivot
// table). Paginated relations run one paginated query per parent.
func relationResolver(r *relation, p *pagination) resolveFunc {
	return func(c *fieldCall) ([]any, []error) {
		ds, err := c.source()
		if err != nil {
			return c.fail(err)
		}
		q := c.modelQuery(r.related)
		limit := q.Limit
		q.Limit = 0

		if p != nil {
			return c.each(func(root any) (any, error) {
				value, _ := attribute(root, r.parentKey)
				if _, ok := keyOf(value); !ok {
					first, page, err := pageArgs(p, c.args)
					if err != nil {
						return nil, err
					}
					return paginatorValue(nil, 0, first, page, p.kind), nil
				}
				narrowed, err := singleParentQuery(c.ctx, ds, r, q, value)
				if err != nil {
					return nil, err
				}
				return paginate(c.ctx, ds, narrowed, p, c.args)
			})
		}

		values, keys := r.parentValues(c.parents)
		grouped, err := loadRelated(c.ctx, ds, r, q, values)
		if err != nil {
			return c.fail(err)
		}
		out := make([]any, len(c.parents))
		for i := range c.parents {
			var rows []Row
			if keys[i] != "" {
				rows = grouped[keys[i]]
			}
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			switch {
			case r.kind.many():
				out[i] = rowsToAny(rows)
			case len(rows) > 0:
				out[i] = rows[0]
			}
		}
		return out, nil
	}
}
