package geocoder

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NominatimConfig configures a Nominatim provider.
type NominatimConfig struct {
	// URL is the server; EndpointNominatim (the public server) by default.
	URL string
	// UserAgent identifies your application, for example
	// "MyApp/1.0 (me@example.com)". Required: the public server's usage
	// policy forbids anonymous and library default user agents.
	UserAgent string
	// Referer is an optional HTTP Referer.
	Referer string
	// MinInterval spaces requests. Zero means one second, the public
	// server's limit; use a negative value on your own server for no delay.
	MinInterval time.Duration
}

// Nominatim is OpenStreetMap Nominatim
// (https://nominatim.org/release-docs/latest/api/Search/). The public
// server's usage policy (https://operations.osmfoundation.org/policies/nominatim/)
// requires an identifying user agent, at most one request per second and
// caching; the user agent is mandatory here, requests are spaced by
// MinInterval and Geocoder caches results.
//
// Query data keys: countrycodes (comma separated alpha-2 codes) and, for
// reverse queries, zoom.
type Nominatim struct {
	base     *httpBase
	url      string
	referer  string
	interval time.Duration

	mu   sync.Mutex
	next time.Time
}

// NewNominatim validates cfg and builds the provider. The error wraps
// ErrInvalidConfig when the user agent is empty.
func NewNominatim(cfg NominatimConfig, opts ...HTTPOption) (*Nominatim, error) {
	agent := clean(cfg.UserAgent)
	if agent == "" {
		return nil, fmt.Errorf("%w: Nominatim needs an identifying user agent (set NOMINATIM_USER_AGENT, for example \"MyApp/1.0 (me@example.com)\")", ErrInvalidConfig)
	}
	endpoint, err := checkURL(ProviderNominatim, firstNonEmpty(cfg.URL, EndpointNominatim))
	if err != nil {
		return nil, err
	}
	base, err := newHTTPBase(ProviderNominatim, agent, opts)
	if err != nil {
		return nil, err
	}
	interval := cfg.MinInterval
	switch {
	case interval == 0:
		interval = time.Second
	case interval < 0:
		interval = 0
	}

	return &Nominatim{base: base, url: endpoint, referer: clean(cfg.Referer), interval: interval}, nil
}

// Name returns "nominatim".
func (*Nominatim) Name() string { return ProviderNominatim }

// wait blocks until a request may be sent without breaking the rate limit.
func (n *Nominatim) wait(ctx context.Context) error {
	if n.interval <= 0 {
		return nil
	}
	n.mu.Lock()
	now := time.Now()
	start := n.next
	if start.Before(now) {
		start = now
	}
	n.next = start.Add(n.interval)
	n.mu.Unlock()

	delay := start.Sub(now)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type nominatimItem struct {
	PlaceID     flexString            `json:"place_id"`
	Lat         flexFloat             `json:"lat"`
	Lon         flexFloat             `json:"lon"`
	DisplayName string                `json:"display_name"`
	BoundingBox []flexFloat           `json:"boundingbox"`
	Address     map[string]flexString `json:"address"`
	Error       string                `json:"error"`
}

func (n *Nominatim) call(ctx context.Context, path string, params url.Values, dst any) error {
	if err := n.wait(ctx); err != nil {
		return err
	}
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	var headers map[string]string
	if n.referer != "" {
		headers = map[string]string{"Referer": n.referer}
	}

	return n.base.getJSON(ctx, n.url+"/"+path, params, headers, dst)
}

// Geocode implements Provider.
func (n *Nominatim) Geocode(ctx context.Context, q GeocodeQuery) ([]Address, error) {
	text, err := q.text()
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {text}, "limit": {strconv.Itoa(clampLimit(q.Limit, 40))}}
	if q.Locale != "" {
		params.Set("accept-language", q.Locale)
	}
	if c := q.Data["countrycodes"]; c != "" {
		params.Set("countrycodes", strings.ToLower(c))
	}
	if b := q.Bounds; b != nil {
		params.Set("viewbox", fmt.Sprintf("%s,%s,%s,%s", num(b.West), num(b.North), num(b.East), num(b.South)))
	}

	var items []nominatimItem
	if err := n.call(ctx, "search", params, &items); err != nil {
		return nil, err
	}
	out := make([]Address, 0, len(items))
	for _, it := range items {
		out = append(out, nominatimAddress(it))
	}

	return out, nil
}

// Reverse implements Provider.
func (n *Nominatim) Reverse(ctx context.Context, q ReverseQuery) ([]Address, error) {
	params := url.Values{"lat": {num(q.Coordinates.Latitude)}, "lon": {num(q.Coordinates.Longitude)}}
	if q.Locale != "" {
		params.Set("accept-language", q.Locale)
	}
	if z := q.Data["zoom"]; z != "" {
		params.Set("zoom", z)
	}

	var item nominatimItem
	if err := n.call(ctx, "reverse", params, &item); err != nil {
		return nil, err
	}
	// An unknown place is answered with an error member, not an HTTP error.
	if item.Error != "" {
		return nil, nil
	}

	return []Address{nominatimAddress(item)}, nil
}

func nominatimAddress(it nominatimItem) Address {
	a := Address{ProvidedBy: ProviderNominatim, FormattedAddress: clean(it.DisplayName), ID: it.PlaceID.String()}
	a.Coordinates = coords(it.Lat, it.Lon)
	// The documented order is south, north, west, east.
	if len(it.BoundingBox) == 4 {
		ok := true
		for _, v := range it.BoundingBox {
			ok = ok && v.ok
		}
		if ok {
			a.Bounds = &Bounds{South: it.BoundingBox[0].value, North: it.BoundingBox[1].value, West: it.BoundingBox[2].value, East: it.BoundingBox[3].value}
		}
	}
	get := func(keys ...string) string {
		for _, k := range keys {
			if v := it.Address[k].String(); v != "" {
				return v
			}
		}

		return ""
	}
	a.StreetNumber = get("house_number")
	a.StreetName = get("road", "pedestrian", "footway", "path", "cycleway")
	a.SubLocality = get("suburb", "neighbourhood", "city_district", "quarter", "borough")
	a.Locality = get("city", "town", "village", "municipality", "hamlet")
	a.PostalCode = get("postcode")
	a.Country = get("country")
	a.CountryCode = strings.ToUpper(get("country_code"))
	code := get("ISO3166-2-lvl4")
	if i := strings.LastIndex(code, "-"); i >= 0 {
		code = code[i+1:]
	}
	a.AddAdminLevel(1, get("state", "region"), code)
	a.AddAdminLevel(2, get("county", "state_district"), "")

	return a
}
