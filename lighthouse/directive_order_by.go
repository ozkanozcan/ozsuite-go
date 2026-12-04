package lighthouse

import (
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// @orderBy sorts the query. On an argument the client picks columns and directions through the
// generated ...OrderByClause input; on a field the directive fixes the column and direction.
func init() {
	register(&directive{
		name: "orderBy",
		sdl: `"Sort a result list by one or more given columns."
directive @orderBy(columns: [String!], columnsEnum: String, relations: [_LighthouseAny!], column: String, direction: _LighthouseSortOrder = ASC) repeatable on ARGUMENT_DEFINITION | FIELD_DEFINITION

"Directions of @orderBy on a field."
enum _LighthouseSortOrder {
  ASC
  DESC
}`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error {
			if s.arg == nil {
				return nil
			}
			return m.orderBy(s, d)
		},
		field: func(b *fieldBuilder, d *ast.Directive) error {
			column, ok := dirString(d, "column")
			if !ok || column == "" {
				return b.errorf("@orderBy on a field needs a `column`")
			}
			b.plan.fieldOrders = append(b.plan.fieldOrders, Order{
				Column:     column,
				Descending: strings.EqualFold(dirStringOr(d, "direction", "ASC"), "DESC"),
			})
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			clauses, _ := c.value.([]any)
			for _, item := range clauses {
				clause, _ := item.(Row)
				column, ok := toString(clause["column"])
				if !ok || column == "" {
					continue
				}
				order, _ := clause["order"].(string)
				c.parts.orders = append(c.parts.orders, Order{Column: column, Descending: strings.EqualFold(order, "DESC")})
			}
			return nil
		},
	})
}
