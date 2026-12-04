package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// @scope calls a registered scope of the field's model (Builder.Scope) with the argument value.
// The scope name defaults to the argument name.
func init() {
	register(&directive{
		name: "scope",
		sdl: `"Adds a scope to the query builder. The scope method receives the client-given value of the argument as the second parameter."
directive @scope(name: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			name := dirStringOr(d, "name", c.name)
			model := c.call.plan.model
			fn, ok := c.call.e.s.scopes[model.name+"."+name]
			if !ok {
				return fmt.Errorf("lighthouse: no scope [%s] is registered for the model [%s]", name, model.name)
			}
			value := c.value
			c.parts.apply = append(c.parts.apply, func(q *Query) { fn(q, value) })
			return nil
		},
	})
}
