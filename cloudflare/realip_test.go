package cloudflare_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/cloudflare"
)

func TestClientIPBelievedOnlyFromTrustedPeer(t *testing.T) {
	trusted := cloudflare.Bundled()

	got, ok := cloudflare.ClientIP(netip.MustParseAddr("173.245.48.10"), "203.0.113.9", trusted)
	if !ok || got.String() != "203.0.113.9" {
		t.Fatalf("trusted peer: %v %v", got, ok)
	}
	if _, ok := cloudflare.ClientIP(netip.MustParseAddr("198.51.100.7"), "203.0.113.9", trusted); ok {
		t.Fatal("an untrusted peer must not be believed")
	}
}

func TestClientIPInvalidHeader(t *testing.T) {
	trusted := cloudflare.Bundled()
	edge := netip.MustParseAddr("173.245.48.10")

	for _, header := range []string{"", "not-an-ip", "  "} {
		if _, ok := cloudflare.ClientIP(edge, header, trusted); ok {
			t.Errorf("header %q should give nothing", header)
		}
	}
}

func TestClientIPTrimmedAndCanonical(t *testing.T) {
	trusted := cloudflare.Bundled()
	edge := netip.MustParseAddr("2606:4700::1")

	got, ok := cloudflare.ClientIP(edge, " 2001:db8::7 ", trusted)
	if !ok || got.String() != "2001:db8::7" {
		t.Errorf("got %v %v", got, ok)
	}
	got, ok = cloudflare.ClientIP(edge, "::ffff:203.0.113.9", trusted)
	if !ok || got.String() != "203.0.113.9" {
		t.Errorf("mapped: got %v %v", got, ok)
	}
}

func TestOwnProxyCanBeTrusted(t *testing.T) {
	own, _ := cloudflare.ParseRanges("10.0.0.0/8")
	trusted := cloudflare.Bundled().Merge(own)

	if got, ok := cloudflare.ClientIP(netip.MustParseAddr("10.4.4.4"), "203.0.113.9", trusted); !ok || got.String() != "203.0.113.9" {
		t.Fatalf("got %v %v", got, ok)
	}
}

func TestPeerAddr(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7:4000":    "203.0.113.7",
		"[2001:db8::1]:80":    "2001:db8::1",
		"203.0.113.7":         "203.0.113.7",
		"[::ffff:10.0.0.1]:1": "10.0.0.1",
	} {
		got, ok := cloudflare.PeerAddr(in)
		if !ok || got.String() != want {
			t.Errorf("PeerAddr(%q) = %v %v, want %s", in, got, ok, want)
		}
	}
	if _, ok := cloudflare.PeerAddr("garbage"); ok {
		t.Error("garbage should not parse")
	}
}

func serve(t *testing.T, replace bool, remoteAddr, header string) (realIP, remote, seen string) {
	t.Helper()

	handler := cloudflare.Middleware(nil, replace)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		realIP, remote, seen = cloudflare.RealIP(r), r.RemoteAddr, r.Header.Get(cloudflare.ConnectingIPHeader)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = remoteAddr
	if header != "" {
		request.Header.Set("cf-connecting-ip", header)
	}
	handler.ServeHTTP(httptest.NewRecorder(), request)

	return realIP, remote, seen
}

func TestMiddlewareCloudflarePeer(t *testing.T) {
	realIP, remote, seen := serve(t, false, "173.245.48.10:4000", "203.0.113.9")
	if realIP != "203.0.113.9" || remote != "173.245.48.10:4000" || seen != "203.0.113.9" {
		t.Errorf("no replace: %q %q %q", realIP, remote, seen)
	}

	realIP, remote, _ = serve(t, true, "173.245.48.10:4000", "203.0.113.9")
	if realIP != "203.0.113.9" || remote != "203.0.113.9:4000" {
		t.Errorf("replace: %q %q", realIP, remote)
	}
}

func TestMiddlewareForgedHeaderIsRemoved(t *testing.T) {
	realIP, remote, seen := serve(t, true, "198.51.100.7:4000", "203.0.113.9")
	if realIP != "198.51.100.7" || remote != "198.51.100.7:4000" || seen != "" {
		t.Errorf("forged: %q %q %q", realIP, remote, seen)
	}
}

func TestMiddlewareDoesNotModifyTheCallersRequest(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "198.51.100.7:4000"
	request.Header.Set("CF-Connecting-IP", "203.0.113.9")

	_ = cloudflare.Apply(request, cloudflare.Bundled(), true)

	if request.Header.Get("CF-Connecting-IP") == "" {
		t.Fatal("Apply must clone before removing the header")
	}
}

func TestMiddlewareCloudflarePeerWithoutHeaderKeepsAddress(t *testing.T) {
	realIP, remote, _ := serve(t, true, "173.245.48.10:4000", "")
	if realIP != "173.245.48.10" || remote != "173.245.48.10:4000" {
		t.Errorf("got %q %q", realIP, remote)
	}
	realIP, _, _ = serve(t, true, "173.245.48.10:4000", "garbage")
	if realIP != "173.245.48.10" {
		t.Errorf("garbage header: %q", realIP)
	}
}

func TestMiddlewareUsesTheGivenRanges(t *testing.T) {
	own, _ := cloudflare.ParseRanges("10.0.0.0/8")
	handler := cloudflare.Middleware(func(context.Context) cloudflare.Ranges { return own }, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(cloudflare.RealIP(r)))
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1"
	request.Header.Set("CF-Connecting-IP", "203.0.113.9")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Body.String() != "203.0.113.9" {
		t.Errorf("body = %q", recorder.Body.String())
	}
}
