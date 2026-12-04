package geocoder

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// HereConfig configures a Here provider.
type HereConfig struct {
	// APIKey is the HERE API key (apiKey query parameter). OAuth bearer
	// tokens are not supported.
	APIKey string
	// GeocodeURL is the forward geocoding host; EndpointHereGeocode by default.
	GeocodeURL string
	// ReverseURL is the reverse geocoding host; EndpointHereReverse by default.
	ReverseURL string
}

// Here is the HERE Geocoding and Search API v7
// (https://docs.here.com/geocoding-and-search/reference/get_geocode.md).
// Forward requests go to {GeocodeURL}/v1/geocode and reverse requests to
// {ReverseURL}/v1/revgeocode. HERE reports ISO 3166-1 alpha-3 country codes,
// so Address.CountryCode holds three letters for this provider. Query data
// key: countries (comma separated alpha-3 codes, sent as in=countryCode:...).
type Here struct {
	base    *httpBase
	geocode string
	reverse string
	key     string
}

// NewHere validates cfg and builds the provider.
func NewHere(cfg HereConfig, opts ...HTTPOption) (*Here, error) {
	g, err := checkURL(ProviderHere, firstNonEmpty(cfg.GeocodeURL, EndpointHereGeocode))
	if err != nil {
		return nil, err
	}
	r, err := checkURL(ProviderHere, firstNonEmpty(cfg.ReverseURL, EndpointHereReverse))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderHere, "", opts)
	if err != nil {
		return nil, err
	}

	return &Here{base: base, geocode: g, reverse: r, key: clean(cfg.APIKey)}, nil
}

// Name returns "here".
func (*Here) Name() string { return ProviderHere }

type hereResponse struct {
	Items []struct {
		ID      string `json:"id"`
		Address struct {
			Label       string `json:"label"`
			CountryCode string `json:"countryCode"`
			CountryName string `json:"countryName"`
			StateCode   string `json:"stateCode"`
			State       string `json:"state"`
			CountyCode  string `json:"countyCode"`
			County      string `json:"county"`
			City        string `json:"city"`
			District    string `json:"district"`
			Subdistrict string `json:"subdistrict"`
			Street      string `json:"street"`
			PostalCode  string `json:"postalCode"`
			HouseNumber string `json:"houseNumber"`
		} `json:"address"`
		Position struct {
			Lat flexFloat `json:"lat"`
			Lng flexFloat `json:"lng"`
		} `json:"position"`
		MapView *struct {
			West  flexFloat `json:"west"`
			South flexFloat `json:"south"`
			East  flexFloat `json:"east"`
			North flexFloat `json:"north"`
		} `json:"mapView"`
		TimeZone struct {
			Name string `json:"name"`
		} `json:"timeZone"`
	} `json:"items"`
}

func (h *Here) call(ctx context.Context, endpoint string, params url.Values) ([]Address, error) {
	if h.key == "" {
		return nil, missing(ProviderHere, "an API key", "HERE_API_KEY")
	}
	params.Set("apiKey", h.key)

	var body hereResponse
	if err := h.base.getJSON(ctx, endpoint, params, nil, &body); err != nil {
		return nil, err
	}
	var out []Address
	for _, it := range body.Items {
		ad := it.Address
		a := Address{
			ProvidedBy: ProviderHere, ID: clean(it.ID), FormattedAddress: clean(ad.Label),
			StreetNumber: clean(ad.HouseNumber), StreetName: clean(ad.Street),
			SubLocality: firstNonEmpty(ad.District, ad.Subdistrict), Locality: clean(ad.City),
			PostalCode: clean(ad.PostalCode), Country: clean(ad.CountryName), CountryCode: clean(ad.CountryCode),
			Timezone: clean(it.TimeZone.Name),
		}
		a.Coordinates = coords(it.Position.Lat, it.Position.Lng)
		if v := it.MapView; v != nil && v.West.ok && v.South.ok && v.East.ok && v.North.ok {
			a.Bounds = &Bounds{South: v.South.value, West: v.West.value, North: v.North.value, East: v.East.value}
		}
		a.AddAdminLevel(1, clean(ad.State), clean(ad.StateCode))
		a.AddAdminLevel(2, clean(ad.County), clean(ad.CountyCode))
		out = append(out, a)
	}

	return out, nil
}

// Geocode implements Provider.
func (h *Here) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {text}, "limit": {strconv.Itoa(clampLimit(q.Limit, 100))}}
	if q.Locale != "" {
		params.Set("lang", q.Locale)
	}
	if c := q.Data["countries"]; c != "" {
		params.Set("in", "countryCode:"+strings.ToUpper(c))
	} else if b := q.Bounds; b != nil {
		params.Set("in", "bbox:"+num(b.West)+","+num(b.South)+","+num(b.East)+","+num(b.North))
	}

	return h.call(ctx, h.geocode+"/v1/geocode", params)
}

// Reverse implements Provider.
func (h *Here) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	params := url.Values{
		"at":    {num(q.Coordinates.Latitude) + "," + num(q.Coordinates.Longitude)},
		"limit": {strconv.Itoa(clampLimit(q.Limit, 100))},
	}
	if q.Locale != "" {
		params.Set("lang", q.Locale)
	}

	return h.call(ctx, h.reverse+"/v1/revgeocode", params)
}
