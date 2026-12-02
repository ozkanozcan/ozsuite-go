package geoip

import (
	"net/http"
	"strconv"
	"strings"
)

// LocationFromCloudflare builds a Location from the visitor location headers
// Cloudflare adds to requests (CF-IPCountry, CF-IPCity, CF-Region,
// CF-Region-Code, CF-Postal-Code, CF-IPLatitude, CF-IPLongitude, CF-Timezone
// and CF-IPContinent). The city, region, postal code, coordinates, time zone
// and continent headers exist only when "Add visitor location headers" is
// enabled in the Cloudflare dashboard; the country header is always sent.
//
// It returns false when there is no usable country or city: no header at all,
// "XX" (unknown) or "T1" (Tor) as the only country.
//
// SECURITY: any client can send these headers. Trust them only when every
// request really passes through Cloudflare and your origin rejects direct
// connections, otherwise a visitor can choose their own location.
func LocationFromCloudflare(h http.Header, ip string) (Location, bool) {
	country := strings.ToUpper(clean(h.Get("CF-IPCountry")))
	if country == "XX" || country == "T1" || len(country) != 2 {
		country = ""
	}

	loc := Location{
		IP:         clean(ip),
		ISOCode:    country,
		City:       clean(h.Get("CF-IPCity")),
		State:      clean(h.Get("CF-Region-Code")),
		StateName:  clean(h.Get("CF-Region")),
		PostalCode: clean(h.Get("CF-Postal-Code")),
		Timezone:   clean(h.Get("CF-Timezone")),
		Continent:  strings.ToUpper(clean(h.Get("CF-IPContinent"))),
		Driver:     DriverCloudflare,
	}
	loc.Lat, _ = strconv.ParseFloat(clean(h.Get("CF-IPLatitude")), 64)
	loc.Lon, _ = strconv.ParseFloat(clean(h.Get("CF-IPLongitude")), 64)
	loc.Currency = CurrencyForCountry(country)

	if loc.ISOCode == "" && loc.City == "" {
		return Location{}, false
	}

	return loc, true
}
