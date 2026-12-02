// Package geoip locates IP addresses: country, city, coordinates, time zone
// and currency, from a local MaxMind GeoLite2 database or from web services,
// with a fallback chain, caching and a default location for private
// addresses. It is the Go counterpart of the PHP packages torann/geoip and
// stevebauman/location and works without any framework. It is a community
// package, not an official Laravel package.
//
// The local database is read with github.com/oschwald/geoip2-golang/v2 from
// MaxMind. The package adds the PHP-package-like API: drivers, a chain,
// caching, defaults and the database updater.
//
//	db, _ := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: "GeoLite2-City.mmdb"})
//	client, _ := geoip.New(geoip.Config{
//		Drivers: []geoip.Driver{db},
//		Cache:   geoip.NewMemoryCache(0),
//	})
//	loc, err := client.Locate(ctx, "81.2.69.142")
package geoip

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"
)

// DefaultCacheTTL is how long a lookup stays cached when Config.CacheTTL is
// not set.
const DefaultCacheTTL = 24 * time.Hour

const cachePrefix = "geoip:"

// Config configures a Client.
type Config struct {
	// Drivers is the chain, tried in order: the first is the primary driver,
	// the rest are fallbacks used when it fails or does not know the address.
	// At least one is required.
	Drivers []Driver
	// Default is the location returned for private and reserved addresses
	// and by LocateOrDefault. The zero value means DefaultLocation().
	Default Location
	// Cache stores finished lookups. Nil disables caching.
	Cache Cache
	// CacheTTL is how long a lookup stays cached (DefaultCacheTTL when zero).
	CacheTTL time.Duration
}

// Option changes how New builds a Client.
type Option func(*Client)

// WithLogger sets the logger that reports failing drivers and unreadable
// cache entries at debug and warn level. The default discards everything.
func WithLogger(logger *slog.Logger) Option {
	return func(c *Client) {
		if logger != nil {
			c.logger = logger
		}
	}
}

// Client is the lookup service: an ordered chain of drivers, an optional cache
// and a default location. It is immutable and safe for concurrent use.
type Client struct {
	drivers []Driver
	cache   Cache
	ttl     time.Duration
	def     Location
	logger  *slog.Logger
}

// New validates cfg and builds a Client. The returned error wraps
// ErrInvalidConfig when there are no drivers, a driver is nil or the cache TTL
// is negative.
func New(cfg Config, opts ...Option) (*Client, error) {
	if len(cfg.Drivers) == 0 {
		return nil, fmt.Errorf("%w: at least one driver is required", ErrInvalidConfig)
	}
	for i, d := range cfg.Drivers {
		if d == nil {
			return nil, fmt.Errorf("%w: driver %d is nil", ErrInvalidConfig, i)
		}
	}
	if cfg.CacheTTL < 0 {
		return nil, fmt.Errorf("%w: the cache TTL must not be negative", ErrInvalidConfig)
	}

	c := &Client{
		drivers: append([]Driver(nil), cfg.Drivers...),
		cache:   cfg.Cache,
		ttl:     cfg.CacheTTL,
		def:     cfg.Default,
		logger:  slog.New(slog.DiscardHandler),
	}
	if c.ttl == 0 {
		c.ttl = DefaultCacheTTL
	}
	if c.def == (Location{}) {
		c.def = DefaultLocation()
	}
	c.def.IP = ""
	c.def.Default = true
	c.def.Driver = ""

	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}

	return c, nil
}

// DriverNames returns the names of the drivers in the order they are tried.
func (c *Client) DriverNames() []string {
	names := make([]string, len(c.drivers))
	for i, d := range c.drivers {
		names[i] = d.Name()
	}

	return names
}

// DefaultLocation returns the default location, with an empty IP.
func (c *Client) DefaultLocation() Location { return c.def }

// Locate locates an address given as text (see ParseIP for what is
// accepted). Private, loopback and other reserved addresses resolve to the
// default location without touching any driver. Otherwise the cache is
// consulted, then each driver in order until one answers.
//
// It returns an error wrapping ErrInvalidIP for text that is not an address.
// When every driver failed the error wraps each driver's error as a
// *DriverError (inspect it with errors.Is and errors.As); when they all
// answered "unknown" it wraps ErrNotFound. A canceled context stops the chain
// at once and returns the context's error.
func (c *Client) Locate(ctx context.Context, ip string) (Location, error) {
	addr, err := ParseIP(ip)
	if err != nil {
		return Location{}, err
	}

	return c.LocateAddr(ctx, addr)
}

// LocateAddr is Locate for a parsed address.
func (c *Client) LocateAddr(ctx context.Context, addr netip.Addr) (Location, error) {
	addr = addr.WithZone("").Unmap()
	if !addr.IsValid() {
		return Location{}, fmt.Errorf("%w: the zero address", ErrInvalidIP)
	}

	if !IsPublic(addr) {
		return c.defaultFor(addr.String()), nil
	}

	key := cachePrefix + addr.String()
	if c.cache != nil {
		if loc, ok := c.cache.Get(ctx, key); ok {
			return loc, nil
		}
	}

	var failures []error

	for _, d := range c.drivers {
		if err := ctx.Err(); err != nil {
			return Location{}, err
		}

		loc, err := d.Locate(ctx, addr)
		if err == nil && !loc.IsKnown() {
			err = notFound(addr)
		}

		switch {
		case err == nil:
			loc.IP = addr.String()
			loc.Driver = d.Name()
			loc.Default = false
			if c.cache != nil {
				c.cache.Set(ctx, key, loc, c.ttl)
			}

			return loc, nil
		case ctx.Err() != nil:
			return Location{}, ctx.Err()
		case errors.Is(err, ErrNotFound):
			c.logger.DebugContext(ctx, "geoip driver does not know the address", "driver", d.Name(), "ip", addr.String())
		default:
			c.logger.WarnContext(ctx, "geoip driver failed", "driver", d.Name(), "ip", addr.String(), "error", err)
			failures = append(failures, &DriverError{Driver: d.Name(), Err: err})
		}
	}

	if len(failures) == 0 {
		return Location{}, notFound(addr)
	}

	return Location{}, fmt.Errorf("geoip: could not locate %s: %w", addr, errors.Join(failures...))
}

// LocateOrDefault never fails: an invalid address, a failed chain or an
// unknown address all resolve to the default location (Default is true).
func (c *Client) LocateOrDefault(ctx context.Context, ip string) Location {
	loc, err := c.Locate(ctx, ip)
	if err != nil {
		c.logger.DebugContext(ctx, "geoip lookup failed, using the default location", "error", err)

		return c.defaultFor(clean(ip))
	}

	return loc
}

// LocateAddrOrDefault is LocateOrDefault for a parsed address.
func (c *Client) LocateAddrOrDefault(ctx context.Context, addr netip.Addr) Location {
	loc, err := c.LocateAddr(ctx, addr)
	if err != nil {
		c.logger.DebugContext(ctx, "geoip lookup failed, using the default location", "error", err)

		return c.defaultFor(addr.String())
	}

	return loc
}

func (c *Client) defaultFor(ip string) Location {
	loc := c.def
	loc.IP = ip

	return loc
}
