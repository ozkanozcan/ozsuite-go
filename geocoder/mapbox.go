package geocoder

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// MapboxConfig configures a Mapbox provider.
type MapboxConfig struct {
	// AccessToken is the Mapbox access token (access_token query parameter).
	AccessToken string
	// URL is the host; EndpointMapbox by default.
	URL string
}

// Mapbox is the Mapbox Geocoding API v6
// (https://docs.mapbox.com/api/search/geocoding/). Forward requests go to
// {URL}/search/geocode/v6/forward and reverse requests to .../reverse.
// Query data keys: country (comma separated alpha-2 codes), proximity
// (lon,lat) and types. Mapbox allows more than one reverse result only with
// exactly one types value, so reverse queries ask for one result unless types
// is set.
type Mapbox struct {
	base  *httpBase
	url   string
	token string
}

// NewMapbox validates cfg and builds the provider.
func NewMapbox(cfg MapboxConfig, opts ...HTTPOption) (*Mapbox, error) {
	endpoint, err := checkURL(ProviderMapbox, firstNonEmpty(cfg.URL, EndpointMapbox))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderMapbox, "", opts)
	if err != nil {
		return nil, err
	}

	return &Mapbox{base: base, url: endpoint, token: clean(cfg.AccessToken)}, nil
}

// Name returns "mapbox".
func (*Mapbox) Name() string { return ProviderMapbox }

type mapboxName struct {
	Name string `json:"name"`
}

type mapboxResponse struct {
	Features []struct {
		ID       string `json:"id"`
		Geometry struct {
			Coordinates []flexFloat `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			MapboxID       string      `json:"mapbox_id"`
			FeatureType    string      `json:"feature_type"`
			Name           string      `json:"name"`
			FullAddress    string      `json:"full_address"`
			PlaceFormatted string      `json:"place_formatted"`
			BBox           []flexFloat `json:"bbox"`
			Context        struct {
				Address *struct {
					Number string `json:"address_number"`
					Street string `json:"street_name"`
				} `json:"address"`
				Street       *mapboxName `json:"street"`
				Postcode     *mapboxName `json:"postcode"`
				Place        *mapboxName `json:"place"`
				Locality     *mapboxName `json:"locality"`
				Neighborhood *mapboxName `json:"neighborhood"`
				District     *mapboxName `json:"district"`
				Region       *struct {
					Name       string `json:"name"`
					RegionCode string `json:"region_code"`
				} `json:"region"`
				Country *struct {
					Name        string `json:"name"`
					CountryCode string `json:"country_code"`
				} `json:"country"`
			} `json:"context"`
		} `json:"properties"`
	} `json:"features"`
}

func nameOf(n *mapboxName) string {
	if n == nil {
		return ""
	}

	return clean(n.Name)
}

func (m *Mapbox) call(ctx context.Context, path string, params url.Values) ([]Address, error) {
	if m.token == "" {
		return nil, missing(ProviderMapbox, "an access token", "MAPBOX_ACCESS_TOKEN")
	}
	params.Set("access_token", m.token)

	var body mapboxResponse
	if err := m.base.getJSON(ctx, m.url+"/search/geocode/v6/"+path, params, nil, &body); err != nil {
		return nil, err
	}
	var out []Address
	for _, f := range body.Features {
		p := f.Properties
		a := Address{
			ProvidedBy:       ProviderMapbox,
			FormattedAddress: firstNonEmpty(p.FullAddress, p.PlaceFormatted),
			ID:               firstNonEmpty(p.MapboxID, f.ID),
		}
		// Coordinates are [longitude, latitude].
		if len(f.Geometry.Coordinates) >= 2 {
			a.Coordinates = coords(f.Geometry.Coordinates[1], f.Geometry.Coordinates[0])
		}
		if len(p.BBox) == 4 && p.BBox[0].ok && p.BBox[1].ok && p.BBox[2].ok && p.BBox[3].ok {
			a.Bounds = &Bounds{West: p.BBox[0].value, South: p.BBox[1].value, East: p.BBox[2].value, North: p.BBox[3].value}
		}
		c := p.Context
		if c.Address != nil {
			a.StreetNumber = clean(c.Address.Number)
			a.StreetName = clean(c.Address.Street)
		}
		a.StreetName = firstNonEmpty(a.StreetName, nameOf(c.Street))
		a.PostalCode = nameOf(c.Postcode)
		a.Locality = firstNonEmpty(nameOf(c.Place), nameOf(c.Locality))
		a.SubLocality = nameOf(c.Neighborhood)
		if a.SubLocality == "" && nameOf(c.Place) != "" {
			a.SubLocality = nameOf(c.Locality)
		}
		if c.Region != nil {
			a.AddAdminLevel(1, clean(c.Region.Name), clean(c.Region.RegionCode))
		}
		a.AddAdminLevel(2, nameOf(c.District), "")
		if c.Country != nil {
			a.Country = clean(c.Country.Name)
			a.CountryCode = strings.ToUpper(clean(c.Country.CountryCode))
		}
		// A feature that is itself a street, place or similar has no context entry for itself.
		own := clean(p.Name)
		switch p.FeatureType {
		case "street":
			a.StreetName = firstNonEmpty(a.StreetName, own)
		case "place":
			a.Locality = firstNonEmpty(a.Locality, own)
		case "postcode":
			a.PostalCode = firstNonEmpty(a.PostalCode, own)
		case "country":
			a.Country = firstNonEmpty(a.Country, own)
		}
		out = append(out, a)
	}

	return out, nil
}

// Geocode implements Provider.
func (m *Mapbox) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {text}, "limit": {strconv.Itoa(clampLimit(q.Limit, 10))}}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}
	for _, k := range []string{"country", "proximity", "types"} {
		if v := q.Data[k]; v != "" {
			params.Set(k, v)
		}
	}
	if b := q.Bounds; b != nil {
		params.Set("bbox", num(b.West)+","+num(b.South)+","+num(b.East)+","+num(b.North))
	}

	return m.call(ctx, "forward", params)
}

// Reverse implements Provider.
func (m *Mapbox) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	limit := 1
	if q.Data["types"] != "" {
		limit = clampLimit(q.Limit, 5)
	}
	params := url.Values{
		"longitude": {num(q.Coordinates.Longitude)},
		"latitude":  {num(q.Coordinates.Latitude)},
		"limit":     {strconv.Itoa(limit)},
	}
	if q.Locale != "" {
		params.Set("language", q.Locale)
	}
	for _, k := range []string{"types", "country"} {
		if v := q.Data[k]; v != "" {
			params.Set(k, v)
		}
	}

	return m.call(ctx, "reverse", params)
}
