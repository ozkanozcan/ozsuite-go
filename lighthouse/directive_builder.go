package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// @builder calls a registered builder method (Builder.BuilderMethod) on the field's query: on an
// argument with its value when the client passes it, on a field always, with the directive's value.
func init() {
	register(&directive{
		name: "builder",
		sdl: `"Manipulate the query builder with a method."
directive @builder(method: String!, value: _LighthouseAny) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "method")
			fn, ok := lookupByName(b.s.builderFns, name)
			if !ok {
				return b.errorf("no builder method [%s] is registered for @builder", name)
			}
			value := dirArg(d, "value")
			b.plan.fieldBuilders = append(b.plan.fieldBuilders, func(q *Query) { fn(q, value) })
			return nil
		},
		constrain: func(c *constraint, d *ast.Directive) error {
			name, _ := dirString(d, "method")
			fn, ok := lookupByName(c.call.e.s.builderFns, name)
			if !ok {
				return fmt.Errorf("lighthouse: no builder method [%s] is registered for @builder", name)
			}
			value := c.value
			c.parts.apply = append(c.parts.apply, func(q *Query) { fn(q, value) })
			return nil
		},
	})
}
