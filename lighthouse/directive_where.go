package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// @where adds "column <operator> value", optionally on a date part (clause: "whereYear", ...).
func init() {
	register(&directive{
		name: "where",
		sdl: `"Use an input value as a where filter."
directive @where(operator: String = "=", key: String, clause: String, value: _LighthouseAny, ignoreNull: Boolean = false) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		check: func(d *ast.Directive) error {
			_, err := whereCondition("", d, nil)
			return err
		},
		field: func(b *fieldBuilder, d *ast.Directive) error {
			key, ok := dirString(d, "key")
			if !ok || key == "" {
				return b.errorf("@where on a field needs a `key`")
			}
			condition, err := whereCondition(key, d, dirArg(d, "value"))
			if err != nil {
				return b.errorf("%v", err)
			}
			b.plan.fieldConditions = append(b.plan.fieldConditions, condition)
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			if c.value == nil && dirBool(d, "ignoreNull") {
				return nil
			}
			condition, err := whereCondition(c.column, d, c.value)
			if err != nil {
				return err
			}
			c.where(condition)
			return nil
		},
	})
}

func whereCondition(column string, d *ast.Directive, value any) (Condition, error) {
	text := dirStringOr(d, "operator", "=")
	op, ok := ParseOperator(text)
	if !ok {
		return nil, fmt.Errorf("the @where operator [%s] is not supported", text)
	}
	var part DatePart
	switch clause := dirStringOr(d, "clause", "where"); clause {
	case "where":
	case "whereDate":
		part = PartDate
	case "whereYear":
		part = PartYear
	case "whereMonth":
		part = PartMonth
	case "whereDay":
		part = PartDay
	case "whereTime":
		part = PartTime
	default:
		return nil, fmt.Errorf("the @where clause [%s] is not supported", clause)
	}
	return Compare{Column: column, Operator: op, Value: value, Part: part}, nil
}
