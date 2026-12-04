package geocoder_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/geocoder"
)

func newGeocoder(t *testing.T, cfg geocoder.Config) *geocoder.Geocoder {
	t.Helper()

	return must(geocoder.New(cfg))
}

func TestNewNeedsAProvider(t *testing.T) {
	if _, err := geocoder.New(geocoder.Config{}); !errors.Is(err, geocoder.ErrNoProvider) {
		t.Errorf("err = %v", err)
	}
	if _, err := geocoder.New(geocoder.Config{Providers: []geocoder.Provider{nil}}); !errors.Is(err, geocoder.ErrNoProvider) {
		t.Errorf("nil provider err = %v", err)
	}
}

func TestUsingSelectsAProviderOnACopy(t *testing.T) {
	first, second := &stub{name: "first", n: 1}, &stub{name: "second", n: 1}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{first, second}})
	ctx := context.Background()

	if g.Name() != "first" || strings.Join(g.ProviderNames(), ",") != "first,second" {
		t.Errorf("name = %s %v", g.Name(), g.ProviderNames())
	}
	if _, err := g.Geocode(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	other := must(g.Using("second"))
	if _, err := other.Geocode(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if first.calls() != 1 || second.calls() != 1 || g.Name() != "first" || other.Name() != "second" {
		t.Errorf("calls = %d %d, names = %s %s", first.calls(), second.calls(), g.Name(), other.Name())
	}
	if _, err := g.Using("nope"); !errors.Is(err, geocoder.ErrProviderNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestLimitAndLocaleFillInWhatTheQueryLeavesUnset(t *testing.T) {
	s := &stub{name: "s", n: 10}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{s}, Locale: "tr"})
	ctx := context.Background()

	if g.Limit() != 5 || g.Locale() != "tr" {
		t.Errorf("limit = %d, locale = %s", g.Limit(), g.Locale())
	}
	if r := must(g.Geocode(ctx, "a")); len(r) != 5 {
		t.Errorf("len = %d", len(r))
	}
	if r := must(g.WithLimit(2).WithLocale("de").Geocode(ctx, "a")); len(r) != 2 {
		t.Errorf("len = %d", len(r))
	}
	if r := must(g.GeocodeQuery(ctx, geocoder.NewGeocodeQuery("a").WithLimit(7).WithLocale("fr"))); len(r) != 7 {
		t.Errorf("explicit limit len = %d", len(r))
	}
	if s.seen[0].Locale != "tr" || s.seen[0].Limit != 5 || s.seen[1].Locale != "de" || s.seen[1].Limit != 2 || s.seen[2].Locale != "fr" || s.seen[2].Limit != 7 {
		t.Errorf("seen = %+v", s.seen)
	}
	if g.Limit() != 5 {
		t.Error("the shared geocoder changed")
	}
}

func TestResultsAreCachedPerProviderAndQuery(t *testing.T) {
	s := &stub{name: "s", n: 1}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{s}, Cache: geocoder.NewMemoryCache(0)})
	ctx := context.Background()

	for range 3 {
		if r := must(g.Geocode(ctx, "Ankara")); len(r) != 1 {
			t.Fatalf("len = %d", len(r))
		}
	}
	if s.calls() != 1 {
		t.Errorf("calls = %d", s.calls())
	}
	_, _ = g.Geocode(ctx, "  ANKARA ")
	if s.calls() != 1 {
		t.Errorf("case and whitespace made a new query: %d", s.calls())
	}
	_, _ = g.WithLocale("tr").Geocode(ctx, "Ankara")
	if s.calls() != 2 {
		t.Errorf("locale did not make a new query: %d", s.calls())
	}
	_, _ = g.Reverse(ctx, 1, 2)
	_, _ = g.Reverse(ctx, 1, 2)
	if s.calls() != 3 {
		t.Errorf("reverse calls = %d", s.calls())
	}
}

func TestWithoutCacheSkipsTheCacheForThatCopyOnly(t *testing.T) {
	s := &stub{name: "s", n: 1}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{s}, Cache: geocoder.NewMemoryCache(0)})
	ctx := context.Background()

	_, _ = g.WithoutCache().Geocode(ctx, "a")
	_, _ = g.WithoutCache().Geocode(ctx, "a")
	if s.calls() != 2 {
		t.Errorf("calls = %d", s.calls())
	}
	_, _ = g.Geocode(ctx, "a")
	_, _ = g.Geocode(ctx, "a")
	if s.calls() != 3 {
		t.Errorf("calls = %d", s.calls())
	}
}

func TestEmptyAnswersAndErrorsAreNotCached(t *testing.T) {
	empty := &stub{name: "empty"}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{empty}, Cache: geocoder.NewMemoryCache(0)})
	_, _ = g.Geocode(context.Background(), "a")
	_, _ = g.Geocode(context.Background(), "a")
	if empty.calls() != 2 {
		t.Errorf("empty calls = %d", empty.calls())
	}

	broken := &stub{name: "broken", err: errors.New("boom")}
	g = newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{broken}, Cache: geocoder.NewMemoryCache(0)})
	if _, err := g.Geocode(context.Background(), "a"); err == nil {
		t.Error("expected an error")
	}
	_, _ = g.Geocode(context.Background(), "a")
	if broken.calls() != 2 {
		t.Errorf("broken calls = %d", broken.calls())
	}
}

// collidingCache answers every key with the entry of another query.
type collidingCache struct{ deleted int }

func (c *collidingCache) Get(context.Context, string) (string, bool) {
	return `{"key":"geocode|someone else","value":[{"locality":"wrong"}]}`, true
}
func (*collidingCache) Set(context.Context, string, string, time.Duration) {}
func (c *collidingCache) Delete(context.Context, string)                   { c.deleted++ }

