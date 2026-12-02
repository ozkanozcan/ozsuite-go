package geoip

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
)

const ipAPIFields = "status,message,country,countryCode,region,regionName,city,zip,lat,lon,timezone,currency,query"

// IPAPIConfig configures an IPAPI driver.
type IPAPIConfig struct {
	// Key is the ip-api.com key of a paid plan. Optional. It is sent as the
	// key query parameter and removed from every error.
	Key string
	// URL is the endpoint: EndpointIPAPI (free, HTTP only, not for commercial
	// use) by default. Paid plans use https://pro.ip-api.com/json.
	URL string
}

// IPAPI is the ip-api.com JSON API.
type IPAPI struct {
	base *httpBase
	key  string
}

// NewIPAPI validates cfg and builds the driver.
func NewIPAPI(cfg IPAPIConfig, opts ...HTTPOption) (*IPAPI, error) {
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointIPAPI
	}
	base, err := newHTTPBase(DriverIPAPI, endpoint, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &IPAPI{base: base, key: cfg.Key}, nil
}

// Name returns "ip_api".
func (d *IPAPI) Name() string { return DriverIPAPI }

// Locate performs GET {url}/{ip}?fields=.... A body with status "fail" is an
// *APIError with the service's message, except for the private and reserved
// range messages, which are ErrNotFound.
func (d *IPAPI) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	query := url.Values{"fields": {ipAPIFields}}
	if d.key != "" {
		query.Set("key", d.key)
	}

	status, body, err := d.base.get(ctx, d.base.baseURL+"/"+url.PathEscape(ip.String())+"?"+query.Encode(), nil)
	if err != nil {
		return Location{}, err
	}
	if status != http.StatusOK {
		return Location{}, apiError(DriverIPAPI, status, body)
	}

	var resp struct {
		Status      string  `json:"status"`
		Message     string  `json:"message"`
		Country     string  `json:"country"`
		CountryCode string  `json:"countryCode"`
		Region      string  `json:"region"`
		RegionName  string  `json:"regionName"`
		City        string  `json:"city"`
		Zip         string  `json:"zip"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
		Timezone    string  `json:"timezone"`
		Currency    string  `json:"currency"`
		Query       string  `json:"query"`
	}
	if err := decode(DriverIPAPI, status, body, &resp); err != nil {
		return Location{}, err
	}

	if resp.Status != "success" {
		switch resp.Message {
		case "private range", "reserved range":
			return Location{}, notFound(ip)
		}

		return Location{}, &APIError{Driver: DriverIPAPI, StatusCode: status, Message: firstNonEmpty(resp.Message, "lookup failed")}
	}

	loc := Location{
		IP:         firstNonEmpty(resp.Query, ip.String()),
		ISOCode:    clean(resp.CountryCode),
		Country:    clean(resp.Country),
		City:       clean(resp.City),
		State:      clean(resp.Region),
		StateName:  clean(resp.RegionName),
		PostalCode: clean(resp.Zip),
		Lat:        resp.Lat,
		Lon:        resp.Lon,
		Timezone:   clean(resp.Timezone),
		Currency:   clean(resp.Currency),
		Driver:     DriverIPAPI,
	}
	if loc.Currency == "" {
		loc.Currency = CurrencyForCountry(loc.ISOCode)
	}

	return loc, nil
}
