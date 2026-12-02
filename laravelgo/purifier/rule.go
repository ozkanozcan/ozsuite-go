package purifier

import (
	"context"

	"go.laravel.com/validation"
)

// NoHTML is a validation rule: the field must not contain HTML markup. Plain
// text with characters such as "<", ">" and "&" is fine ("Tom & Jerry",
// "1 < 2"); tags, comments and doctypes are not. Like Laravel's own optional
// rules it accepts an empty value; combine it with rule.Required when the
// field is mandatory.
//
//	rule.Field(&f.Name, rule.Required, purifier.NoHTML{})
//
// The rule needs the package installed; like [From] it panics otherwise.
type NoHTML struct{}

// Validate implements validation.Rule.
func (NoHTML) Validate(ctx context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	if From(ctx).ContainsMarkup(field.String()) {
		return field.Fail("The :attribute must not contain HTML.")
	}

	return nil
}
