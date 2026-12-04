package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @convertEmptyStringsToNull turns "" into null: for one argument, or for every argument when on a
// field. Lighthouse does this for all arguments by default (Config.DisableEmptyStringsToNull).
func init() {
	register(&directive{
		name: "convertEmptyStringsToNull",
		sdl: `"Replaces incoming empty strings with null."
directive @convertEmptyStringsToNull on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			b.plan.emptyToNull = true
			return nil
		},
		transform: func(value any, d *ast.Directive) any { return emptyToNull(value) },
	})
}

func emptyToNull(value any) any {
	switch v := value.(type) {
	case string:
		if v == "" {
			return nil
		}
	case []any:
		for i, item := range v {
			v[i] = emptyToNull(item)
		}
	}
	return value
}
