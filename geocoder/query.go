package geocoder

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// GeocodeQuery is forward geocoding: a text (address, place name or IP
// address) to coordinates.
type GeocodeQuery struct {
	// Text is the text to geocode.
	Text string
	// Locale is the preferred result language, a BCP 47 tag such as en or tr.
	Locale string
	// Limit is the maximum number of results; zero uses the service default.
	Limit int
	// Bounds biases or restricts results to an area, depending on the provider.
	Bounds *Bounds
	// Data holds provider specific options such as country or region.
	// Providers ignore keys they do not know.
	Data map[string]string
}

// NewGeocodeQuery returns a query for text.
func NewGeocodeQuery(text string) GeocodeQuery { return GeocodeQuery{Text: text} }

// WithLocale returns a copy with the result language set.
func (q GeocodeQuery) WithLocale(locale string) GeocodeQuery {
	q.Locale = locale

	return q
}

// WithLimit returns a copy with the maximum number of results set.
func (q GeocodeQuery) WithLimit(limit int) GeocodeQuery {
	q.Limit = limit

	return q
}

// WithBounds returns a copy with the search area set.
func (q GeocodeQuery) WithBounds(b Bounds) GeocodeQuery {
	q.Bounds = &b

	return q
}

// WithData returns a copy with a provider specific option set.
func (q GeocodeQuery) WithData(key, value string) GeocodeQuery {
	q.Data = copyData(q.Data)
	q.Data[key] = value

	return q
}

// CacheKey is a stable text form of the query, used for cache keys.
func (q GeocodeQuery) CacheKey() string {
	var b strings.Builder
	b.WriteString("geocode|" + strings.ToLower(strings.TrimSpace(q.Text)))
	writeCommon(&b, q.Locale, q.Limit, q.Data)
	if q.Bounds != nil {
		fmt.Fprintf(&b, "|bounds=%s,%s,%s,%s", num(q.Bounds.South), num(q.Bounds.West), num(q.Bounds.North), num(q.Bounds.East))
	}

	return b.String()
}

func (q GeocodeQuery) text() (string, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" {
		return "", fmt.Errorf("%w: the text to geocode is empty", ErrInvalidArgument)
	}

	return text, nil
}

// ReverseQuery is reverse geocoding: coordinates to addresses.
type ReverseQuery struct {
	// Coordinates is the position.
	Coordinates Coordinates
	// Locale is the preferred result language.
	Locale string
	// Limit is the maximum number of results; zero uses the service default.
	Limit int
	// Data holds provider specific options such as zoom (Nominatim) or
	// result_type (Google).
	Data map[string]string
}

// NewReverseQuery validates the position and returns a query for it.
func NewReverseQuery(latitude, longitude float64) (ReverseQuery, error) {
	c, err := NewCoordinates(latitude, longitude)
	if err != nil {
		return ReverseQuery{}, err
	}

	return ReverseQuery{Coordinates: c}, nil
}

// WithLocale returns a copy with the result language set.
func (q ReverseQuery) WithLocale(locale string) ReverseQuery {
	q.Locale = locale

	return q
}

// WithLimit returns a copy with the maximum number of results set.
func (q ReverseQuery) WithLimit(limit int) ReverseQuery {
	q.Limit = limit

	return q
}

// WithData returns a copy with a provider specific option set.
func (q ReverseQuery) WithData(key, value string) ReverseQuery {
	q.Data = copyData(q.Data)
	q.Data[key] = value

	return q
}

// CacheKey is a stable text form of the query, used for cache keys.
func (q ReverseQuery) CacheKey() string {
	var b strings.Builder
	fmt.Fprintf(&b, "reverse|%s,%s", num(q.Coordinates.Latitude), num(q.Coordinates.Longitude))
	writeCommon(&b, q.Locale, q.Limit, q.Data)

	return b.String()
}

func writeCommon(b *strings.Builder, locale string, limit int, data map[string]string) {
	if locale != "" {
		b.WriteString("|locale=" + locale)
	}
	if limit > 0 {
		b.WriteString("|limit=" + strconv.Itoa(limit))
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("|" + k + "=" + data[k])
	}
}

func copyData(in map[string]string) map[string]string {
	out := make(map[string]string, len(in)+1)
	for k, v := range in {
		out[k] = v
	}

	return out
}

// num formats a float the shortest way that parses back to the same value, in
// plain notation.
func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
