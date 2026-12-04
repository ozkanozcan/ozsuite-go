package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @find returns the single model that the arguments identify, or null.
func init() {
	register(&directive{
		name: "find",
		sdl: `"Find a model based on the arguments provided."
directive @find(model: String, scopes: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if err := b.scopesFrom(d); err != nil {
				return err
			}
			if !hasConstraints(b.plan.args) && len(b.plan.fieldConditions) == 0 && len(b.plan.scopes) == 0 &&
				!fieldHasDirective(b.site.field, "eq", "where") {
				return b.errorf("@find needs arguments with query directives such as @eq to find a model")
			}
			return b.setResolver("find", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				q := c.modelQuery(c.plan.model)
				q.Limit = 2
				rows, err := ds.Select(c.ctx, q)
				if err != nil {
					return c.fail(err)
				}
				if len(rows) > 1 {
					return c.fail(NewClientError("The query returned more than one result."))
				}
				if len(rows) == 0 {
					return c.same(nil, nil)
				}
				return c.same(rows[0], nil)
			})
		},
	})
}

// fieldHasDirective reports whether a field carries one of the directives.
func fieldHasDirective(field *ast.FieldDefinition, names ...string) bool {
	for _, name := range names {
		if field.Directives.ForName(name) != nil {
			return true
		}
	}
	return false
}
