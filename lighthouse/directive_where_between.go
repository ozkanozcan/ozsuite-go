package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereBetween adds "column between low and high" for an input with two fields (or a list of
// two values).
func init() {
	register(&directive{
		name: "whereBetween",
		sdl: `"Verify that a column's value is between two values. The type of the input value this is defined upon should be an input object with two fields."
directive @whereBetween(key: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if low, high, ok := rangeOf(c.plan, c.value); ok {
				c.where(Between{Column: c.column, Low: low, High: high})
			}
			return nil
		},
	})
}

// rangeOf reads the two bounds of a range value: a list of two, or an input object whose two
// fields are taken in their declared order.
func rangeOf(vp *valuePlan, value any) (any, any, bool) {
	switch v := value.(type) {
	case []any:
		if len(v) == 2 {
			return v[0], v[1], true
		}
	case Row:
		var bounds []any
		if vp.input != nil {
			for _, field := range vp.input.fields {
				if bound, ok := v[field.name]; ok {
					bounds = append(bounds, bound)
				}
			}
		}
		if len(bounds) == 2 {
			return bounds[0], bounds[1], true
		}
	}
	return nil, nil, false
}
