package geoip_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

var london = geoip.Location{ISOCode: "GB", Country: "United Kingdom", City: "London", Lat: 51.5, Lon: -0.09}

func newClient(t *testing.T, cfg geoip.Config, opts ...geoip.Option) *geoip.Client {
	t.Helper()

	c, err := geoip.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestNewValidatesConfig(t *testing.T) {
	var nilDriver geoip.Driver
	tests := map[string]geoip.Config{
		"no drivers":    {},
		"nil driver":    {Drivers: []geoip.Driver{answers("a", london), nilDriver}},
		"negative TTL":  {Drivers: []geoip.Driver{answers("a", london)}, CacheTTL: -time.Second},
		"empty drivers": {Drivers: []geoip.Driver{}},
	}
	for name, cfg := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := geoip.New(cfg); !errors.Is(err, geoip.ErrInvalidConfig) {
				t.Fatalf("err = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestLocateUsesFirstAnsweringDriver(t *testing.T) {
	a := fails("a", geoip.ErrNotFound)
	b := answers("b", london)
	c := answers("c", geoip.Location{City: "Never"})
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{a, b, c}})

	loc, err := client.Locate(context.Background(), " 8.8.8.8 ")
	if err != nil {
		t.Fatal(err)
	}
	if loc.City != "London" || loc.Driver != "b" || loc.IP != "8.8.8.8" || loc.Default {
		t.Fatalf("unexpected location %+v", loc)
	}
	if a.Calls() != 1 || b.Calls() != 1 || c.Calls() != 0 {
		t.Fatalf("calls a=%d b=%d c=%d", a.Calls(), b.Calls(), c.Calls())
	}
	if got := strings.Join(client.DriverNames(), ","); got != "a,b,c" {
		t.Fatalf("DriverNames = %s", got)
	}
}

func TestLocateFallsBackAfterFailure(t *testing.T) {
	boom := errors.New("boom")
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", boom), answers("b", london)}})

	loc, err := client.Locate(context.Background(), "8.8.8.8")
	if err != nil || loc.Driver != "b" {
		t.Fatalf("Locate = %+v, %v", loc, err)
	}
}

func TestLocateAllDriversFail(t *testing.T) {
	apiErr := &geoip.APIError{Driver: "a", StatusCode: 429}
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", apiErr), fails("b", errors.New("boom"))}})

	_, err := client.Locate(context.Background(), "8.8.8.8")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, geoip.ErrRateLimited) {
		t.Error("the error should wrap the first driver's rate limit")
	}
	var de *geoip.DriverError
	if !errors.As(err, &de) || de.Driver != "a" {
		t.Errorf("errors.As DriverError = %+v", de)
	}
	if errors.Is(err, geoip.ErrNotFound) {
		t.Error("failures are not 'not found'")
	}
	if !strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), "8.8.8.8") {
		t.Errorf("error text should mention every failure: %v", err)
	}
}

func TestLocateNobodyKnowsTheAddress(t *testing.T) {
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", geoip.ErrNotFound), answers("b", geoip.Location{IP: "x"})}})

	_, err := client.Locate(context.Background(), "8.8.8.8")
	if !errors.Is(err, geoip.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound (an empty answer counts as unknown)", err)
	}
}

func TestLocateInvalidIP(t *testing.T) {
	d := answers("a", london)
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{d}})

	for _, in := range []string{"", "nope", "1.2.3"} {
		if _, err := client.Locate(context.Background(), in); !errors.Is(err, geoip.ErrInvalidIP) {
			t.Errorf("Locate(%q) err = %v, want ErrInvalidIP", in, err)
		}
	}
	if _, err := client.LocateAddr(context.Background(), netip.Addr{}); !errors.Is(err, geoip.ErrInvalidIP) {
		t.Errorf("zero address err = %v", err)
	}
	if d.Calls() != 0 {
		t.Error("an invalid address must not reach a driver")
	}
}

func TestPrivateAddressesResolveToTheDefault(t *testing.T) {
	d := answers("a", london)
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{d}})

	for _, ip := range []string{"127.0.0.1", "192.168.1.10", "::1", "10.0.0.1", "::ffff:10.0.0.1"} {
		loc, err := client.Locate(context.Background(), ip)
		if err != nil {
			t.Fatalf("%s: %v", ip, err)
		}
		if !loc.Default || loc.City != "New Haven" || loc.Driver != "" {
			t.Errorf("%s: unexpected %+v", ip, loc)
		}
	}
	if d.Calls() != 0 {
		t.Error("private addresses must not reach a driver")
	}

	loc, _ := client.Locate(context.Background(), "::ffff:10.0.0.1")
	if loc.IP != "10.0.0.1" {
		t.Errorf("IP = %q, want the unmapped address", loc.IP)
	}
}

