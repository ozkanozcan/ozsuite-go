package cloudflare_test

import (
	"net/netip"
	"testing"
)

func mustAddr(t *testing.T, text string) netip.Addr {
	t.Helper()

	address, err := netip.ParseAddr(text)
	if err != nil {
		t.Fatal(err)
	}

	return address
}
