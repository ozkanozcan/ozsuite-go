package turkiye

import (
	"context"

	core "github.com/ozkanozcan/ozsuite-go/turkiye"
	"go.laravel.com/validation"
)

// The rules below use the embedded dataset directly, so they work with
// validation.Validate in any context, with or without the package installed.
// Like Laravel's own optional rules they accept an empty value: combine them
// with rule.Required when the field is mandatory.

func dataset() *core.Dataset {
	ds, _ := core.Load() // the embedded data is checked by the core tests
	return ds
}

// Province validates that the field is the name or plate code of a province.
// Case and accents are ignored: "istanbul", "İSTANBUL", "34", "06" and the
// number 34 all pass.
type Province struct{}

// Validate implements validation.Rule.
func (Province) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	if _, err := dataset().FindProvince(field.String()); err != nil {
		return field.Fail("The :attribute must be a province of Türkiye.")
	}
	return nil
}

// PlateCode validates that the field is a province plate code from 1 to 81,
// given as the number 34 or the text "34" or "06".
type PlateCode struct{}

// Validate implements validation.Rule.
func (PlateCode) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	s := field.String()
	if len(s) == 0 || len(s) > 2 || !digits(s) {
		return field.Fail("The :attribute must be a plate code from 1 to 81.")
	}
	if _, err := dataset().FindProvince(s); err != nil {
		return field.Fail("The :attribute must be a plate code from 1 to 81.")
	}
	return nil
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// DistrictOf validates that the field is a district of the province named by
// another input field (a province name or plate code). Case and accents are
// ignored. When the province field is empty or not a known province the rule
// passes: the province field's own rules report that.
type DistrictOf struct {
	// ProvinceField is the path of the sibling field holding the province, as
	// given to validation.Field.Other, for example "province".
	ProvinceField string
}

// Validate implements validation.Rule.
func (r DistrictOf) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	other := field.Other(r.ProvinceField)
	if other.Empty() {
		return nil
	}
	ds := dataset()
	province, err := ds.FindProvince(other.String())
	if err != nil {
		return nil
	}
	if _, err := ds.FindDistrict(province.ID, field.String()); err != nil {
		return field.Fail("The :attribute is not a district of the selected province.")
	}
	return nil
}

// PostalCode validates a Turkish postal code: five digits whose first two are
// the plate code of a province (01 to 81). It checks structure only. When
// ProvinceField is set, the code must also belong to the province named by that
// sibling field; an empty or unknown province is left to that field's rules.
type PostalCode struct {
	// ProvinceField is the optional path of the sibling province field.
	ProvinceField string
}

// Validate implements validation.Rule.
func (r PostalCode) Validate(_ context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	code := field.String()
	if !core.IsValidPostalCode(code) {
		return field.Fail("The :attribute must be a Turkish postal code: five digits starting with the plate code of a province.")
	}
	if r.ProvinceField == "" {
		return nil
	}
	other := field.Other(r.ProvinceField)
	if other.Empty() {
		return nil
	}
	ds := dataset()
	if _, err := ds.FindProvince(other.String()); err != nil {
		return nil
	}
	if !ds.PostalCodeMatchesProvince(code, other.String()) {
		return field.Fail("The :attribute does not belong to the selected province.")
	}
	return nil
}
