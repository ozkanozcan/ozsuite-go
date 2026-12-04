package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @paginate turns a list field into a paginated field. The manipulation adds the first and page
// (or after) arguments and the paginator types; the resolver counts and fetches one page.
func init() {
	register(&directive{
		name: "paginate",
		sdl: `"Query multiple model entries as a paginated list."
directive @paginate(type: _LighthousePaginateType = PAGINATOR, model: String, scopes: [String!], builder: String, defaultCount: Int, maxCount: Int) on FIELD_DEFINITION

"The pagination styles of @paginate."
enum _LighthousePaginateType {
  PAGINATOR
  SIMPLE
  CONNECTION
}`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error {
			return m.paginate(s, d, true)
		},
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if b.plan.pagination == nil {
				return b.errorf("@paginate needs a list type")
			}
			if err := b.scopesFrom(d); err != nil {
				return err
			}
			if err := b.builderFrom(d); err != nil {
				return err
			}
			return b.setResolver("paginate", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				q := c.modelQuery(c.plan.model)
				q.Limit = 0
				return c.same(paginate(c.ctx, ds, q, c.plan.pagination, c.args))
			})
		},
	})
}
