package lighthouse

import (
	"errors"

	"github.com/vektah/gqlparser/v2/ast"
)

// @aggregate computes AVG, SUM, MIN or MAX of a column: over the related rows of each parent
// (relation, batched with one grouped query per level), over a model's rows (model) or over the
// query a registered builder (Builder.QueryBuilder) sets up, including its table.
func init() {
	register(&directive{
		name: "aggregate",
		sdl: `"Returns an aggregate of a column in a given relationship or model."
directive @aggregate(column: String!, function: AggregateFunction!, relation: String, model: String, builder: String, scopes: [String!]) on FIELD_DEFINITION

"Options for the function argument of @aggregate."
enum AggregateFunction {
  "Return the average value."
  AVG
  "Return the sum."
  SUM
  "Return the minimum."
  MIN
  "Return the maximum."
  MAX
}`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			column, _ := dirString(d, "column")
			function, _ := dirString(d, "function")
			agg := Aggregate{Column: column}
			switch function {
			case "AVG":
				agg.Function = AggAvg
			case "SUM":
				agg.Function = AggSum
			case "MIN":
				agg.Function = AggMin
			case "MAX":
				agg.Function = AggMax
			default:
				return b.errorf("the @aggregate function [%s] is not one of AVG, SUM, MIN or MAX", function)
			}
			given := 0
			for _, name := range []string{"relation", "model", "builder"} {
				if dirHas(d, name) {
					given++
				}
			}
			if given != 1 {
				return b.errorf("@aggregate needs exactly one of `relation`, `model` or `builder`")
			}
			if name, ok := dirString(d, "relation"); ok {
				r, err := siblingRelation(b, name)
				if err != nil {
					return err
				}
				b.plan.model = r.related
				if err := b.scopesFrom(d); err != nil {
					return err
				}
				return b.setResolver("aggregate", func(c *fieldCall) ([]any, []error) {
					ds, err := c.source()
					if err != nil {
						return c.fail(err)
					}
					values, err := aggregateRelated(c, ds, r, c.modelQuery(r.related), agg)
					if err != nil {
						return c.fail(err)
					}
					return values, nil
				})
			}
			if dirHas(d, "builder") {
				if err := b.builderFrom(d); err != nil {
					return err
				}
				b.plan.model = modelRef{}
			} else if err := b.scopesFrom(d); err != nil {
				return err
			}
			return b.setResolver("aggregate", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				q := c.modelQuery(c.plan.model)
				if q.Table == "" {
					return c.fail(errors.New("lighthouse: the @aggregate builder did not set the query's table"))
				}
				q.Orders, q.Limit = nil, 0
				result, err := ds.Aggregate(c.ctx, q, agg)
				if err != nil || len(result) == 0 {
					return c.same(nil, err)
				}
				return c.same(result[0].Value, nil)
			})
		},
	})
}
