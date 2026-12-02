package geoip

import (
	"fmt"
	"net/netip"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/geoip"
	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// ClientIP returns the address of the client that made r. It is r.IP(), so it
// follows the framework's trusted proxy handling: X-Forwarded-For counts only
// when the request came through a proxy listed in the Proxies of the
// application's middleware options (or on Laravel Cloud). The returned error
// wraps ErrInvalidIP when there is no usable address.
func ClientIP(r *web.Request) (netip.Addr, error) {
	raw := strings.TrimSpace(r.IP())
	if addr, err := core.ParseIP(raw); err == nil {
		return addr, nil
	}
	if ap, err := netip.ParseAddrPort(raw); err == nil {
		return ap.Addr().WithZone("").Unmap(), nil
	}

	return netip.Addr{}, fmt.Errorf("%w: %q", core.ErrInvalidIP, raw)
}

// Locate returns the location of the client that made r. It never fails:
// private and local clients, an unusable client address and failed lookups all
// resolve to the default location (Location.Default is true). Use [TryLocate]
// when you want the error.
//
//	loc := geoip.Locate(r)
//	fmt.Println(loc.City, loc.Timezone, loc.Currency)
func Locate(r *web.Request) Location {
	loc, err := TryLocate(r)
	if err == nil {
		return loc
	}

	s := stateOf(r)
	if s == nil {
		return core.DefaultLocation()
	}
	def := s.client.DefaultLocation()
	def.IP = strings.TrimSpace(r.IP())

	return def
}

// TryLocate is like [Locate] but returns the error of a failed lookup: it
// wraps ErrInvalidIP for an unusable client address, ErrNotFound when no
// driver knows the address and a *DriverError for each failing driver. Private
// and local clients are not an error, they get the default location. It
// returns ErrNotRegistered when the package is not installed.
func TryLocate(r *web.Request) (Location, error) {
	s := stateOf(r)
	if s == nil {
		return Location{}, ErrNotRegistered
	}

	addr, err := ClientIP(r)
	if err != nil {
		return Location{}, err
	}

	if s.cfg.TrustCloudflare && core.IsPublic(addr) {
		if loc, ok := core.LocationFromCloudflare(r.Header, addr.String()); ok {
			return loc, nil
		}
	}

	return s.client.LocateAddr(r, addr)
}

func stateOf(r *web.Request) *state {
	return laravel.ServicesOf[*Package](r).state.Load()
}
