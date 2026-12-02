package turkiye

import "errors"

// Sentinel errors returned by the package. Test for them with errors.Is.
var (
	// ErrProvinceNotFound means no province matches the given name or plate code.
	ErrProvinceNotFound = errors.New("turkiye: province not found")
	// ErrDistrictNotFound means the province has no district of the given name or id.
	ErrDistrictNotFound = errors.New("turkiye: district not found")
	// ErrRegionNotFound means no region matches the given name.
	ErrRegionNotFound = errors.New("turkiye: region not found")
	// ErrInvalidPostalCode means the text is not shaped like a Turkish postal
	// code: five digits whose first two are the plate code of a province.
	ErrInvalidPostalCode = errors.New("turkiye: invalid postal code")
	// ErrInvalidData means the embedded or supplied dataset could not be parsed.
	ErrInvalidData = errors.New("turkiye: invalid dataset")
)
