package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// @field resolves the field with a registered Go function (Builder.Resolver or
// Builder.BatchResolver).
func init() {
	register(&directive{
		name: "field",
		sdl: `"Assign a resolver function to a field."
directive @field(resolver: String!, args: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "resolver")
			if fn, ok := lookupByName(b.s.resolvers, name); ok {
				return b.setResolver("field", func(c *fieldCall) ([]any, []error) {
					return c.each(func(root any) (any, error) { return fn(c.params(root)) })
				})
			}
			if fn, ok := lookupByName(b.s.batches, name); ok {
				return b.setResolver("field", func(c *fieldCall) ([]any, []error) {
					values, err := fn(c.params(nil), c.parents)
					if err != nil {
						return c.fail(err)
					}
					if len(values) != len(c.parents) {
						return c.fail(fmt.Errorf("lighthouse: the batch resolver [%s] returned %d values for %d parents", name, len(values), len(c.parents)))
					}
					return values, nil
				})
			}
			return b.errorf("no resolver [%s] is registered for @field", name)
		},
	})
}
