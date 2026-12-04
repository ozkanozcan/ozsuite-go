package geocoder

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// GeoPluginConfig configures a GeoPlugin provider.
type GeoPluginConfig struct {
	// URL is the JSON endpoint; EndpointGeoPlugin by default.
	URL string
	// AuthKey is the key of a paid plan, sent as auth. Optional.
	AuthKey string
}

// GeoPlugin is GeoPlugin (https://www.geoplugin.com/docs), an IP address
// geolocation service. It only answers Geocode for IP addresses (the PHP
// package's default chain has it as the last resort); other texts and reverse
// queries fail with ErrUnsupported, which a Chain skips. The request is GET
// {URL}?ip=...; GeoPlugin's data is derived from MaxMind GeoLite and requires
// attribution. Private and loopback addresses give an empty result.
type GeoPlugin struct {
	base *httpBase
	url  string
	auth string
}

// NewGeoPlugin validates cfg and builds the provider.
func NewGeoPlugin(cfg GeoPluginConfig, opts ...HTTPOption) (*GeoPlugin, error) {
	endpoint, err := checkURL(ProviderGeoPlugin, firstNonEmpty(cfg.URL, EndpointGeoPlugin))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderGeoPlugin, "", opts)
	if err != nil {
		return nil, err
	}

	return &GeoPlugin{base: base, url: endpoint, auth: clean(cfg.AuthKey)}, nil
}

// Name returns "geo_plugin".
func (*GeoPlugin) Name() string { return ProviderGeoPlugin }

type geoPluginResponse struct {
	City        flexString `json:"geoplugin_city"`
	Region      flexString `json:"geoplugin_region"`
	RegionName  flexString `json:"geoplugin_regionName"`
	RegionCode  flexString `json:"geoplugin_regionCode"`
	CountryCode flexString `json:"geoplugin_countryCode"`
	CountryName flexString `json:"geoplugin_countryName"`
	Latitude    flexFloat  `json:"geoplugin_latitude"`
	Longitude   flexFloat  `json:"geoplugin_longitude"`
	Timezone    flexString `json:"geoplugin_timezone"`
	PostalCode  flexString `json:"geoplugin_postal_code"`
}

func publicIP(ip netip.Addr) bool {
	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast())
}

// Geocode implements Provider.
func (g *GeoPlugin) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(q.Text))
	if err != nil {
		return nil, fmt.Errorf("%w: geo_plugin only geocodes IP addresses", ErrUnsupported)
	}
	if !publicIP(ip) {
		return nil, nil
	}
	params := url.Values{"ip": {ip.String()}}
	if g.auth != "" {
		params.Set("auth", g.auth)
	}
	if q.Locale != "" {
		params.Set("lang", q.Locale)
	}

	var body geoPluginResponse
	if err := g.base.getJSON(ctx, g.url, params, nil, &body); err != nil {
		return nil, err
	}
	c := coords(body.Latitude, body.Longitude)
	if c == nil {
		return nil, nil
	}
	a := Address{
		ProvidedBy: ProviderGeoPlugin, Coordinates: c, Locality: body.City.String(), Country: body.CountryName.String(),
		CountryCode: body.CountryCode.String(), Timezone: body.Timezone.String(), PostalCode: body.PostalCode.String(),
	}
	a.AddAdminLevel(1, firstNonEmpty(body.RegionName.String(), body.Region.String()), body.RegionCode.String())

	return []Address{a}, nil
}

// Reverse implements Provider. It always fails with ErrUnsupported.
func (g *GeoPlugin) Reverse(context.Context, ReverseQuery) ([]Address, error) {
	return nil, fmt.Errorf("%w: geo_plugin has no reverse geocoding", ErrUnsupported)
}
