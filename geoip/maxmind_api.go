package geoip

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
)

// MaxMindAPIConfig configures a MaxMindAPI.
type MaxMindAPIConfig struct {
	// AccountID is the MaxMind account ID. Required.
	AccountID string
	// LicenseKey is the MaxMind license key. Required. It is sent only in the
	// Authorization header and is never part of an error or log line.
	LicenseKey string
	// Locale is the language of place names (en by default), see the Locale
	// constants.
	Locale string
	// URL is the city endpoint: EndpointMaxMindGeoLite (default) or
	// EndpointMaxMindPaid.
	URL string
}

// MaxMindAPI is the MaxMind GeoIP web service, a City lookup with HTTP Basic
// authentication (account ID as user name, license key as password).
type MaxMindAPI struct {
	base       *httpBase
	accountID  string
	licenseKey string
	locale     string
}

// NewMaxMindAPI validates cfg and builds the driver. The returned error wraps
// ErrInvalidConfig for a missing account ID or license key, an unknown locale
// or a bad URL.
func NewMaxMindAPI(cfg MaxMindAPIConfig, opts ...HTTPOption) (*MaxMindAPI, error) {
	if err := requireValue(DriverMaxMindAPI, "an account ID", cfg.AccountID); err != nil {
		return nil, err
	}
	if err := requireValue(DriverMaxMindAPI, "a license key", cfg.LicenseKey); err != nil {
		return nil, err
	}
	locale, err := validateLocale(cfg.Locale)
	if err != nil {
		return nil, err
	}
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointMaxMindGeoLite
	}
	base, err := newHTTPBase(DriverMaxMindAPI, endpoint, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &MaxMindAPI{base: base, accountID: cfg.AccountID, licenseKey: cfg.LicenseKey, locale: locale}, nil
}

// Name returns "maxmind_api".
func (d *MaxMindAPI) Name() string { return DriverMaxMindAPI }

// Locate performs GET {url}/{ip}. HTTP 404 and the codes IP_ADDRESS_NOT_FOUND
// and IP_ADDRESS_RESERVED mean "unknown" (ErrNotFound); any other refusal is
// an *APIError carrying MaxMind's code, such as AUTHORIZATION_INVALID or
// OUT_OF_QUERIES.
func (d *MaxMindAPI) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	status, body, err := d.base.get(ctx, d.base.baseURL+"/"+url.PathEscape(ip.String()), func(r *http.Request) {
		r.SetBasicAuth(d.accountID, d.licenseKey)
	})
	if err != nil {
		return Location{}, err
	}

	if status != http.StatusOK {
		apiErr := apiError(DriverMaxMindAPI, status, body)
		if status == http.StatusNotFound || apiErr.Code == "IP_ADDRESS_NOT_FOUND" || apiErr.Code == "IP_ADDRESS_RESERVED" {
			return Location{}, notFound(ip)
		}

		return Location{}, apiErr
	}

	var resp struct {
		City struct {
			Names map[string]string `json:"names"`
		} `json:"city"`
		Continent struct {
			Code string `json:"code"`
		} `json:"continent"`
		Country struct {
			ISOCode string            `json:"iso_code"`
			Names   map[string]string `json:"names"`
		} `json:"country"`
		Location struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			TimeZone  string  `json:"time_zone"`
		} `json:"location"`
		Postal struct {
			Code string `json:"code"`
		} `json:"postal"`
		Subdivisions []struct {
			ISOCode string            `json:"iso_code"`
			Names   map[string]string `json:"names"`
		} `json:"subdivisions"`
		Traits struct {
			IPAddress string `json:"ip_address"`
		} `json:"traits"`
	}
	if err := decode(DriverMaxMindAPI, status, body, &resp); err != nil {
		return Location{}, err
	}

	loc := Location{
		IP:         firstNonEmpty(resp.Traits.IPAddress, ip.String()),
		ISOCode:    clean(resp.Country.ISOCode),
		Country:    pickName(resp.Country.Names, d.locale),
		City:       pickName(resp.City.Names, d.locale),
		PostalCode: clean(resp.Postal.Code),
		Lat:        resp.Location.Latitude,
		Lon:        resp.Location.Longitude,
		Timezone:   clean(resp.Location.TimeZone),
		Continent:  clean(resp.Continent.Code),
		Driver:     DriverMaxMindAPI,
	}
	if len(resp.Subdivisions) > 0 {
		loc.State = clean(resp.Subdivisions[0].ISOCode)
		loc.StateName = pickName(resp.Subdivisions[0].Names, d.locale)
	}
	loc.Currency = CurrencyForCountry(loc.ISOCode)

	if !loc.IsKnown() {
		return Location{}, notFound(ip)
	}

	return loc, nil
}

// pickName returns the name in locale, or English.
func pickName(names map[string]string, locale string) string {
	if name := clean(names[locale]); name != "" {
		return name
	}

	return clean(names[LocaleEnglish])
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = clean(v); v != "" {
			return v
		}
	}

	return ""
}
