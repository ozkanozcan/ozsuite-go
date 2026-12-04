package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @method computes the field with a registered Go function of the parent type (Builder.Method).
func init() {
	register(&directive{
		name: "method",
		sdl: `"Resolve a field by calling a method on the parent object."
directive @method(name: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name := dirStringOr(d, "name", b.site.field.Name)
			fn, ok := b.s.methods[b.site.typ.Name+"."+name]
			if !ok {
				fn, ok = b.s.methods[b.s.modelForType(b.site.typ.Name).name+"."+name]
			}
			if !ok {
				return b.errorf("no method [%s] is registered for the type [%s]", name, b.site.typ.Name)
			}
			return b.setResolver("method", func(c *fieldCall) ([]any, []error) {
				return c.each(func(root any) (any, error) { return fn(c.ctx, root, c.args) })
			})
		},
	})
}
