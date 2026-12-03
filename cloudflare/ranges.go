package cloudflare

import (
	"fmt"
	"net/netip"
	"strings"
)

// IPVersion selects which Cloudflare lists to load, like the IP_VERSION_*
// constants of the PHP package. The values combine: IPv4|IPv6 is IPAny.
type IPVersion uint8

const (
	// IPv4 loads only the IPv4 list (IP_VERSION_4).
	IPv4 IPVersion = 1 << iota
	// IPv6 loads only the IPv6 list (IP_VERSION_6).
	IPv6
	// IPAny loads both lists (IP_VERSION_ANY).
	IPAny = IPv4 | IPv6
)

// BundledIPv4 is Cloudflare's IPv4 list from https://www.cloudflare.com/ips-v4, as of 2026-12-03.
var BundledIPv4 = []string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
}

// BundledIPv6 is Cloudflare's IPv6 list from https://www.cloudflare.com/ips-v6, as of 2026-12-03.
var BundledIPv6 = []string{
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
}

// Ranges is a set of IP networks, such as Cloudflare's proxies. The zero value
// is an empty set. A Ranges is not safe for concurrent modification, but is
// safe to read from many goroutines once built.
type Ranges struct {
	networks []netip.Prefix
}

// ParseRanges parses addresses and CIDR ranges. A bare address becomes a
// single-host network. Blank entries are skipped and whitespace is trimmed.
// Parsing is strict: an entry that is neither an address nor a range is an
// error wrapping ErrInvalidRange, so a broken answer never silently shrinks
// the trusted set.
func ParseRanges(entries ...string) (Ranges, error) {
	var ranges Ranges
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		network, err := parseNetwork(entry)
		if err != nil {
			return Ranges{}, err
		}
		ranges.networks = append(ranges.networks, network)
	}

	return ranges, nil
}

// ParseRangesText parses a response body with one range per line, as
// Cloudflare serves it. CRLF line ends and blank lines are fine.
func ParseRangesText(text string) (Ranges, error) {
	return ParseRanges(strings.Split(text, "\n")...)
}

// Bundled returns the Cloudflare ranges bundled with this release
// (BundledIPv4 and BundledIPv6), a fallback for when the live list cannot be
// fetched.
func Bundled() Ranges {
	ranges, _ := ParseRanges(append(append([]string(nil), BundledIPv4...), BundledIPv6...)...)

	return ranges
}

func parseNetwork(entry string) (netip.Prefix, error) {
	if prefix, err := netip.ParsePrefix(entry); err == nil {
		return prefix.Masked(), nil
	}
	if address, err := netip.ParseAddr(entry); err == nil {
		address = address.Unmap()

		return netip.PrefixFrom(address, address.BitLen()), nil
	}

	return netip.Prefix{}, fmt.Errorf("%w: %q isn't an IP address or network, such as 173.245.48.0/20", ErrInvalidRange, entry)
}

// Contains reports whether address falls inside any network. An IPv4 address
// written as IPv6 (::ffff:173.245.48.1) matches the IPv4 networks.
func (r Ranges) Contains(address netip.Addr) bool {
	address = address.Unmap()
	for _, network := range r.networks {
		if network.Contains(address) {
			return true
		}
	}

	return false
}

// Merge returns r with the networks of other added, skipping duplicates (the
// PHP middleware merges the always trusted proxies and uniques the result).
func (r Ranges) Merge(other Ranges) Ranges {
	merged := Ranges{networks: append([]netip.Prefix(nil), r.networks...)}
	for _, network := range other.networks {
		if !merged.has(network) {
			merged.networks = append(merged.networks, network)
		}
	}

	return merged
}

func (r Ranges) has(network netip.Prefix) bool {
	for _, have := range r.networks {
		if have == network {
			return true
		}
	}

	return false
}

// Strings returns the networks as text, in the form ParseRanges and
// laravel.Middleware.Proxies accept.
func (r Ranges) Strings() []string {
	out := make([]string, 0, len(r.networks))
	for _, network := range r.networks {
		out = append(out, network.String())
	}

	return out
}

// Len returns how many networks the set holds.
func (r Ranges) Len() int { return len(r.networks) }

// Empty reports whether the set has no networks.
func (r Ranges) Empty() bool { return len(r.networks) == 0 }
