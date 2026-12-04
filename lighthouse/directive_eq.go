package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @eq adds "column = value": on an argument with the argument's value, on a field with the
// directive's value.
func init() {
	register(&directive{
		name: "eq",
		sdl: `"Add an equal conditional to a database query."
directive @eq(key: String, value: _LighthouseAny) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			key, ok := dirString(d, "key")
			if !ok || key == "" {
				return b.errorf("@eq on a field needs a `key`")
			}
			b.plan.fieldConditions = append(b.plan.fieldConditions, Eq(key, dirArg(d, "value")))
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			c.where(Eq(c.column, c.value))
			return nil
		},
	})
}