func TestCustomDefaultLocation(t *testing.T) {
	custom := geoip.Location{ISOCode: "TR", Country: "Turkey", City: "Istanbul", Currency: "TRY", IP: "ignored", Driver: "ignored"}
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{answers("a", london)}, Default: custom})

	loc, err := client.Locate(context.Background(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if loc.City != "Istanbul" || !loc.Default || loc.IP != "127.0.0.1" || loc.Driver != "" {
		t.Fatalf("unexpected %+v", loc)
	}
	if client.DefaultLocation().IP != "" {
		t.Error("DefaultLocation has no IP")
	}
}

func TestLocateOrDefault(t *testing.T) {
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", errors.New("down"))}})
	ctx := context.Background()

	for _, in := range []string{"8.8.8.8", "garbage", " 9.9.9.9 "} {
		loc := client.LocateOrDefault(ctx, in)
		if !loc.Default || loc.City != "New Haven" || loc.IP != strings.TrimSpace(in) {
			t.Errorf("LocateOrDefault(%q) = %+v", in, loc)
		}
	}
	if loc := client.LocateAddrOrDefault(ctx, mustAddr(t, "8.8.4.4")); !loc.Default || loc.IP != "8.8.4.4" {
		t.Errorf("LocateAddrOrDefault = %+v", loc)
	}

	ok := newClient(t, geoip.Config{Drivers: []geoip.Driver{answers("a", london)}})
	if loc := ok.LocateOrDefault(ctx, "8.8.8.8"); loc.Default || loc.City != "London" {
		t.Errorf("a working chain should answer, got %+v", loc)
	}
	if loc := ok.LocateAddrOrDefault(ctx, mustAddr(t, "8.8.8.8")); loc.Default {
		t.Errorf("a working chain should answer, got %+v", loc)
	}
}

func TestCacheHitSkipsDrivers(t *testing.T) {
	d := answers("a", london)
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{d}, Cache: geoip.NewMemoryCache(0)})
	ctx := context.Background()

	first, err := client.Locate(ctx, "8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Locate(ctx, "8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	if first != second || d.Calls() != 1 {
		t.Fatalf("calls = %d, first = %+v, second = %+v", d.Calls(), first, second)
	}

	// Private addresses and failures are never cached.
	if _, err := client.Locate(ctx, "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if d.Calls() != 1 {
		t.Error("private addresses must bypass the drivers")
	}
}

type spyCache struct {
	gets, sets int
	ttl        time.Duration
	keys       []string
}

func (s *spyCache) Get(context.Context, string) (geoip.Location, bool) {
	s.gets++
	return geoip.Location{}, false
}
func (s *spyCache) Set(_ context.Context, key string, _ geoip.Location, ttl time.Duration) {
	s.sets++
	s.ttl = ttl
	s.keys = append(s.keys, key)
}

func TestCacheTTLAndKey(t *testing.T) {
	spy := &spyCache{}
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{answers("a", london)}, Cache: spy})
	if _, err := client.Locate(context.Background(), "::ffff:8.8.8.8"); err != nil {
		t.Fatal(err)
	}
	if spy.ttl != geoip.DefaultCacheTTL || len(spy.keys) != 1 || spy.keys[0] != "geoip:8.8.8.8" {
		t.Fatalf("ttl = %v, keys = %v", spy.ttl, spy.keys)
	}

	spy = &spyCache{}
	client = newClient(t, geoip.Config{Drivers: []geoip.Driver{answers("a", london)}, Cache: spy, CacheTTL: time.Minute})
	_, _ = client.Locate(context.Background(), "8.8.8.8")
	if spy.ttl != time.Minute {
		t.Fatalf("ttl = %v, want 1m", spy.ttl)
	}

	spy = &spyCache{}
	client = newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", errors.New("x"))}, Cache: spy})
	_, _ = client.Locate(context.Background(), "8.8.8.8")
	if spy.sets != 0 {
		t.Error("failures must not be cached")
	}
}

func TestContextCancellationStopsTheChain(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := &fakeDriver{name: "a", fn: func(context.Context, netip.Addr) (geoip.Location, error) {
		cancel()

		return geoip.Location{}, errors.New("interrupted")
	}}
	second := answers("b", london)
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{first, second}})

	_, err := client.Locate(ctx, "8.8.8.8")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if second.Calls() != 0 {
		t.Error("the fallback must not run after cancellation")
	}

	canceled, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := client.Locate(canceled, "8.8.8.8"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled before any driver", err)
	}
}

func TestLoggerReportsFailures(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{fails("a", errors.New("down")), fails("b", geoip.ErrNotFound), answers("c", london)}},
		geoip.WithLogger(logger), geoip.WithLogger(nil))

	if _, err := client.Locate(context.Background(), "8.8.8.8"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "geoip driver failed") || !strings.Contains(out, "does not know") {
		t.Errorf("log output = %q", out)
	}
}

func TestClientDoesNotShareTheDriverSlice(t *testing.T) {
	drivers := []geoip.Driver{answers("a", london)}
	client := newClient(t, geoip.Config{Drivers: drivers})
	drivers[0] = answers("changed", london)

	if client.DriverNames()[0] != "a" {
		t.Error("changing the caller's slice must not change the client")
	}
}
