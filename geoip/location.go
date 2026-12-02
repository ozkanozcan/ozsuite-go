package geoip

import (
	"strings"
)

// Location is where an IP address is, as far as a driver knows. It mirrors
// the location object of torann/geoip. Empty strings and zero coordinates mean
// "unknown". It round-trips through JSON, which the caches rely on.
type Location struct {
	// IP is the address that was looked up.
	IP string `json:"ip"`
	// ISOCode is the ISO 3166-1 alpha-2 country code, such as "GB".
	ISOCode string `json:"iso_code"`
	// Country is the country name.
	Country string `json:"country"`
	// City is the city name.
	City string `json:"city"`
	// State is the region code, such as "ENG".
	State string `json:"state"`
	// StateName is the region name, such as "England".
	StateName string `json:"state_name"`
	// PostalCode is the postal or ZIP code.
	PostalCode string `json:"postal_code"`
	// Lat is the latitude in degrees.
	Lat float64 `json:"lat"`
	// Lon is the longitude in degrees.
	Lon float64 `json:"lon"`
	// Timezone is the IANA time zone, such as "Europe/London".
	Timezone string `json:"timezone"`
	// Continent is the continent code, such as "EU".
	Continent string `json:"continent"`
	// Currency is the ISO 4217 currency code, when the driver sent one or the
	// country is known.
	Currency string `json:"currency"`
	// Default is true when this is the configured default location and not
	// a real lookup result.
	Default bool `json:"default"`
	// Driver is the name of the driver that answered. Empty for the default
	// location.
	Driver string `json:"driver,omitempty"`
}

// DefaultLocation returns the built-in default location, New Haven,
// Connecticut, the same default as torann/geoip. Its IP is empty and Default
// is true.
func DefaultLocation() Location {
	return Location{
		ISOCode:    "US",
		Country:    "United States",
		City:       "New Haven",
		State:      "CT",
		StateName:  "Connecticut",
		PostalCode: "06510",
		Lat:        41.31,
		Lon:        -72.92,
		Timezone:   "America/New_York",
		Continent:  "NA",
		Currency:   "USD",
		Default:    true,
	}
}

// HasCoordinates reports whether Lat or Lon is set. The point (0, 0) is
// treated as "unknown".
func (l Location) HasCoordinates() bool { return l.Lat != 0 || l.Lon != 0 }

// IsKnown reports whether the location holds anything useful: a country, a
// city or coordinates.
func (l Location) IsKnown() bool {
	return l.ISOCode != "" || l.Country != "" || l.City != "" || l.HasCoordinates()
}

// String returns "City, State, Country" without the empty parts, or the IP
// address when nothing is known.
func (l Location) String() string {
	parts := make([]string, 0, 3)
	for _, part := range []string{l.City, l.StateName, l.Country} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return l.IP
	}

	return strings.Join(parts, ", ")
}

// ToMap returns the location as a map with the JSON keys, the counterpart of
// toArray() in the PHP packages.
func (l Location) ToMap() map[string]any {
	m := map[string]any{
		"ip":          l.IP,
		"iso_code":    l.ISOCode,
		"country":     l.Country,
		"city":        l.City,
		"state":       l.State,
		"state_name":  l.StateName,
		"postal_code": l.PostalCode,
		"lat":         l.Lat,
		"lon":         l.Lon,
		"timezone":    l.Timezone,
		"continent":   l.Continent,
		"currency":    l.Currency,
		"default":     l.Default,
	}
	if l.Driver != "" {
		m["driver"] = l.Driver
	}

	return m
}

// clean trims the text fields a driver filled in.
func clean(s string) string { return strings.TrimSpace(s) }
