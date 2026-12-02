// Package turkiye is the Laravel Go adapter of the turkiye core module
// (github.com/ozkanozcan/ozsuite-go/turkiye): Turkish provinces (il) and
// districts (ilçe) as an application service, plus validation rules.
//
// It is a community package, not an official Laravel package.
package turkiye

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/turkiye"
	laravel "go.laravel.com"
)

// Types of the core module, re-exported so applications import only this
// package. The core Province type is not aliased because Province is the
// validation rule; refer to it as core.Province when you need to name it.
type (
	// Dataset is the immutable province and district data.
	Dataset = core.Dataset
	// District is a district of a province.
	District = core.District
	// Region is a geographical region.
	Region = core.Region
)

// Sentinel errors of the core module.
var (
	// ErrProvinceNotFound means no province matches.
	ErrProvinceNotFound = core.ErrProvinceNotFound
	// ErrDistrictNotFound means no district matches.
	ErrDistrictNotFound = core.ErrDistrictNotFound
	// ErrRegionNotFound means no region matches.
	ErrRegionNotFound = core.ErrRegionNotFound
	// ErrInvalidPostalCode means a malformed postal code.
	ErrInvalidPostalCode = core.ErrInvalidPostalCode
)

// Service is the value Register adds to the application's services. Use From
// to reach the dataset instead of using it directly.
type Service struct {
	// Dataset is the loaded province and district data.
	Dataset *core.Dataset
}

// Package installs the dataset as a service. Add it to
// laravel.Options.Packages.
type Package struct{}

// New returns the package.
func New() *Package { return &Package{} }

// Register loads the embedded dataset and registers it as a service. It is
// idempotent and reads no environment variables. A dataset that fails to parse
// stops the application from starting.
func (*Package) Register(app *laravel.Registrar) error {
	ds, err := core.Load()
	if err != nil {
		return fmt.Errorf("turkiye: %w", err)
	}
	app.Services(&Service{Dataset: ds})
	return nil
}

// From returns the dataset installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *core.Dataset {
	return laravel.ServicesOf[*Service](ctx).Dataset
}
