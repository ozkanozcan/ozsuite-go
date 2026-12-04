package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @withoutGlobalScopes removes the named global scopes (Builder.GlobalScope) from the query when
// the client passes true.
func init() {
	register(&directive{
		name: "withoutGlobalScopes",
		sdl: `"Omit any number of global scopes from the query builder. The scopes are removed only if true is passed by the client."
directive @withoutGlobalScopes(names: [String!]!) on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		constrain: func(c *constraint, d *ast.Directive) error {
			if flag, _ := c.value.(bool); !flag {
				return nil
			}
			names, _ := dirStrings(d, "names")
			if c.parts.withoutScopes == nil {
				c.parts.withoutScopes = map[string]bool{}
			}
			for _, name := range names {
				c.parts.withoutScopes[name] = true
			}
			return nil
		},
	})
}
