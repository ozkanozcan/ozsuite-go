package slug

import (
	"context"

	core "github.com/ozkanozcan/ozsuite-go/slug"
	"go.laravel.com/validation"
)

// Format is a validation rule for a slug the way this package builds them:
// words joined by single separators, no leading or trailing separator, only
// the characters the application's options allow (lowercase ASCII letters and
// digits by default), and not one of the reserved slugs. It reads the
// application's slug settings, so it follows SLUG_SEPARATOR, SLUG_LOWERCASE,
// SLUG_TRANSLITERATE and SLUG_RESERVED. Without the package installed the
// defaults apply.
//
// Like the framework's own optional rules it accepts an empty value: combine
// it with rule.Required when the field is mandatory, and with
// model.Unique for uniqueness:
//
//	rule.Field(&f.Slug, rule.Required, rule.Max(100), slug.Format{}, model.Unique[Post]())
type Format struct{}

// Validate implements validation.Rule.
func (Format) Validate(ctx context.Context, field validation.Field) error {
	value := field.String()
	if value == "" {
		return nil
	}
	s, err := core.New(settingsFrom(ctx).Options)
	if err != nil {
		return err
	}
	if !s.IsValid(value) {
		return field.Fail("The :attribute must be a valid slug.")
	}
	if s.IsReserved(value) {
		return field.Fail("The :attribute is reserved.")
	}
	return nil
}
