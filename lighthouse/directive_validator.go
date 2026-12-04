package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @validator validates with the rules of a registered ValidatorClass (Builder.ValidatorClass),
// computed from the arguments: on a field for all its arguments, on an input object or an
// argument for that input's fields. The schema planner resolves the class.
func init() {
	register(&directive{
		name: "validator",
		sdl: `"Provide validation rules through a registered validator class."
directive @validator(class: String) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION | INPUT_OBJECT`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			fallback := Studly(b.site.field.Name) + "Validator"
			v, err := b.s.validatorFor(d, fallback)
			if err != nil {
				return b.errorf("%v", err)
			}
			b.plan.validator = v
			b.plan.hasRules = true
			return nil
		},
	})
}
