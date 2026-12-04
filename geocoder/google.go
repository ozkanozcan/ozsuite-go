package geocoder

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// GoogleMapsConfig configures a GoogleMaps provider.
type GoogleMapsConfig struct {
	// APIKey is the Google Maps API key. It is sent as the key query
	// parameter and never appears in an error.
	APIKey string
	// Region is the default ccTLD bias such as us (the PHP package's
	// GOOGLE_MAPS_LOCALE). Optional.
	Region string
	// URL is the host; EndpointGoogleMaps by default.
	URL string
}

// GoogleMaps is the Google Maps Geocoding API
// (https://developers.google.com/maps/documentation/geocoding/requests-geocoding).
//
// Requests go to {URL}/maps/api/geocode/json with address (or latlng), key,
// language, region, bounds and components. Query data keys: region, components
// and, for reverse queries, result_type. Google has no limit parameter, so
// the limit is applied to the answer. A missing key fails when the provider is
// asked, so a Chain can fall back.
type GoogleMaps struct {
	base   *httpBase
	url    string
	key    string
	region string
}

// NewGoogleMaps validates cfg and builds the provider.
func NewGoogleMaps(cfg GoogleMapsConfig, opts ...HTTPOption) (*GoogleMaps, error) {
	endpoint := firstNonEmpty(cfg.URL, EndpointGoogleMaps)
	endpoint, err := checkURL(ProviderGoogleMaps, endpoint)
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderGoogleMaps, "", opts)
	if err != nil {
		return nil, err
	}

	return &GoogleMaps{base: base, url: endpoint, key: clean(cfg.APIKey), region: clean(cfg.Region)}, nil
}

// Name returns "google_maps".
func (*GoogleMaps) Name() string { return ProviderGoogleMaps }

type googleResponse struct {
	Status       string `json:"status"`
	ErrorMessage string `json:"error_message"`
	Results      []struct {
		FormattedAddress string `json:"formatted_address"`
		PlaceID          string `json:"place_id"`
		Components       []struct {
			LongName  string   `json:"long_name"`
			ShortName string   `json:"short_name"`
			Types     []string `json:"types"`
		} `json:"address_components"`
		Geometry struct {
			Location googleLatLng `json:"location"`
			Bounds   *googleBox   `json:"bounds"`
			Viewport *googleBox   `json:"viewport"`
		} `json:"geometry"`
	} `json:"results"`
}

type googleLatLng struct {
	Lat flexFloat `json:"lat"`
	Lng flexFloat `json:"lng"`
}

type googleBox struct {
	Northeast googleLatLng `json:"northeast"`
	Southwest googleLatLng `json:"southwest"`
}

func (g *GoogleMaps) call(ctx context.Context, params url.Values, limit int) ([]Address, error) {
	if g.key == "" {
		return nil, missing(ProviderGoogleMaps, "an API key", "GOOGLE_MAPS_API_KEY")
	}
	params.Set("key", g.key)

	var body googleResponse
	if err := g.base.getJSON(ctx, g.url+"/maps/api/geocode/json", params, nil, &body); err != nil {
		return nil, err
	}
	switch body.Status {
	case "OK":
	case "ZERO_RESULTS":
		return nil, nil
	case "OVER_QUERY_LIMIT", "OVER_DAILY_LIMIT":
		return nil, &APIError{Provider: ProviderGoogleMaps, StatusCode: 200, Code: body.Status, kind: kindQuota, Message: clean(body.ErrorMessage)}
	case "REQUEST_DENIED":
		return nil, &APIError{Provider: ProviderGoogleMaps, StatusCode: 200, Code: body.Status, kind: kindAuth, Message: clean(body.ErrorMessage)}
	default:
		return nil, &APIError{Provider: ProviderGoogleMaps, StatusCode: 200, Code: firstNonEmpty(body.Status, "UNKNOWN"), Message: clean(body.ErrorMessage)}
	}

	var out []Address
	for _, r := range body.Results {
		a := Address{ProvidedBy: ProviderGoogleMaps, FormattedAddress: clean(r.FormattedAddress), ID: clean(r.PlaceID)}
		a.Coordinates = coords(r.Geometry.Location.Lat, r.Geometry.Location.Lng)
		box := r.Geometry.Bounds
		if box == nil {
			box = r.Geometry.Viewport
		}
		if box != nil && box.Northeast.Lat.ok && box.Northeast.Lng.ok && box.Southwest.Lat.ok && box.Southwest.Lng.ok {
			a.Bounds = &Bounds{South: box.Southwest.Lat.value, West: box.Southwest.Lng.value, North: box.Northeast.Lat.value, East: box.Northeast.Lng.value}
		}
		for _, c := range r.Components {
			has := func(t string) bool {
				for _, x := range c.Types {
					if x == t {
						return true
					}
				}

				return false
			}
			switch {
			case has("street_number"):
				a.StreetNumber = clean(c.LongName)
			case has("route"):
				a.StreetName = clean(c.LongName)
			case has("postal_code"):
				a.PostalCode = clean(c.LongName)
			case has("locality"):
				a.Locality = clean(c.LongName)
			case has("postal_town"):
				if a.Locality == "" {
					a.Locality = clean(c.LongName)
				}
			case has("sublocality"), has("sublocality_level_1"):
				a.SubLocality = clean(c.LongName)
			case has("country"):
				a.Country, a.CountryCode = clean(c.LongName), clean(c.ShortName)
			default:
				for level := 1; level <= 5; level++ {
					if has("administrative_area_level_" + strconv.Itoa(level)) {
						a.AddAdminLevel(level, clean(c.LongName), clean(c.ShortName))
					}
				}
			}
		}
		out = append(out, a)
	}

	return truncate(out, limit), nil
}

// Geocode implements Provider.
func (g *GoogleMaps) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"address": {text}}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}
	if region := firstNonEmpty(q.Data["region"], g.region); region != "" {
		params.Set("region", region)
	}
	if c := q.Data["components"]; c != "" {
		params.Set("components", c)
	}
	if b := q.Bounds; b != nil {
		params.Set("bounds", fmt.Sprintf("%s,%s|%s,%s", num(b.South), num(b.West), num(b.North), num(b.East)))
	}

	return g.call(ctx, params, q.Limit)
}

// Reverse implements Provider.
func (g *GoogleMaps) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	params := url.Values{"latlng": {num(q.Coordinates.Latitude) + "," + num(q.Coordinates.Longitude)}}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}
	if t := strings.TrimSpace(q.Data["result_type"]); t != "" {
		params.Set("result_type", t)
	}

	return g.call(ctx, params, q.Limit)
}
