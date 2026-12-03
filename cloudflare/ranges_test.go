package cloudflare_test

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/cloudflare"
)

func addr(t *testing.T, text string) netip.Addr {
	t.Helper()

	address, err := netip.ParseAddr(text)
	if err != nil {
		t.Fatalf("bad address %q: %v", text, err)
	}

	return address
}

func TestParseRangesCIDRAndBareAddresses(t *testing.T) {
	ranges, err := cloudflare.ParseRanges("173.245.48.0/20", " 2400:cb00::/32 ", "", "10.1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if ranges.Len() != 3 {
		t.Fatalf("Len = %d, want 3", ranges.Len())
	}
	for _, in := range []string{"173.245.48.9", "2400:cb00::1", "10.1.2.3"} {
		if !ranges.Contains(addr(t, in)) {
			t.Errorf("%s should be inside", in)
		}
	}
	if ranges.Contains(addr(t, "10.1.2.4")) {
		t.Error("10.1.2.4 is not a member")
	}
}

func TestInvalidEntryNamesItself(t *testing.T) {
	_, err := cloudflare.ParseRanges("173.245.48.0/20", "proxy.internal")
	if !errors.Is(err, cloudflare.ErrInvalidRange) || !strings.Contains(err.Error(), "proxy.internal") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRangesTextHandlesCRLF(t *testing.T) {
	ranges, err := cloudflare.ParseRangesText("173.245.48.0/20\r\n\r\n103.21.244.0/22\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := ranges.Strings(); !slices.Equal(got, []string{"173.245.48.0/20", "103.21.244.0/22"}) {
		t.Errorf("Strings = %v", got)
	}
}

func TestEmptyText(t *testing.T) {
	ranges, err := cloudflare.ParseRangesText("")
	if err != nil || !ranges.Empty() || ranges.Contains(addr(t, "173.245.48.1")) {
		t.Fatalf("ranges = %+v, err = %v", ranges, err)
	}
}

func TestIPv4MappedIPv6MatchesIPv4Networks(t *testing.T) {
	ranges := cloudflare.Bundled()

	if !ranges.Contains(addr(t, "::ffff:173.245.48.1")) {
		t.Error("::ffff:173.245.48.1 should match")
	}
	if ranges.Contains(addr(t, "::ffff:198.51.100.1")) {
		t.Error("::ffff:198.51.100.1 should not match")
	}
}

func TestBundledSnapshot(t *testing.T) {
	ranges := cloudflare.Bundled()

	if want := len(cloudflare.BundledIPv4) + len(cloudflare.BundledIPv6); ranges.Len() != want {
		t.Fatalf("Len = %d, want %d", ranges.Len(), want)
	}
	for in, want := range map[string]bool{"104.16.0.1": true, "2606:4700::1111": true, "8.8.8.8": false, "2001:4860:4860::8888": false} {
		if got := ranges.Contains(addr(t, in)); got != want {
			t.Errorf("Contains(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestMergeSkipsDuplicatesAndDoesNotMutate(t *testing.T) {
	a, _ := cloudflare.ParseRanges("10.0.0.0/8")
	b, _ := cloudflare.ParseRanges("10.0.0.0/8", "192.168.0.0/16")

	merged := a.Merge(b)

	if got := merged.Strings(); !slices.Equal(got, []string{"10.0.0.0/8", "192.168.0.0/16"}) {
		t.Errorf("merged = %v", got)
	}
	if a.Len() != 1 {
		t.Errorf("Merge changed its receiver: %v", a.Strings())
	}
}

func TestNonCanonicalPrefixIsMasked(t *testing.T) {
	ranges, err := cloudflare.ParseRanges("10.1.2.3/8")
	if err != nil || ranges.Strings()[0] != "10.0.0.0/8" {
		t.Fatalf("ranges = %v, err = %v", ranges.Strings(), err)
	}
}

func TestIPVersionFlags(t *testing.T) {
	if cloudflare.IPAny != cloudflare.IPv4|cloudflare.IPv6 || cloudflare.IPv4 == cloudflare.IPv6 {
		t.Fatal("IPAny must be IPv4|IPv6")
	}
}
