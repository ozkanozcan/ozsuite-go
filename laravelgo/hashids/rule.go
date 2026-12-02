package hashids

import (
	"context"

	"go.laravel.com/validation"
)

// Valid is a validation rule: the field must be a Hashids id that decodes to
// exactly one number on the named connection. Like Laravel's own optional rules
// it accepts an empty value; combine it with rule.Required when the field is
// mandatory.
//
//	rule.Field(&f.Post, rule.Required, hashids.Valid{})
//
// The rule needs the package installed; like [From] it panics otherwise.
type Valid struct {
	// Connection names the connection. Empty means the default connection.
	Connection string
}

// Validate implements validation.Rule.
func (r Valid) Validate(ctx context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}

	conn, err := From(ctx).Connection(r.Connection)
	if err != nil {
		return err // a misconfigured connection is not a validation failure
	}
	if _, err := conn.DecodeOne(field.String()); err != nil {
		return field.Fail("The :attribute must be a valid id.")
	}

	return nil
}
