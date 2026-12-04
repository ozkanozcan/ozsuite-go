package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @whereNull filters "column is null" when the argument is true and "is not null" when it is
// false; @whereNotNull does the opposite. On a field, value decides.
func init() {
	for _, name := range []string{"whereNull", "whereNotNull"} {
		negate := name == "whereNotNull"
		description := `"Filter the value is null."`
		if negate {
			description = `"Filter the value is not null."`
		}
		register(&directive{
			name: name,
			sdl: description + `
directive @` + name + `(key: String, value: Boolean) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
			field: func(b *fieldBuilder, d *ast.Directive) error {
				key, ok := dirString(d, "key")
				if !ok || key == "" || !dirHas(d, "value") {
					return b.errorf("@%s on a field needs a `key` and a `value`", d.Name)
				}
				b.plan.fieldConditions = append(b.plan.fieldConditions, Null{Column: key, Negate: dirBool(d, "value") == negate})
				return nil
			},
			constrain: func(c *constraint, d *ast.Directive) error {
				flag, ok := c.value.(bool)
				if !ok {
					return nil
				}
				c.where(Null{Column: c.column, Negate: flag == negate})
				return nil
			},
		})
	}
}
