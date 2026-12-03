package cloudflare_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/cloudflare"
)

type fake struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
}

func serveLists(t *testing.T, lists map[string]string, status int) *fake {
	t.Helper()

	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.paths = append(f.paths, r.URL.Path)
		f.mu.Unlock()

		body, ok := lists[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.Close)

	return f
}

func client(t *testing.T, f *fake, change ...func(*cloudflare.Config)) *cloudflare.Client {
	t.Helper()

	cfg := cloudflare.DefaultConfig()
	cfg.URL = f.URL
	for _, c := range change {
		c(&cfg)
	}
	c, err := cloudflare.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestLoadIPv4(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "0.0.0.0/20"}, 0)

	got, err := client(t, f).Load(context.Background(), cloudflare.IPv4)
	if err != nil || !slices.Equal(got, []string{"0.0.0.0/20"}) {
		t.Fatalf("got %v, err %v", got, err)
	}
	if !slices.Equal(f.paths, []string{"/ips-v4"}) {
		t.Errorf("paths = %v", f.paths)
	}
}

func TestLoadIPv6(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v6": "::1/32"}, 0)

	got, err := client(t, f).Load(context.Background(), cloudflare.IPv6)
	if err != nil || !slices.Equal(got, []string{"::1/32"}) {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestLoadAllIPv4First(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "0.0.0.0/20\n1.1.1.0/24\n", "/ips-v6": "::1/32\n"}, 0)

	got, err := client(t, f).Load(context.Background(), cloudflare.IPAny)
	if err != nil || !slices.Equal(got, []string{"0.0.0.0/20", "1.1.1.0/24", "::1/32"}) {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestLoadZeroVersionLoadsNothing(t *testing.T) {
	f := serveLists(t, nil, 0)

	got, err := client(t, f).Load(context.Background(), 0)
	if err != nil || len(got) != 0 || len(f.paths) != 0 {
		t.Fatalf("got %v, err %v, requests %v (PHP load(0) returns an empty list)", got, err, f.paths)
	}
}

func TestLoadRanges(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "173.245.48.0/20\r\n", "/ips-v6": "2400:cb00::/32"}, 0)

	ranges, err := client(t, f).LoadRanges(context.Background(), cloudflare.IPAny)
	if err != nil || ranges.Len() != 2 {
		t.Fatalf("ranges = %v, err %v", ranges.Strings(), err)
	}
}

func TestCustomPathsAndTrailingSlash(t *testing.T) {
	f := serveLists(t, map[string]string{"/v4.txt": "9.9.9.0/24"}, 0)
	c := client(t, f, func(cfg *cloudflare.Config) { cfg.URL += "/"; cfg.IPv4Path = "/v4.txt" })

	got, err := c.Load(context.Background(), cloudflare.IPv4)
	if err != nil || !slices.Equal(got, []string{"9.9.9.0/24"}) {
		t.Fatalf("got %v, err %v", got, err)
	}
	if c.Endpoint("ips-v6") != f.URL+"/ips-v6" {
		t.Errorf("Endpoint = %q", c.Endpoint("ips-v6"))
	}
}

func TestServerErrorIsTypedWithStatus(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "x"}, http.StatusInternalServerError)

	_, err := client(t, f).Load(context.Background(), cloudflare.IPv4)

	var status *cloudflare.StatusError
	if !errors.Is(err, cloudflare.ErrLoad) || !errors.As(err, &status) || status.Status != 500 {
		t.Fatalf("err = %v", err)
	}
}

func TestUnreachableServerWrapsErrLoad(t *testing.T) {
	f := serveLists(t, nil, 0)
	c := client(t, f, func(cfg *cloudflare.Config) { cfg.URL = "http://127.0.0.1:1"; cfg.Timeout = 500 * time.Millisecond })

	_, err := c.Load(context.Background(), cloudflare.IPv4)
	if !errors.Is(err, cloudflare.ErrLoad) {
		t.Fatalf("err = %v", err)
	}
}

func TestAnswerThatIsNotAListIsRefused(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "<html>Blocked</html>"}, 0)

	_, err := client(t, f).Load(context.Background(), cloudflare.IPv4)
	if !errors.Is(err, cloudflare.ErrLoad) || !errors.Is(err, cloudflare.ErrInvalidRange) {
		t.Fatalf("err = %v", err)
	}
}

func TestCanceledContext(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "0.0.0.0/20"}, 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client(t, f).Load(ctx, cloudflare.IPv4); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestWithHTTPClient(t *testing.T) {
	f := serveLists(t, map[string]string{"/ips-v4": "0.0.0.0/20"}, 0)
	cfg := cloudflare.DefaultConfig()
	cfg.URL = f.URL
	c, err := cloudflare.New(cfg, cloudflare.WithHTTPClient(f.Client()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Load(context.Background(), cloudflare.IPv4); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfig(t *testing.T) {
	for name, change := range map[string]func(*cloudflare.Config){
		"url":     func(c *cloudflare.Config) { c.URL = "ftp://x" },
		"no host": func(c *cloudflare.Config) { c.URL = "https://" },
		"path":    func(c *cloudflare.Config) { c.IPv4Path = " " },
		"timeout": func(c *cloudflare.Config) { c.Timeout = -1 },
	} {
		cfg := cloudflare.DefaultConfig()
		change(&cfg)
		if _, err := cloudflare.New(cfg); !errors.Is(err, cloudflare.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := cloudflare.DefaultConfig()
	if cfg.URL != "https://www.cloudflare.com" || cfg.IPv4Path != "ips-v4" || cfg.IPv6Path != "ips-v6" || cfg.Timeout != 10*time.Second {
		t.Errorf("cfg = %+v", cfg)
	}
}
