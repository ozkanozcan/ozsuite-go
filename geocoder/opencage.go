package geocoder

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// OpenCageConfig configures an OpenCage provider.
type OpenCageConfig struct {
	// APIKey is the OpenCage API key (key query parameter).
	APIKey string
	// URL is the host; EndpointOpenCage by default.
	URL string
}

// OpenCage is the OpenCage Geocoding API (https://opencagedata.com/api).
// Requests go to {URL}/geocode/v1/json with q, key, language, limit,
// countrycode and bounds; a reverse query sends q=lat,lng. Query data key:
// countrycode (comma separated alpha-2 codes).
type OpenCage struct {
	base *httpBase
	url  string
	key  string
}

// NewOpenCage validates cfg and builds the provider.
func NewOpenCage(cfg OpenCageConfig, opts ...HTTPOption) (*OpenCage, error) {
	endpoint, err := checkURL(ProviderOpenCage, firstNonEmpty(cfg.URL, EndpointOpenCage))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderOpenCage, "", opts)
	if err != nil {
		return nil, err
	}

	return &OpenCage{base: base, url: endpoint, key: clean(cfg.APIKey)}, nil
}

// Name returns "opencage".
func (*OpenCage) Name() string { return ProviderOpenCage }

type openCageResponse struct {
	Results []struct {
		Components map[string]flexString `json:"components"`
		Formatted  string                `json:"formatted"`
		Geometry   struct {
			Lat flexFloat `json:"lat"`
			Lng flexFloat `json:"lng"`
		} `json:"geometry"`
		Bounds *struct {
			Northeast struct {
				Lat flexFloat `json:"lat"`
				Lng flexFloat `json:"lng"`
			} `json:"northeast"`
			Southwest struct {
				Lat flexFloat `json:"lat"`
				Lng flexFloat `json:"lng"`
			} `json:"southwest"`
		} `json:"bounds"`
		Annotations struct {
			Timezone struct {
				Name string `json:"name"`
			} `json:"timezone"`
		} `json:"annotations"`
	} `json:"results"`
}

func (o *OpenCage) call(ctx context.Context, params url.Values) ([]Address, error) {
	if o.key == "" {
		return nil, missing(ProviderOpenCage, "an API key", "OPENCAGE_API_KEY")
	}
	params.Set("key", o.key)
	params.Set("no_annotations", "0")

	var body openCageResponse
	if err := o.base.getJSON(ctx, o.url+"/geocode/v1/json", params, nil, &body); err != nil {
		return nil, err
	}
	var out []Address
	for _, r := range body.Results {
		a := Address{ProvidedBy: ProviderOpenCage, FormattedAddress: clean(r.Formatted), Timezone: clean(r.Annotations.Timezone.Name)}
		a.Coordinates = coords(r.Geometry.Lat, r.Geometry.Lng)
		if b := r.Bounds; b != nil && b.Northeast.Lat.ok && b.Northeast.Lng.ok && b.Southwest.Lat.ok && b.Southwest.Lng.ok {
			a.Bounds = &Bounds{South: b.Southwest.Lat.value, West: b.Southwest.Lng.value, North: b.Northeast.Lat.value, East: b.Northeast.Lng.value}
		}
		get := func(keys ...string) string {
			for _, k := range keys {
				if v := r.Components[k].String(); v != "" {
					return v
				}
			}

			return ""
		}
		a.StreetNumber = get("house_number")
		a.StreetName = get("road", "pedestrian", "footway", "path")
		a.SubLocality = get("suburb", "neighbourhood", "borough")
		a.Locality = get("city", "town", "village", "municipality")
		a.PostalCode = get("postcode")
		a.Country = get("country")
		a.CountryCode = strings.ToUpper(get("country_code"))
		a.AddAdminLevel(1, get("state", "region"), get("state_code"))
		a.AddAdminLevel(2, get("county", "state_district"), "")
		out = append(out, a)
	}

	return out, nil
}

// Geocode implements Provider.
func (o *OpenCage) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {text}, "limit": {strconv.Itoa(clampLimit(q.Limit, 100))}}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}
	if c := q.Data["countrycode"]; c != "" {
		params.Set("countrycode", strings.ToLower(c))
	}
	if b := q.Bounds; b != nil {
		params.Set("bounds", num(b.West)+","+num(b.South)+","+num(b.East)+","+num(b.North))
	}

	return o.call(ctx, params)
}

// Reverse implements Provider.
func (o *OpenCage) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	params := url.Values{"q": {num(q.Coordinates.Latitude) + "," + num(q.Coordinates.Longitude)}, "limit": {"1"}}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}

	return o.call(ctx, params)
}
