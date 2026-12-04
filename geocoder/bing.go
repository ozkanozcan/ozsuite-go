package geocoder

import (
	"context"
	"net/url"
	"strconv"
)

// BingMapsConfig configures a BingMaps provider.
type BingMapsConfig struct {
	// APIKey is the Bing Maps key (key query parameter).
	APIKey string
	// URL is the host; EndpointBingMaps by default.
	URL string
}

// BingMaps is the Bing Maps Locations API
// (https://learn.microsoft.com/en-us/bingmaps/rest-services/locations/find-a-location-by-query).
//
// Availability: Microsoft retired Bing Maps for Enterprise for free (Basic)
// accounts and keeps it for Enterprise accounts until 30 June 2028, then
// points to Azure Maps. This provider only works with an Enterprise key; new
// projects should pick another provider.
//
// Forward requests go to {URL}/REST/v1/Locations?query=... and reverse
// requests to {URL}/REST/v1/Locations/{lat},{lon}.
type BingMaps struct {
	base *httpBase
	url  string
	key  string
}

// NewBingMaps validates cfg and builds the provider.
func NewBingMaps(cfg BingMapsConfig, opts ...HTTPOption) (*BingMaps, error) {
	endpoint, err := checkURL(ProviderBingMaps, firstNonEmpty(cfg.URL, EndpointBingMaps))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderBingMaps, "", opts)
	if err != nil {
		return nil, err
	}

	return &BingMaps{base: base, url: endpoint, key: clean(cfg.APIKey)}, nil
}

// Name returns "bing_maps".
func (*BingMaps) Name() string { return ProviderBingMaps }

type bingResponse struct {
	ResourceSets []struct {
		Resources []struct {
			BBox  []flexFloat `json:"bbox"`
			Point struct {
				Coordinates []flexFloat `json:"coordinates"`
			} `json:"point"`
			Address struct {
				AddressLine       string `json:"addressLine"`
				AdminDistrict     string `json:"adminDistrict"`
				AdminDistrict2    string `json:"adminDistrict2"`
				CountryRegion     string `json:"countryRegion"`
				CountryRegionIso2 string `json:"countryRegionIso2"`
				FormattedAddress  string `json:"formattedAddress"`
				Locality          string `json:"locality"`
				Neighborhood      string `json:"neighborhood"`
				PostalCode        string `json:"postalCode"`
			} `json:"address"`
		} `json:"resources"`
	} `json:"resourceSets"`
}

func (b *BingMaps) call(ctx context.Context, path string, params url.Values) ([]Address, error) {
	if b.key == "" {
		return nil, missing(ProviderBingMaps, "an API key", "BING_MAPS_API_KEY")
	}
	params.Set("key", b.key)
	params.Set("include", "ciso2")
	params.Set("includeNeighborhood", "1")

	var body bingResponse
	if err := b.base.getJSON(ctx, b.url+"/REST/v1/"+path, params, nil, &body); err != nil {
		return nil, err
	}
	if len(body.ResourceSets) == 0 {
		return nil, nil
	}
	var out []Address
	for _, r := range body.ResourceSets[0].Resources {
		ad := r.Address
		a := Address{
			ProvidedBy: ProviderBingMaps, FormattedAddress: clean(ad.FormattedAddress), StreetName: clean(ad.AddressLine),
			SubLocality: clean(ad.Neighborhood), Locality: clean(ad.Locality), PostalCode: clean(ad.PostalCode),
			Country: clean(ad.CountryRegion), CountryCode: clean(ad.CountryRegionIso2),
		}
		// Both point.coordinates and bbox are latitude first.
		if len(r.Point.Coordinates) >= 2 {
			a.Coordinates = coords(r.Point.Coordinates[0], r.Point.Coordinates[1])
		}
		if len(r.BBox) == 4 && r.BBox[0].ok && r.BBox[1].ok && r.BBox[2].ok && r.BBox[3].ok {
			a.Bounds = &Bounds{South: r.BBox[0].value, West: r.BBox[1].value, North: r.BBox[2].value, East: r.BBox[3].value}
		}
		a.AddAdminLevel(1, clean(ad.AdminDistrict), clean(ad.AdminDistrict))
		a.AddAdminLevel(2, clean(ad.AdminDistrict2), clean(ad.AdminDistrict2))
		out = append(out, a)
	}

	return out, nil
}

// Geocode implements Provider.
func (b *BingMaps) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"query": {text}, "maxResults": {strconv.Itoa(clampLimit(q.Limit, 20))}}
	if q.Locale != "" {
		params.Set("culture", q.Locale)
	}
	if bb := q.Bounds; bb != nil {
		params.Set("umv", num(bb.South)+","+num(bb.West)+","+num(bb.North)+","+num(bb.East))
	}

	return b.call(ctx, "Locations", params)
}

// Reverse implements Provider.
func (b *BingMaps) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	params := url.Values{}
	if q.Locale != "" {
		params.Set("culture", q.Locale)
	}
	out, err := b.call(ctx, "Locations/"+num(q.Coordinates.Latitude)+","+num(q.Coordinates.Longitude), params)

	return truncate(out, q.Limit), err
}
