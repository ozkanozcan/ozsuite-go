package geoip

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/geoip"
	"go.laravel.com/web"
)

func TestLaravelCacheWithoutAnApplicationIsAMiss(t *testing.T) {
	c := laravelCache{logger: discardLogger()}

	if _, ok := c.Get(context.Background(), "k"); ok {
		t.Fatal("a context without an application must be a cache miss, not a panic")
	}
	c.Set(context.Background(), "k", core.Location{City: "X"}, time.Minute) // must not panic
}

func TestClientIP(t *testing.T) {
	for remote, want := range map[string]string{
		"203.0.113.9:4321":   "203.0.113.9",
		"[2001:db8::1]:80":   "2001:db8::1",
		"198.51.100.4":       "198.51.100.4",
		"[::ffff:8.8.8.8]:1": "8.8.8.8",
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = remote

		got, err := ClientIP(web.NewRequest(req))
		if err != nil || got.String() != want {
			t.Errorf("RemoteAddr %q: ClientIP = %v, %v; want %s", remote, got, err, want)
		}
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "pipe"
	if _, err := ClientIP(web.NewRequest(req)); !errors.Is(err, core.ErrInvalidIP) {
		t.Errorf("err = %v, want ErrInvalidIP", err)
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
