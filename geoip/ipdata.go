package geoip

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
)

// IPDataConfig configures an IPData driver.
type IPDataConfig struct {
	// Key is the ipdata.co API key. Required. It is sent as the api-key query
	// parameter and removed from every error.
	Key string
	// URL is the base URL, EndpointIPData by default.
	URL string
}

// IPData is the ipdata.co JSON API.
type IPData struct {
	base *httpBase
	key  string
}

// NewIPData validates cfg and builds the driver. The returned error wraps
// ErrInvalidConfig when the key is missing.
func NewIPData(cfg IPDataConfig, opts ...HTTPOption) (*IPData, error) {
	if err := requireValue(DriverIPData, "an API key", cfg.Key); err != nil {
		return nil, err
	}
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointIPData
	}
	base, err := newHTTPBase(DriverIPData, endpoint, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &IPData{base: base, key: cfg.Key}, nil
}

// Name returns "ipdata".
func (d *IPData) Name() string { return DriverIPData }

// Locate performs GET {url}/{ip}?api-key=.... HTTP 404 is ErrNotFound; other
// refusals are an *APIError with the service's message.
func (d *IPData) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	rawURL := d.base.baseURL + "/" + url.PathEscape(ip.String()) + "?" + url.Values{"api-key": {d.key}}.Encode()

	status, body, err := d.base.get(ctx, rawURL, nil)
	if err != nil {
		return Location{}, err
	}
	if status == http.StatusNotFound {
		return Location{}, notFound(ip)
	}
	if status != http.StatusOK {
		return Location{}, apiError(DriverIPData, status, body)
	}

	var resp struct {
		IP            string  `json:"ip"`
		City          string  `json:"city"`
		Region        string  `json:"region"`
		RegionCode    string  `json:"region_code"`
		CountryName   string  `json:"country_name"`
		CountryCode   string  `json:"country_code"`
		ContinentCode string  `json:"continent_code"`
		Latitude      float64 `json:"latitude"`
		Longitude     float64 `json:"longitude"`
		Postal        string  `json:"postal"`
		TimeZone      struct {
			Name string `json:"name"`
		} `json:"time_zone"`
		Currency struct {
			Code string `json:"code"`
		} `json:"currency"`
	}
	if err := decode(DriverIPData, status, body, &resp); err != nil {
		return Location{}, err
	}

	loc := Location{
		IP:         firstNonEmpty(resp.IP, ip.String()),
		ISOCode:    clean(resp.CountryCode),
		Country:    clean(resp.CountryName),
		City:       clean(resp.City),
		State:      clean(resp.RegionCode),
		StateName:  clean(resp.Region),
		PostalCode: clean(resp.Postal),
		Lat:        resp.Latitude,
		Lon:        resp.Longitude,
		Timezone:   clean(resp.TimeZone.Name),
		Continent:  clean(resp.ContinentCode),
		Currency:   clean(resp.Currency.Code),
		Driver:     DriverIPData,
	}
	if loc.Currency == "" {
		loc.Currency = CurrencyForCountry(loc.ISOCode)
	}

	if !loc.IsKnown() {
		return Location{}, notFound(ip)
	}

	return loc, nil
}
