package geoip_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func newDatabase(t *testing.T, locale string) *geoip.MaxMindDatabase {
	t.Helper()

	db, err := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: testDatabase, Locale: locale})
	if err != nil {
		t.Fatal(err)
	}

	return db
}

func TestMaxMindDatabaseLocate(t *testing.T) {
	db := newDatabase(t, "")
	if db.Name() != geoip.DriverMaxMindDatabase || db.Path() != testDatabase {
		t.Fatalf("Name/Path = %s, %s", db.Name(), db.Path())
	}

	tests := []struct {
		ip   string
		want geoip.Location
	}{
		{"2.125.160.216", geoip.Location{ISOCode: "GB", Country: "United Kingdom", City: "Boxford", State: "ENG", StateName: "England",
			PostalCode: "OX1", Lat: 51.75, Lon: -1.25, Timezone: "Europe/London", Continent: "EU", Currency: "GBP"}},
		{"89.160.20.128", geoip.Location{ISOCode: "SE", Country: "Sweden", City: "Linköping", State: "E", StateName: "Östergötland County",
			Lat: 58.4167, Lon: 15.6167, Timezone: "Europe/Stockholm", Continent: "EU", Currency: "SEK"}},
		{"216.160.83.56", geoip.Location{ISOCode: "US", Country: "United States", City: "Milton", State: "WA", StateName: "Washington",
			PostalCode: "98354", Lat: 47.2513, Lon: -122.3149, Timezone: "America/Los_Angeles", Continent: "NA", Currency: "USD"}},
	}
	for _, tt := range tests {
		tt.want.IP = tt.ip
		tt.want.Driver = geoip.DriverMaxMindDatabase

		got, err := db.Locate(context.Background(), mustAddr(t, tt.ip))
		if err != nil {
			t.Fatalf("%s: %v", tt.ip, err)
		}
		if got != tt.want {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.ip, got, tt.want)
		}
	}
}

func TestMaxMindDatabaseLocales(t *testing.T) {
	ctx := context.Background()
	addr := mustAddr(t, "2.125.160.216")

	de, err := newDatabase(t, geoip.LocaleGerman).Locate(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	if de.Country != "Vereinigtes Königreich" {
		t.Errorf("German country = %q", de.Country)
	}

	// Boxford has no Russian name in the test data, so it falls back to English.
	ru, err := newDatabase(t, geoip.LocaleRussian).Locate(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	if ru.City != "Boxford" || ru.Country == "United Kingdom" {
		t.Errorf("Russian locale: city %q country %q", ru.City, ru.Country)
	}
}

func TestMaxMindDatabaseUnknownAddress(t *testing.T) {
	_, err := newDatabase(t, "").Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if !errors.Is(err, geoip.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestMaxMindDatabaseConfigValidation(t *testing.T) {
	for name, cfg := range map[string]geoip.MaxMindDatabaseConfig{
		"no path":        {},
		"blank path":     {Path: "  "},
		"unknown locale": {Path: "x.mmdb", Locale: "xx"},
	} {
		if _, err := geoip.NewMaxMindDatabase(cfg); !errors.Is(err, geoip.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	for _, locale := range []string{"en", "de", "es", "fr", "ja", "pt-BR", "ru", "zh-CN"} {
		if _, err := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: "x.mmdb", Locale: locale}); err != nil {
			t.Errorf("locale %s rejected: %v", locale, err)
		}
	}
}

func TestMaxMindDatabaseMissingFile(t *testing.T) {
	db, err := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: filepath.Join(t.TempDir(), "none.mmdb")})
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Locate(context.Background(), mustAddr(t, "2.125.160.216"))
	if !errors.Is(err, geoip.ErrDatabase) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrDatabase wrapping not-exist", err)
	}
}

func TestMaxMindDatabaseCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.mmdb")
	if err := os.WriteFile(path, []byte("this is not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	db, _ := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: path})

	_, err := db.Locate(context.Background(), mustAddr(t, "2.125.160.216"))
	if !errors.Is(err, geoip.ErrDatabase) {
		t.Fatalf("err = %v, want ErrDatabase", err)
	}
}

func TestMaxMindDatabaseReloadsAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "city.mmdb")
	copyFile(t, testDatabase, path)
	db, _ := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: path})
	ctx := context.Background()

	if _, err := db.Locate(ctx, mustAddr(t, "2.125.160.216")); err != nil {
		t.Fatal(err)
	}

	// Replace the file with garbage: the new modification time forces a reload, which fails.
	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Locate(ctx, mustAddr(t, "2.125.160.216")); !errors.Is(err, geoip.ErrDatabase) {
		t.Fatalf("after replacing with garbage: err = %v, want ErrDatabase", err)
	}

	// Restore a good database: it is picked up again without a restart.
	copyFile(t, testDatabase, path)
	later := future.Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Locate(ctx, mustAddr(t, "2.125.160.216")); err != nil {
		t.Fatalf("after restoring: %v", err)
	}
}

func TestMaxMindDatabaseConcurrentLookups(t *testing.T) {
	db := newDatabase(t, "")

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for range 50 {
				if _, err := db.Locate(context.Background(), mustAddr(t, "2.125.160.216")); err != nil {
					t.Error(err)

					return
				}
			}
		}()
	}
	wg.Wait()
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()

	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
