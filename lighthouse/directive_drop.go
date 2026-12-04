package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @drop validates the value but does not pass it to the resolver.
func init() {
	register(&directive{
		name: "drop",
		sdl: `"Ignore the user given value, don't pass it to the resolver."
directive @drop on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		finalize: func(out Row, name string, value any, d *ast.Directive) bool { return true },
	})
}
