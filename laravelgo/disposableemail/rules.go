package disposableemail

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

const message = "The :attribute must not be a disposable email address."

// Indisposable is a validation rule that rejects an email address on a
// disposable domain. Like the framework's own optional rules it accepts an empty
// value: combine it with rule.Required when the field is mandatory. A value
// that is not an email address fails with the standard email message, so the
// rule also works without rule.Email.
//
//	rule.Field(&f.Email, rule.Required, rule.Email, disposableemail.Indisposable{})
//	rule.Field(&f.Email, rule.Required, disposableemail.Indisposable{MX: true})
//
// The rule reads the installed package's checker (list, whitelist, blacklist,
// subdomain setting). Without the package installed, the bundled list with
// default settings is used.
type Indisposable struct {
	// MX also looks up the domain's MX records and rejects the address when a
	// mail server is a listed domain. It does a live DNS lookup during
	// validation, so leave it off where validation must stay offline.
	MX bool
}

// Validate implements validation.Rule.
func (r Indisposable) Validate(ctx context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	if err := rule.Email.Validate(ctx, field); err != nil {
		return err
	}
	if checkerFrom(ctx).Check(ctx, field.String(), r.MX) {
		return field.Fail(message)
	}

	return nil
}

// checkerFrom returns the installed checker, or the bundled default when the
// package is not installed or ctx has no application.
func checkerFrom(ctx context.Context) (checker *Checker) {
	defer func() {
		if recover() != nil {
			checker = fallback()
		}
	}()

	return From(ctx)
}
