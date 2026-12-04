package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// @with loads a relation of the parents before the field resolves and stores it as the parent
// attribute named like the relation, for resolvers that read it (@method, @field). @withCount
// stores the relation count as "<relation>_count". @lazyLoad loads relations of the models a field
// returns. All three batch one query per relation and level. Relations are found by name among the
// type's relation fields, or guessed from Eloquent's conventions.
func init() {
	register(&directive{
		name: "with",
		sdl: `"Eager-load an Eloquent relation."
directive @with(relation: String, scopes: [String!]) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name := dirStringOr(d, "relation", b.site.field.Name)
			r := b.s.relationNamed(b.site.typ.Name, name)
			scopes, _ := dirStrings(d, "scopes")
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				if err := attachRelation(c, c.parents, r, name, scopes); err != nil {
					return c.fail(err)
				}
				return next(c)
			})
			return nil
		},
	})
	register(&directive{
		name: "withCount",
		sdl: `"Eager-load the count of an Eloquent relation if the field is queried. This does not return a value for the field."
directive @withCount(relation: String!, scopes: [String!]) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "relation")
			r := b.s.relationNamed(b.site.typ.Name, name)
			scopes, _ := dirStrings(d, "scopes")
			attr := Snake(name) + "_count"
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				counts, err := aggregateRelated(c, ds, r, c.e.s.relatedQuery(r, scopes), Aggregate{Function: AggCount, Column: "*"})
				if err != nil {
					return c.fail(err)
				}
				for i, parent := range c.parents {
					if row, ok := parent.(Row); ok {
						row[attr] = counts[i]
					}
				}
				return next(c)
			})
			return nil
		},
	})
	register(&directive{
		name: "lazyLoad",
		sdl: `"Perform a lazy eager load on the relations of a list of models."
directive @lazyLoad(relations: [String!]!) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			names, _ := dirStrings(d, "relations")
			relatedType := b.plan.returnType
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				values, errs := next(c)
				var models []any
				for i, value := range values {
					if errs != nil && errs[i] != nil {
						continue
					}
					if items, ok := listItems(value); ok {
						models = append(models, items...)
					} else if value != nil {
						models = append(models, value)
					}
				}
				for _, name := range names {
					r := c.e.s.relationNamed(relatedType, name)
					if err := attachRelation(c, models, r, name, nil); err != nil {
						return c.fail(err)
					}
				}
				return values, errs
			})
			return nil
		},
	})
}

// relatedQuery is the base query on the related model of a relation: its soft delete filter,
// global scopes and the given scopes.
func (s *Server) relatedQuery(r *relation, scopes []string) Query {
	q := Query{Table: r.related.table, Conditions: s.baseConditions(r.related, "", nil)}
	for _, name := range scopes {
		if fn, ok := s.scopes[r.related.name+"."+name]; ok {
			fn(&q, nil)
		}
	}
	return q
}

// attachRelation loads a relation for the given models and stores it as their attribute name.
func attachRelation(c *fieldCall, models []any, r *relation, name string, scopes []string) error {
	if len(models) == 0 {
		return nil
	}
	ds, err := c.source()
	if err != nil {
		return err
	}
	values, keys := r.parentValues(models)
	grouped, err := loadRelated(c.ctx, ds, r, c.e.s.relatedQuery(r, scopes), values)
	if err != nil {
		return err
	}
	for i, model := range models {
		row, ok := model.(Row)
		if !ok {
			continue
		}
		var rows []Row
		if keys[i] != "" {
			rows = grouped[keys[i]]
		}
		switch {
		case r.kind.many():
			row[name] = rowsToAny(rows)
		case len(rows) > 0:
			row[name] = rows[0]
		default:
			row[name] = nil
		}
	}
	return nil
}
