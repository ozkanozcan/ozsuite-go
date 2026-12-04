package geocoder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// DefaultLimit is the result limit used when neither the query nor the
// Config sets one, as in the PHP library.
const DefaultLimit = 5

// DefaultCacheTTL approximates "forever", like the PHP package's
// geocoder.cache.duration default of 9999999 seconds.
const DefaultCacheTTL = 9999999 * time.Second

// Config configures a Geocoder.
type Config struct {
	// Providers are the registered providers. The first one is the default.
	Providers []Provider
	// Limit is the default result limit (DefaultLimit when zero).
	Limit int
	// Locale is the default locale of queries that set none.
	Locale string
	// Cache stores finished queries; nil turns caching off.
	Cache Cache
	// CacheTTL is how long a result stays cached (DefaultCacheTTL when zero).
	CacheTTL time.Duration
	// Logger receives cache warnings; slog.Default() when nil.
	Logger *slog.Logger
}

// Geocoder is the geocoding service, the counterpart of the PHP package's
// ProviderAndDumperAggregator (the Geocoder facade and app('geocoder')).
//
// It is immutable and safe for concurrent use: Using, WithLimit, WithLocale
// and WithoutCache return a configured copy, so a shared instance is never
// changed by one caller.
type Geocoder struct {
	providers []Provider
	selected  int
	limit     int
	locale    string
	cache     Cache
	ttl       time.Duration
	useCache  bool
	logger    *slog.Logger
}

// New builds a Geocoder. It fails with ErrNoProvider when cfg has no
// provider.
func New(cfg Config) (*Geocoder, error) {
	var providers []Provider
	for _, p := range cfg.Providers {
		if p != nil {
			providers = append(providers, p)
		}
	}
	if len(providers) == 0 {
		return nil, ErrNoProvider
	}

	g := &Geocoder{
		providers: providers,
		limit:     cfg.Limit,
		locale:    cfg.Locale,
		cache:     cfg.Cache,
		ttl:       cfg.CacheTTL,
		useCache:  true,
		logger:    cfg.Logger,
	}
	if g.limit <= 0 {
		g.limit = DefaultLimit
	}
	if g.ttl <= 0 {
		g.ttl = DefaultCacheTTL
	}
	if g.logger == nil {
		g.logger = slog.Default()
	}

	return g, nil
}

// Name returns the name of the provider that answers queries (getName()).
func (g *Geocoder) Name() string { return g.providers[g.selected].Name() }

// ProviderNames returns the names of the registered providers.
func (g *Geocoder) ProviderNames() []string {
	names := make([]string, len(g.providers))
	for i, p := range g.providers {
		names[i] = p.Name()
	}

	return names
}

// Limit returns the result limit (getLimit()).
func (g *Geocoder) Limit() int { return g.limit }

// Locale returns the default locale.
func (g *Geocoder) Locale() string { return g.locale }

// Using returns a copy that asks the provider with this name (using()). The
// error wraps ErrProviderNotFound.
func (g *Geocoder) Using(name string) (*Geocoder, error) {
	for i, p := range g.providers {
		if p.Name() == name {
			c := *g
			c.selected = i

			return &c, nil
		}
	}

	return nil, fmt.Errorf("%w: %q", ErrProviderNotFound, name)
}

// WithLimit returns a copy with another result limit (limit()).
func (g *Geocoder) WithLimit(limit int) *Geocoder {
	c := *g
	if limit < 1 {
		limit = 1
	}
	c.limit = limit

	return &c
}

// WithLocale returns a copy with another default locale (locale()).
func (g *Geocoder) WithLocale(locale string) *Geocoder {
	c := *g
	c.locale = locale

	return &c
}

// WithoutCache returns a copy that skips the cache (doNotCache()).
func (g *Geocoder) WithoutCache() *Geocoder {
	c := *g
	c.useCache = false

	return &c
}

// Geocode geocodes a text (geocode()).
func (g *Geocoder) Geocode(ctx context.Context, text string) (Results, error) {
	return g.GeocodeQuery(ctx, NewGeocodeQuery(text))
}

