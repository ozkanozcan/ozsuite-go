package geoip

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// IPInfoConfig configures an IPInfo driver.
type IPInfoConfig struct {
	// Token is the ipinfo.io access token. Optional: without one ipinfo.io
	// applies a small anonymous rate limit. It is sent in the Authorization
	// header, never in the URL.
	Token string
	// URL is the base URL, EndpointIPInfo by default.
	URL string
}

// IPInfo is the ipinfo.io JSON API.
type IPInfo struct {
	base  *httpBase
	token string
}

// NewIPInfo validates cfg and builds the driver.
func NewIPInfo(cfg IPInfoConfig, opts ...HTTPOption) (*IPInfo, error) {
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointIPInfo
	}
	base, err := newHTTPBase(DriverIPInfo, endpoint, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &IPInfo{base: base, token: cfg.Token}, nil
}

// Name returns "ipinfo".
func (d *IPInfo) Name() string { return DriverIPInfo }

// Locate performs GET {url}/{ip}/json with a bearer token. HTTP 404 and
// reserved ("bogon") addresses are ErrNotFound; other refusals are an
// *APIError (401 and 403 match ErrAuth, 429 matches ErrRateLimited). ipinfo.io
// does not send a country name, so Country stays empty; the currency is
// derived from the country code.
func (d *IPInfo) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	status, body, err := d.base.get(ctx, d.base.baseURL+"/"+url.PathEscape(ip.String())+"/json", func(r *http.Request) {
		if d.token != "" {
			r.Header.Set("Authorization", "Bearer "+d.token)
		}
	})
	if err != nil {
		return Location{}, err
	}

	if status == http.StatusNotFound {
		return Location{}, notFound(ip)
	}
	if status != http.StatusOK {
		return Location{}, apiError(DriverIPInfo, status, body)
	}

	var resp struct {
		IP       string `json:"ip"`
		City     string `json:"city"`
		Region   string `json:"region"`
		Country  string `json:"country"`
		Loc      string `json:"loc"`
		Postal   string `json:"postal"`
		Timezone string `json:"timezone"`
		Bogon    bool   `json:"bogon"`
	}
	if err := decode(DriverIPInfo, status, body, &resp); err != nil {
		return Location{}, err
	}
	if resp.Bogon {
		return Location{}, notFound(ip)
	}

	loc := Location{
		IP:         firstNonEmpty(resp.IP, ip.String()),
		ISOCode:    clean(resp.Country),
		City:       clean(resp.City),
		StateName:  clean(resp.Region),
		PostalCode: clean(resp.Postal),
		Timezone:   clean(resp.Timezone),
		Driver:     DriverIPInfo,
	}
	loc.Lat, loc.Lon = parseLoc(resp.Loc)
	loc.Currency = CurrencyForCountry(loc.ISOCode)

	if !loc.IsKnown() {
		return Location{}, notFound(ip)
	}

	return loc, nil
}

// parseLoc parses ipinfo's "lat,lon" string, returning zeros when malformed.
func parseLoc(loc string) (lat, lon float64) {
	latText, lonText, ok := strings.Cut(loc, ",")
	if !ok {
		return 0, 0
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(latText), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(lonText), 64)
	if err1 != nil || err2 != nil {
		return 0, 0
	}

	return lat, lon
}
