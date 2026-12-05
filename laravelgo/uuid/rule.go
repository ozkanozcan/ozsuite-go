package uuid

import (
	"context"
	"slices"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/uuid"
	"go.laravel.com/validation"
)

// Valid is a validation rule: the field must be a UUID in the 8-4-4-4-12 form,
// optionally of given versions and optionally not the nil UUID. Like the PHP
// package's Uuid::validate it checks the format and the version nibble, not
// the variant bits, so any UUID this package or another library produced
// passes. Laravel's own `uuid` rule also exists; use this one to restrict the
// version, which the PHP package does with Str::uuidVersion().
//
// Like the framework's own optional rules it accepts an empty value: combine it
// with rule.Required when the field is mandatory.
//
//	rule.Field(&f.ID, rule.Required, uuid.Valid{})
//	rule.Field(&f.Token, uuid.Valid{Versions: []int{4}})
//	rule.Field(&f.Parent, uuid.Valid{Versions: []int{6, 7}, NotNil: true})
type Valid struct {
	// Versions limits the accepted versions. Empty accepts every version.
	Versions []int
	// NotNil rejects the nil UUID.
	NotNil bool
}

// Validate implements validation.Rule.
func (r Valid) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}

	text := field.String()
	if !core.Validate(text) {
		return field.Fail("The :attribute must be a valid UUID.")
	}
	id := core.MustParse(text)
	if r.NotNil && id.IsNil() {
		return field.Fail("The :attribute must not be the nil UUID.")
	}
	if len(r.Versions) > 0 && !slices.Contains(r.Versions, id.Version()) {
		names := make([]string, len(r.Versions))
		for i, v := range r.Versions {
			names[i] = strconv.Itoa(v)
		}

		return field.Fail("The :attribute must be a UUID of version " + strings.Join(names, ", ") + ".")
	}

	return nil
}
