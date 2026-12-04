package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @inject adds a value from the request context, such as the signed-in user's id, to the
// arguments: @inject(context: "user.id", name: "user_id").
func init() {
	register(&directive{
		name: "inject",
		sdl: `"Inject a value from the context object into the arguments."
directive @inject(context: String!, name: String!) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			context, _ := dirString(d, "context")
			name, _ := dirString(d, "name")
			if context == "" || name == "" {
				return b.errorf("@inject needs a `context` and a `name`")
			}
			b.plan.injects = append(b.plan.injects, [2]string{context, name})
			return nil
		},
	})
}