// GeocodeQuery geocodes with a full query (geocodeQuery()). The service's
// locale and limit fill in what the query leaves unset.
func (g *Geocoder) GeocodeQuery(ctx context.Context, query GeocodeQuery) (Results, error) {
	if query.Locale == "" {
		query.Locale = g.locale
	}
	if query.Limit <= 0 {
		query.Limit = g.limit
	}
	p := g.providers[g.selected]

	return g.cached(ctx, p, query.CacheKey(), query.Limit, func() ([]Address, error) { return p.Geocode(ctx, query) })
}

// Reverse reverse geocodes a position (reverse()).
func (g *Geocoder) Reverse(ctx context.Context, latitude, longitude float64) (Results, error) {
	q, err := NewReverseQuery(latitude, longitude)
	if err != nil {
		return nil, err
	}

	return g.ReverseQuery(ctx, q)
}

// ReverseQuery reverse geocodes with a full query (reverseQuery()).
func (g *Geocoder) ReverseQuery(ctx context.Context, query ReverseQuery) (Results, error) {
	if query.Locale == "" {
		query.Locale = g.locale
	}
	if query.Limit <= 0 {
		query.Limit = g.limit
	}
	p := g.providers[g.selected]

	return g.cached(ctx, p, query.CacheKey(), query.Limit, func() ([]Address, error) { return p.Reverse(ctx, query) })
}

// cacheEntry is what is stored: the plain query text next to the results, so
// a hash collision is detected.
type cacheEntry struct {
	Key   string    `json:"key"`
	Value []Address `json:"value"`
}

func (g *Geocoder) cached(ctx context.Context, p Provider, key string, limit int, fetch func() ([]Address, error)) (Results, error) {
	if g.cache == nil || !g.useCache {
		addresses, err := fetch()

		return Results(truncate(addresses, limit)), err
	}

	hashed := cacheKey(p.Name(), key)
	if stored, ok := g.cache.Get(ctx, hashed); ok {
		var entry cacheEntry
		if json.Unmarshal([]byte(stored), &entry) == nil && entry.Key == key {
			return Results(truncate(entry.Value, limit)), nil
		}
		// A different query hashed to the same key, or the entry is stale.
		g.cache.Delete(ctx, hashed)
	}

	addresses, err := fetch()
	if err != nil {
		return nil, err
	}

	// Empty answers are not cached, as in the PHP package.
	if len(addresses) > 0 {
		if encoded, err := json.Marshal(cacheEntry{Key: key, Value: addresses}); err == nil {
			g.cache.Set(ctx, hashed, string(encoded), g.ttl)
		} else {
			g.logger.WarnContext(ctx, "geocoder cache entry could not be encoded", "error", err)
		}
	}

	return Results(truncate(addresses, limit)), nil
}

// cacheKey hashes the provider name and the query (the PHP package uses sha1).
func cacheKey(provider, query string) string {
	sum := sha256.Sum256([]byte(provider + "-" + query))

	return "geocoder:" + hex.EncodeToString(sum[:])
}

// Results is the answer to a query: a list of addresses.
type Results []Address

// First returns the best match.
func (r Results) First() (Address, bool) {
	if len(r) == 0 {
		return Address{}, false
	}

	return r[0], true
}

// Dump dumps every result with one of geojson, gpx, kml, wkb, wkt. The error
// wraps ErrInvalidDumper for any other name.
func (r Results) Dump(format string) ([]string, error) {
	d, err := NewDumper(format)
	if err != nil {
		return nil, err
	}

	return r.DumpWith(d), nil
}

// DumpWith dumps every result with a custom Dumper.
func (r Results) DumpWith(d Dumper) []string {
	out := make([]string, len(r))
	for i, a := range r {
		out[i] = d.Dump(a)
	}

	return out
}

// JSON returns the first result as GeoJSON, false when nothing was found
// (toJson() of the PHP package).
func (r Results) JSON() (string, bool) {
	if len(r) == 0 {
		return "", false
	}

	return GeoJSON{}.Dump(r[0]), true
}

// FeatureCollection returns all results as one GeoJSON FeatureCollection.
func (r Results) FeatureCollection() string { return GeoJSON{}.Collection(r) }
