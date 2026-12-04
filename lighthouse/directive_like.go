package lighthouse

import (
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// @like adds "column like value". With a template such as "%{}%" the client's wildcards are
// escaped and the value is placed at {}; without one the client may send wildcards.
func init() {
	register(&directive{
		name: "like",
		sdl: `"Add a LIKE conditional to a database query."
directive @like(key: String, template: String, value: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			key, ok := dirString(d, "key")
			if !ok || key == "" {
				return b.errorf("@like on a field needs a `key`")
			}
			value, _ := dirString(d, "value")
			b.plan.fieldConditions = append(b.plan.fieldConditions, Compare{Column: key, Operator: OpLike, Value: likeValue(value, d)})
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			if c.value == nil {
				return nil
			}
			text, ok := toString(c.value)
			if !ok {
				return nil
			}
			c.where(Compare{Column: c.column, Operator: OpLike, Value: likeValue(text, d)})
			return nil
		},
	})
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likeValue(value string, d *ast.Directive) string {
	template, ok := dirString(d, "template")
	if !ok {
		return value
	}
	return strings.ReplaceAll(template, "{}", likeEscaper.Replace(value))
}
