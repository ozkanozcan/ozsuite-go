package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @event dispatches an event through Config.Events with the resolved value after the field
// resolved, once per parent.
func init() {
	register(&directive{
		name: "event",
		sdl: `"Dispatch an event after the resolution of a field. The event receives the resolved value of the field."
directive @event(dispatch: String!) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name, _ := dirString(d, "dispatch")
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				values, errs := next(c)
				dispatch := c.e.s.cfg.Events
				if dispatch == nil {
					return values, errs
				}
				for i, value := range values {
					if errs != nil && errs[i] != nil {
						continue
					}
					if err := dispatch(c.ctx, name, value); err != nil {
						if errs == nil {
							errs = make([]error, len(values))
						}
						errs[i] = err
					}
				}
				return values, errs
			})
			return nil
		},
	})
}
