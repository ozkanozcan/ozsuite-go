package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @spread merges the fields of an input object argument into the arguments that contain it.
func init() {
	register(&directive{
		name: "spread",
		sdl: `"Merge the fields of a nested input object into the arguments of its parent when processing the field arguments given by a client."
directive @spread on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		finalize: func(out Row, name string, value any, d *ast.Directive) bool {
			row, ok := value.(Row)
			if !ok {
				return value == nil
			}
			for key, v := range row {
				out[key] = v
			}
			return true
		},
	})
}