func TestACacheEntryForAnotherQueryIsIgnored(t *testing.T) {
	s := &stub{name: "s", n: 1}
	c := &collidingCache{}
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{s}, Cache: c})
	r := must(g.Geocode(context.Background(), "mine"))

	if s.calls() != 1 || r[0].Locality != "mine" || c.deleted != 1 {
		t.Errorf("calls = %d, locality = %s, deleted = %d", s.calls(), r[0].Locality, c.deleted)
	}
}

func TestMemoryCacheExpiresAndEvicts(t *testing.T) {
	ctx := context.Background()
	c := geocoder.NewMemoryCache(2)

	c.Set(ctx, "a", "1", 30*time.Millisecond)
	c.Set(ctx, "b", "2", time.Hour)
	c.Set(ctx, "c", "3", time.Hour) // full: the entry expiring soonest ("a") goes
	if _, ok := c.Get(ctx, "a"); ok {
		t.Error("a should be evicted")
	}
	if v, ok := c.Get(ctx, "c"); !ok || v != "3" {
		t.Error("c missing")
	}
	c.Delete(ctx, "b")
	if c.Len() != 1 {
		t.Errorf("len = %d", c.Len())
	}
	c.Set(ctx, "d", "4", 20*time.Millisecond)
	time.Sleep(60 * time.Millisecond)
	if _, ok := c.Get(ctx, "d"); ok {
		t.Error("d should have expired")
	}
}

func TestTheChainReturnsTheFirstNonEmptyAnswerAndSkipsFailures(t *testing.T) {
	broken := &stub{name: "broken", err: errors.New("down")}
	empty := &stub{name: "empty"}
	good := &stub{name: "good", n: 2}
	never := &stub{name: "never", n: 1}
	chain := geocoder.NewChain(nil, broken, empty, good, never)
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{chain}})
	ctx := context.Background()

	if strings.Join(chain.ProviderNames(), ",") != "broken,empty,good,never" || chain.Name() != "chain" {
		t.Errorf("names = %v", chain.ProviderNames())
	}
	r := must(g.Geocode(ctx, "a"))
	if len(r) != 2 || r[0].ProvidedBy != "good" || empty.calls() != 1 || never.calls() != 0 {
		t.Errorf("r = %+v, empty = %d, never = %d", r, empty.calls(), never.calls())
	}
	if r := must(g.Reverse(ctx, 1, 2)); len(r) != 2 {
		t.Errorf("reverse len = %d", len(r))
	}
}

func TestAChainIsEmptyWhenSomeoneAnsweredAndAnErrorWhenEveryoneFailed(t *testing.T) {
	ctx := context.Background()
	answered := geocoder.NewChain(nil, &stub{name: "broken", err: errors.New("down")}, &stub{name: "empty"})
	if r, err := answered.Geocode(ctx, geocoder.NewGeocodeQuery("a")); err != nil || len(r) != 0 {
		t.Errorf("answered = %v, %v", r, err)
	}

	failed := geocoder.NewChain(nil, &stub{name: "one", err: errors.New("down")}, &stub{name: "two", err: &geocoder.APIError{Provider: "two", StatusCode: 401}})
	_, err := failed.Geocode(ctx, geocoder.NewGeocodeQuery("a"))
	var chainErr *geocoder.ChainError
	var provErr *geocoder.ProviderError
	if !errors.As(err, &chainErr) || !errors.As(err, &provErr) || len(chainErr.Failures) != 2 {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, geocoder.ErrAuth) || !strings.Contains(err.Error(), "one: down") {
		t.Errorf("err = %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := answered.Geocode(cancelled, geocoder.NewGeocodeQuery("a")); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
}

func TestBadCoordinatesAreErrors(t *testing.T) {
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{&stub{name: "s", n: 1}}})
	for _, c := range [][2]float64{{91, 0}, {0, 181}, {-90.5, 0}} {
		if _, err := g.Reverse(context.Background(), c[0], c[1]); !errors.Is(err, geocoder.ErrInvalidArgument) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if _, err := geocoder.NewCoordinates(90, 180); err != nil {
		t.Error(err)
	}
}

func TestResultsDumpInEveryFormat(t *testing.T) {
	g := newGeocoder(t, geocoder.Config{Providers: []geocoder.Provider{&stub{name: "s", n: 2}}})
	r := must(g.Geocode(context.Background(), "a"))

	for _, f := range []string{"geojson", "gpx", "kml", "wkb", "wkt"} {
		if d, err := r.Dump(f); err != nil || len(d) != 2 {
			t.Errorf("%s: %v, %v", f, d, err)
		}
	}
	if d, _ := r.Dump("wkt"); d[0] != "POINT(20 10)" {
		t.Errorf("wkt = %s", d[0])
	}
	if j, ok := r.JSON(); !ok || !strings.Contains(j, `"Feature"`) {
		t.Errorf("json = %s", j)
	}
	if !strings.Contains(r.FeatureCollection(), "FeatureCollection") {
		t.Error("collection")
	}
	_, err := r.Dump("csv")
	if !errors.Is(err, geocoder.ErrInvalidDumper) || !strings.Contains(err.Error(), "Valid dumpers are: geojson, gpx, kml, wkb, wkt") {
		t.Errorf("err = %v", err)
	}
	if _, ok := (geocoder.Results{}).JSON(); ok {
		t.Error("empty results have no JSON")
	}
	if _, ok := (geocoder.Results{}).First(); ok {
		t.Error("empty results have no first")
	}
}
