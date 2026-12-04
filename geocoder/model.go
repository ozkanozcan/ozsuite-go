package geocoder

import (
	"fmt"
	"math"
	"sort"
)

// Coordinates is a WGS84 position.
type Coordinates struct {
	// Latitude in degrees, -90 to 90.
	Latitude float64 `json:"latitude"`
	// Longitude in degrees, -180 to 180.
	Longitude float64 `json:"longitude"`
}

// NewCoordinates validates a position. The error wraps ErrInvalidArgument.
func NewCoordinates(latitude, longitude float64) (Coordinates, error) {
	if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < -90 || latitude > 90 {
		return Coordinates{}, fmt.Errorf("%w: latitude %v must be between -90 and 90", ErrInvalidArgument, latitude)
	}
	if math.IsNaN(longitude) || math.IsInf(longitude, 0) || longitude < -180 || longitude > 180 {
		return Coordinates{}, fmt.Errorf("%w: longitude %v must be between -180 and 180", ErrInvalidArgument, longitude)
	}

	return Coordinates{Latitude: latitude, Longitude: longitude}, nil
}

// Bounds is a bounding box.
type Bounds struct {
	// South is the southern latitude.
	South float64 `json:"south"`
	// West is the western longitude.
	West float64 `json:"west"`
	// North is the northern latitude.
	North float64 `json:"north"`
	// East is the eastern longitude.
	East float64 `json:"east"`
}

// AdminLevel is one administrative level of an address (state, county, ...).
// Level 1 is the largest below the country.
type AdminLevel struct {
	// Level starts at 1.
	Level int `json:"level"`
	// Name is the name, for example California.
	Name string `json:"name"`
	// Code is the short code, for example CA. It may be empty.
	Code string `json:"code,omitempty"`
}

// Address is one geocoding result. Every part is optional because providers
// return different amounts of detail. It is the counterpart of the
// Geocoder\Model\Address class of the PHP library.
type Address struct {
	// ProvidedBy is the name of the provider that produced the result.
	ProvidedBy string `json:"provided_by,omitempty"`
	// Coordinates is the position, nil when the provider returned none.
	Coordinates *Coordinates `json:"coordinates,omitempty"`
	// Bounds is the bounding box of the result.
	Bounds *Bounds `json:"bounds,omitempty"`
	// StreetNumber is the house number.
	StreetNumber string `json:"street_number,omitempty"`
	// StreetName is the street name.
	StreetName string `json:"street_name,omitempty"`
	// SubLocality is the neighbourhood, district or similar part of the locality.
	SubLocality string `json:"sub_locality,omitempty"`
	// Locality is the city, town or village.
	Locality string `json:"locality,omitempty"`
	// PostalCode is the postal code.
	PostalCode string `json:"postal_code,omitempty"`
	// AdminLevels are the administrative levels, smallest level number first.
	AdminLevels []AdminLevel `json:"admin_levels,omitempty"`
	// Country is the country name.
	Country string `json:"country,omitempty"`
	// CountryCode is ISO 3166-1 alpha-2, except for HERE which returns alpha-3.
	CountryCode string `json:"country_code,omitempty"`
	// Timezone is the IANA time zone, when the provider returns one.
	Timezone string `json:"timezone,omitempty"`
	// FormattedAddress is the provider's human readable address.
	FormattedAddress string `json:"formatted_address,omitempty"`
	// ID is the provider's identifier of the place, such as the Google place id.
	ID string `json:"id,omitempty"`
}

// Latitude returns the latitude and whether the address has coordinates.
func (a Address) Latitude() (float64, bool) {
	if a.Coordinates == nil {
		return 0, false
	}

	return a.Coordinates.Latitude, true
}

// Longitude returns the longitude and whether the address has coordinates.
func (a Address) Longitude() (float64, bool) {
	if a.Coordinates == nil {
		return 0, false
	}

	return a.Coordinates.Longitude, true
}

// AdminLevel returns the administrative level with this number.
func (a Address) AdminLevel(level int) (AdminLevel, bool) {
	for _, l := range a.AdminLevels {
		if l.Level == level {
			return l, true
		}
	}

	return AdminLevel{}, false
}

// AddAdminLevel adds an administrative level, ignoring an empty name; levels
// stay sorted. It is meant for custom providers.
func (a *Address) AddAdminLevel(level int, name, code string) {
	if name == "" {
		return
	}
	a.AdminLevels = append(a.AdminLevels, AdminLevel{Level: level, Name: name, Code: code})
	sort.SliceStable(a.AdminLevels, func(i, j int) bool { return a.AdminLevels[i].Level < a.AdminLevels[j].Level })
}
