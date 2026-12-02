package holidays

import (
	"errors"
	"fmt"
)

// Sentinel errors, for errors.Is. The typed errors below wrap them and carry
// the details.
var (
	// ErrUnknownCountry means the country code is not one of the supported
	// ISO 3166-1 alpha-2 codes.
	ErrUnknownCountry = errors.New("holidays: unknown or unsupported country")
	// ErrUnknownRegion means the region code is not defined for the country.
	ErrUnknownRegion = errors.New("holidays: unknown region")
	// ErrYearOutOfRange means the year is outside the range the country's
	// rules (or its embedded date table) cover.
	ErrYearOutOfRange = errors.New("holidays: year out of range")
	// ErrInvalidWeekend means a weekend specification could not be parsed or
	// would make every day of the week a weekend day.
	ErrInvalidWeekend = errors.New("holidays: invalid weekend")
)

// UnknownCountryError is returned for a country code that is not supported.
// It matches ErrUnknownCountry.
type UnknownCountryError struct {
	// Code is the code that was asked for.
	Code string
}

// Error implements error.
func (e *UnknownCountryError) Error() string {
	return fmt.Sprintf("holidays: unknown or unsupported country %q", e.Code)
}

// Unwrap returns ErrUnknownCountry.
func (e *UnknownCountryError) Unwrap() error { return ErrUnknownCountry }

// UnknownRegionError is returned for a region the country does not define. It
// matches ErrUnknownRegion.
type UnknownRegionError struct {
	// Country is the country's ISO code.
	Country string
	// Region is the region code that was asked for.
	Region string
}

// Error implements error.
func (e *UnknownRegionError) Error() string {
	return fmt.Sprintf("holidays: unknown region %q for country %q", e.Region, e.Country)
}

// Unwrap returns ErrUnknownRegion.
func (e *UnknownRegionError) Unwrap() error { return ErrUnknownRegion }

// YearOutOfRangeError is returned for a year the country cannot compute. It
// matches ErrYearOutOfRange.
type YearOutOfRangeError struct {
	// Country is the country's ISO code.
	Country string
	// Year is the year that was asked for.
	Year int
	// Min is the first supported year.
	Min int
	// Max is the last supported year.
	Max int
}

// Error implements error.
func (e *YearOutOfRangeError) Error() string {
	return fmt.Sprintf("holidays: holidays for %q are available for %d to %d; %d is outside that range",
		e.Country, e.Min, e.Max, e.Year)
}

// Unwrap returns ErrYearOutOfRange.
func (e *YearOutOfRangeError) Unwrap() error { return ErrYearOutOfRange }

// InvalidWeekendError is returned for a weekend that cannot be used. It
// matches ErrInvalidWeekend.
type InvalidWeekendError struct {
	// Value is the offending specification.
	Value string
}

// Error implements error.
func (e *InvalidWeekendError) Error() string {
	return fmt.Sprintf("holidays: invalid weekend %q: use day names such as \"sat,sun\" or \"fri,sat\", and leave at least one working day", e.Value)
}

// Unwrap returns ErrInvalidWeekend.
func (e *InvalidWeekendError) Unwrap() error { return ErrInvalidWeekend }
