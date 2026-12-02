package geoip

import (
	"fmt"
	"net/netip"
	"strings"
)

// ParseIP parses an IPv4 or IPv6 address, ignoring surrounding spaces, an
// IPv6 zone and the IPv4-mapped form (::ffff:1.2.3.4 becomes 1.2.3.4). It
// returns an error wrapping ErrInvalidIP for anything else.
func ParseIP(s string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: %q", ErrInvalidIP, s)
	}

	return addr.WithZone("").Unmap(), nil
}

// IsPublic reports whether an address can be looked up in a geolocation
// service. It is false for the invalid address and for loopback, private,
// link-local, carrier-grade NAT, documentation, benchmarking, multicast,
// unspecified, broadcast and other reserved ranges.
func IsPublic(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.WithZone("").Unmap()

	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return false
	}

	if addr.Is4() {
		b := addr.As4()

		switch {
		case b[0] == 0: // 0.0.0.0/8 "this network"
			return false
		case b[0] == 100 && b[1]&0xc0 == 64: // 100.64.0.0/10 carrier-grade NAT
			return false
		case b[0] == 192 && b[1] == 0 && b[2] == 0: // 192.0.0.0/24 IETF protocol assignments
			return false
		case b[0] == 192 && b[1] == 0 && b[2] == 2: // 192.0.2.0/24 TEST-NET-1
			return false
		case b[0] == 198 && b[1]&0xfe == 18: // 198.18.0.0/15 benchmarking
			return false
		case b[0] == 198 && b[1] == 51 && b[2] == 100: // 198.51.100.0/24 TEST-NET-2
			return false
		case b[0] == 203 && b[1] == 0 && b[2] == 113: // 203.0.113.0/24 TEST-NET-3
			return false
		case b[0] >= 240: // 240.0.0.0/4 reserved, includes the broadcast address
			return false
		}

		return true
	}

	b := addr.As16()

	// 2001:db8::/32 documentation
	return !(b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x0d && b[3] == 0xb8)
}
