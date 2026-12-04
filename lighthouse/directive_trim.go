package lighthouse

import (
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// @trim removes whitespace from the start and end of string arguments: of one argument, or of all
// arguments when on a field. Lighthouse trims all arguments by default (Config.DisableTrimStrings).
func init() {
	register(&directive{
		name: "trim",
		sdl: `"Remove whitespace from the beginning and end of a given input."
directive @trim on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			b.plan.trim = true
			return nil
		},
		transform: func(value any, d *ast.Directive) any {
			return trimAll(value)
		},
	})
}

func trimAll(value any) any {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		for i, item := range v {
			v[i] = trimAll(item)
		}
	case Row:
		for key, item := range v {
			v[key] = trimAll(item)
		}
	}
	return value
}
