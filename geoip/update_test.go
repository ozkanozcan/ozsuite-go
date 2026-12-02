package geoip_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

// archive builds a tar.gz holding the given files (name -> content).
func archive(t *testing.T, files map[string][]byte, order ...string) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range order {
		data := files[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func testDatabaseBytes(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile(testDatabase)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestUpdaterDownloadsAndInstalls(t *testing.T) {
	db := testDatabaseBytes(t)
	body := archive(t, map[string][]byte{"GeoLite2-City_20260101/COPYRIGHT.txt": []byte("c"), "GeoLite2-City_20260101/GeoLite2-City.mmdb": db},
		"GeoLite2-City_20260101/COPYRIGHT.txt", "GeoLite2-City_20260101/GeoLite2-City.mmdb")

	var got recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		got = recorded{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, User: user, Pass: pass}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	target := filepath.Join(t.TempDir(), "nested", "city.mmdb")
	u, err := geoip.NewUpdater(geoip.UpdaterConfig{AccountID: "42", LicenseKey: "lic-key", Edition: "GeoLite2-City", Target: target, URL: srv.URL + "/geoip/databases/"})
	if err != nil {
		t.Fatal(err)
	}

	report, err := u.Update(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Path != target || report.Bytes != int64(len(db)) {
		t.Fatalf("report = %+v", report)
	}
	if got.Method != "GET" || got.Path != "/geoip/databases/GeoLite2-City/download" || got.Query != "suffix=tar.gz" || got.User != "42" || got.Pass != "lic-key" {
		t.Errorf("request = %+v", got)
	}

	installed, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(installed, db) {
		t.Fatalf("installed file differs: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}

	// The installed file works with the driver.
	driver, _ := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: target})
	if loc, err := driver.Locate(context.Background(), mustAddr(t, "2.125.160.216")); err != nil || loc.City != "Boxford" {
		t.Fatalf("lookup in the installed database: %+v, %v", loc, err)
	}
}

func TestUpdaterRefusals(t *testing.T) {
	for status, check := range map[int]func(error) bool{
		401: func(err error) bool { return errors.Is(err, geoip.ErrAuth) },
		403: func(err error) bool { return errors.Is(err, geoip.ErrAuth) },
		429: func(err error) bool { return errors.Is(err, geoip.ErrRateLimited) },
		500: func(err error) bool { return !errors.Is(err, geoip.ErrAuth) },
	} {
		srv, _ := serve(t, status, `{"error":"x"}`)
		target := filepath.Join(t.TempDir(), "city.mmdb")
		u, _ := geoip.NewUpdater(geoip.UpdaterConfig{AccountID: "1", LicenseKey: "secret-lic", Target: target, URL: srv.URL})

		_, err := u.Update(context.Background())
		var apiErr *geoip.APIError
		if !errors.Is(err, geoip.ErrUpdate) || !errors.As(err, &apiErr) || apiErr.StatusCode != status || !check(err) {
			t.Errorf("status %d: err = %v", status, err)
		}
		if strings.Contains(err.Error(), "secret-lic") {
			t.Errorf("status %d: the license key leaked", status)
		}
		if _, statErr := os.Stat(target); statErr == nil {
			t.Errorf("status %d: a failed update must not create the target", status)
		}
	}
}

func TestUpdaterKeepsTheOldDatabaseOnFailure(t *testing.T) {
	bad := archive(t, map[string][]byte{"x/city.mmdb": []byte("not a database")}, "x/city.mmdb")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(bad) }))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	target := filepath.Join(dir, "city.mmdb")
	good := testDatabaseBytes(t)
	if err := os.WriteFile(target, good, 0o644); err != nil {
		t.Fatal(err)
	}

	u, _ := geoip.NewUpdater(geoip.UpdaterConfig{AccountID: "1", LicenseKey: "k", Target: target, URL: srv.URL})
	if _, err := u.Update(context.Background()); !errors.Is(err, geoip.ErrUpdate) {
		t.Fatalf("err = %v, want ErrUpdate", err)
	}

	kept, _ := os.ReadFile(target)
	if !bytes.Equal(kept, good) {
		t.Error("the old database must survive a bad download")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestExtractDatabaseErrors(t *testing.T) {
	target := filepath.Join(t.TempDir(), "city.mmdb")

	tests := map[string][]byte{
		"not gzip":      []byte("plain text"),
		"empty":         {},
		"no database":   archive(t, map[string][]byte{"a.txt": []byte("x")}, "a.txt"),
		"empty tarball": archive(t, nil),
	}
	for name, data := range tests {
		if _, err := geoip.ExtractDatabase(bytes.NewReader(data), target); !errors.Is(err, geoip.ErrUpdate) {
			t.Errorf("%s: err = %v, want ErrUpdate", name, err)
		}
	}

	// A truncated archive.
	full := archive(t, map[string][]byte{"c.mmdb": testDatabaseBytes(t)}, "c.mmdb")
	if _, err := geoip.ExtractDatabase(bytes.NewReader(full[:len(full)/2]), target); !errors.Is(err, geoip.ErrUpdate) {
		t.Errorf("truncated: err = %v, want ErrUpdate", err)
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("no failure may create the target")
	}
}

func TestExtractDatabaseIgnoresEntryNames(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "city.mmdb")
	data := archive(t, map[string][]byte{"../../escape.mmdb": testDatabaseBytes(t)}, "../../escape.mmdb")

	if _, err := geoip.ExtractDatabase(bytes.NewReader(data), target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "city.mmdb")); err != nil {
		t.Fatalf("the database must land on the target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.mmdb")); err == nil {
		t.Fatal("an archive entry name must never be used as a path")
	}
}

func TestUpdaterContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	u, _ := geoip.NewUpdater(geoip.UpdaterConfig{AccountID: "1", LicenseKey: "k", Target: filepath.Join(t.TempDir(), "c.mmdb"), URL: srv.URL})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := u.Update(ctx); !errors.Is(err, context.Canceled) || !errors.Is(err, geoip.ErrUpdate) {
		t.Fatalf("err = %v, want ErrUpdate wrapping context.Canceled", err)
	}
}

func TestUpdaterConfigValidation(t *testing.T) {
	ok := geoip.UpdaterConfig{AccountID: "1", LicenseKey: "k", Target: "x.mmdb"}
	for name, mutate := range map[string]func(*geoip.UpdaterConfig){
		"no account":    func(c *geoip.UpdaterConfig) { c.AccountID = "" },
		"no key":        func(c *geoip.UpdaterConfig) { c.LicenseKey = " " },
		"no target":     func(c *geoip.UpdaterConfig) { c.Target = "" },
		"edition slash": func(c *geoip.UpdaterConfig) { c.Edition = "../x" },
		"edition space": func(c *geoip.UpdaterConfig) { c.Edition = "Geo Lite" },
		"bad url":       func(c *geoip.UpdaterConfig) { c.URL = "nope" },
	} {
		cfg := ok
		mutate(&cfg)
		if _, err := geoip.NewUpdater(cfg); !errors.Is(err, geoip.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	if _, err := geoip.NewUpdater(ok); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	if _, err := geoip.NewUpdater(geoip.UpdaterConfig{AccountID: "1", LicenseKey: "k", Target: "x", Edition: "GeoIP2-City_v2"}); err != nil {
		t.Errorf("edition with underscore rejected: %v", err)
	}
}
