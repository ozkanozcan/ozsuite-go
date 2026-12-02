package geoip

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// IPGeolocationConfig configures an IPGeolocation driver.
type IPGeolocationConfig struct {
	// Key is the ipgeolocation.io API key. Required. It is sent as the apiKey
	// query parameter and removed from every error.
	Key string
	// URL is the endpoint, EndpointIPGeolocation by default.
	URL string
}

// IPGeolocation is the ipgeolocation.io JSON API.
type IPGeolocation struct {
	base *httpBase
	key  string
}

// NewIPGeolocation validates cfg and builds the driver. The returned error
// wraps ErrInvalidConfig when the key is missing.
func NewIPGeolocation(cfg IPGeolocationConfig, opts ...HTTPOption) (*IPGeolocation, error) {
	if err := requireValue(DriverIPGeolocation, "an API key", cfg.Key); err != nil {
		return nil, err
	}
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointIPGeolocation
	}
	base, err := newHTTPBase(DriverIPGeolocation, endpoint, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &IPGeolocation{base: base, key: cfg.Key}, nil
}

// Name returns "ipgeolocation".
func (d *IPGeolocation) Name() string { return DriverIPGeolocation }

// Locate performs GET {url}?apiKey=...&ip=.... HTTP 404 and 423 (a bogon
// address) are ErrNotFound; other refusals are an *APIError with the
// service's message.
func (d *IPGeolocation) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	query := url.Values{"apiKey": {d.key}, "ip": {ip.String()}}

	status, body, err := d.base.get(ctx, d.base.baseURL+"?"+query.Encode(), nil)
	if err != nil {
		return Location{}, err
	}
	if status == http.StatusNotFound || status == http.StatusLocked {
		return Location{}, notFound(ip)
	}
	if status != http.StatusOK {
		return Location{}, apiError(DriverIPGeolocation, status, body)
	}

	var resp struct {
		IP            string     `json:"ip"`
		ContinentCode string     `json:"continent_code"`
		CountryCode2  string     `json:"country_code2"`
		CountryName   string     `json:"country_name"`
		StateProv     string     `json:"state_prov"`
		StateCode     string     `json:"state_code"`
		City          string     `json:"city"`
		Zipcode       string     `json:"zipcode"`
		Latitude      flexNumber `json:"latitude"`
		Longitude     flexNumber `json:"longitude"`
		TimeZone      struct {
			Name string `json:"name"`
		} `json:"time_zone"`
		Currency struct {
			Code string `json:"code"`
		} `json:"currency"`
	}
	if err := decode(DriverIPGeolocation, status, body, &resp); err != nil {
		return Location{}, err
	}

	loc := Location{
		IP:         firstNonEmpty(resp.IP, ip.String()),
		ISOCode:    clean(resp.CountryCode2),
		Country:    clean(resp.CountryName),
		City:       clean(resp.City),
		State:      stateCode(resp.StateCode),
		StateName:  clean(resp.StateProv),
		PostalCode: clean(resp.Zipcode),
		Lat:        float64(resp.Latitude),
		Lon:        float64(resp.Longitude),
		Timezone:   clean(resp.TimeZone.Name),
		Continent:  clean(resp.ContinentCode),
		Currency:   clean(resp.Currency.Code),
		Driver:     DriverIPGeolocation,
	}
	if loc.Currency == "" {
		loc.Currency = CurrencyForCountry(loc.ISOCode)
	}

	if !loc.IsKnown() {
		return Location{}, notFound(ip)
	}

	return loc, nil
}

// stateCode turns ISO 3166-2 codes such as "US-CA" into "CA".
func stateCode(code string) string {
	code = clean(code)
	if _, after, ok := strings.Cut(code, "-"); ok {
		return after
	}

	return code
}

// flexNumber decodes a JSON number or a numeric string, as ipgeolocation.io
// sends coordinates as strings. Anything else decodes to zero.
type flexNumber float64

// UnmarshalJSON implements json.Unmarshaler.
func (n *flexNumber) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if value, err := strconv.ParseFloat(text, 64); err == nil {
		*n = flexNumber(value)
	}

	return nil
}
