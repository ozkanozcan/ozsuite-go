package cloudflare

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ConnectingIPHeader is the header Cloudflare adds with the address of the
// client that connected to it. See
// https://developers.cloudflare.com/fundamentals/reference/http-headers/#cf-connecting-ip
const ConnectingIPHeader = "CF-Connecting-IP"

// ClientIP returns the client address from a CF-Connecting-IP header value,
// but only when the connection really comes from a trusted proxy.
//
// Any client can send a CF-Connecting-IP header, so it is believed only when
// peer, the address of the TCP connection, is inside trusted (Cloudflare's
// ranges plus any proxy of your own in front of the application). It returns
// false when the peer is not trusted, when there is no header, or when the
// header is not an IP address; the caller keeps the peer address then.
func ClientIP(peer netip.Addr, header string, trusted Ranges) (netip.Addr, bool) {
	if !trusted.Contains(peer) {
		return netip.Addr{}, false
	}

	return parseHeader(header)
}

func parseHeader(value string) (netip.Addr, bool) {
	value = strings.TrimSpace(value)
	if address, err := netip.ParseAddr(value); err == nil {
		return address.Unmap(), true
	}
	if addressPort, err := netip.ParseAddrPort(value); err == nil {
		return addressPort.Addr().Unmap(), true
	}

	return netip.Addr{}, false
}

// PeerAddr parses an http.Request.RemoteAddr ("203.0.113.7:4000", "[::1]:80" or
// a bare address) into an address. An IPv4 address written as IPv6 is
// returned as IPv4.
func PeerAddr(remoteAddr string) (netip.Addr, bool) {
	if address, err := netip.ParseAddr(remoteAddr); err == nil {
		return address.Unmap(), true
	}
	if addressPort, err := netip.ParseAddrPort(remoteAddr); err == nil {
		return addressPort.Addr().Unmap(), true
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		if address, err := netip.ParseAddr(host); err == nil {
			return address.Unmap(), true
		}
	}

	return netip.Addr{}, false
}

type clientKey struct{}

// FromContext returns the address Cloudflare reported in CF-Connecting-IP,
// stored by Apply or Middleware when the connection came from Cloudflare.
func FromContext(ctx context.Context) (netip.Addr, bool) {
	address, ok := ctx.Value(clientKey{}).(netip.Addr)

	return address, ok
}

// RealIP returns the real client address of a request: the Cloudflare one when
// Apply or Middleware found one, otherwise the peer address of the connection.
// It returns "" when neither is known.
func RealIP(r *http.Request) string {
	if address, ok := FromContext(r.Context()); ok {
		return address.String()
	}
	if address, ok := PeerAddr(r.RemoteAddr); ok {
		return address.String()
	}

	return ""
}

// Apply applies the Cloudflare rules to one request and returns the request to
// pass on (the original is not modified).
//
//   - For a trusted peer with a valid CF-Connecting-IP header, the address is
//     stored in the context (FromContext) and, when replace is true, becomes
//     the request's RemoteAddr with the connection's port, like the PHP
//     replace_ip option that overwrites REMOTE_ADDR.
//   - For any other peer the CF-Connecting-IP header is removed, so a visitor
//     cannot forge it. The PHP package believes the header from any peer when
//     replace_ip is on; this port does not.
func Apply(r *http.Request, trusted Ranges, replace bool) *http.Request {
	peer, ok := PeerAddr(r.RemoteAddr)
	if !ok {
		return r
	}

	if client, ok := ClientIP(peer, r.Header.Get(ConnectingIPHeader), trusted); ok {
		next := r.WithContext(context.WithValue(r.Context(), clientKey{}, client))
		if replace {
			next.RemoteAddr = netip.AddrPortFrom(client, remotePort(r.RemoteAddr)).String()
		}

		return next
	}

	if !trusted.Contains(peer) && r.Header.Get(ConnectingIPHeader) != "" {
		next := r.Clone(r.Context())
		next.Header.Del(ConnectingIPHeader)

		return next
	}

	return r
}

func remotePort(remoteAddr string) uint16 {
	if addressPort, err := netip.ParseAddrPort(remoteAddr); err == nil {
		return addressPort.Port()
	}

	return 0
}

// Middleware returns a standard net/http middleware that runs Apply with the
// ranges trusted returns for each request. trusted usually serves a cached
// list; see Client.LoadRanges. A nil trusted trusts the bundled ranges.
func Middleware(trusted func(ctx context.Context) Ranges, replace bool) func(http.Handler) http.Handler {
	if trusted == nil {
		bundled := Bundled()
		trusted = func(context.Context) Ranges { return bundled }
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, Apply(r, trusted(r.Context()), replace))
		})
	}
}
