package barcode

import (
	"context"
	"errors"

	core "github.com/ozkanozcan/ozsuite-go/barcode"
	"go.laravel.com/validation"
)

// Valid is a validation rule: the field must be data the barcode Type can
// encode, including a correct check digit when one is given. It uses the core
// encoder directly, so it works with validation.Validate in any context. Like
// Laravel's own optional rules it accepts an empty value: combine it with
// rule.Required when the field is mandatory.
//
//	rule.Field(&f.EAN, rule.Required, barcode.Valid{Type: barcode.EAN13})
//
// A Valid without a supported Type is a programming error: validation stops
// with an error wrapping [ErrUnsupportedType] instead of failing the field.
type Valid struct {
	// Type is the barcode type the value must be valid for.
	Type Type
}

// Validate implements validation.Rule.
func (v Valid) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}

	err := core.Validate(v.Type, field.String())
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, ErrInvalidData):
		return err
	}

	// The reason names the offending character or check digit. A message from
	// the underlying library is left out: it can quote the value.
	var de *core.DataError
	if errors.As(err, &de) && de.Err == nil {
		return field.Fail("The :attribute must be valid " + string(v.Type) + " barcode data: " + de.Reason + ".")
	}

	return field.Fail("The :attribute must be valid " + string(v.Type) + " barcode data.")
}
