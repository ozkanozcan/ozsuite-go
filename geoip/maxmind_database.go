package geoip

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"sync"
	"time"

	geoip2 "github.com/oschwald/geoip2-golang/v2"
)

// Locales supported for place names by the MaxMind databases and web service.
// Names fall back to English when a record lacks the locale.
const (
	LocaleEnglish             = "en"
	LocaleGerman              = "de"
	LocaleSpanish             = "es"
	LocaleFrench              = "fr"
	LocaleJapanese            = "ja"
	LocaleBrazilianPortuguese = "pt-BR"
	LocaleRussian             = "ru"
	LocaleSimplifiedChinese   = "zh-CN"
)

// validateLocale returns the locale to use, English when empty, or an error
// wrapping ErrInvalidConfig for one MaxMind does not provide.
func validateLocale(locale string) (string, error) {
	switch locale {
	case "":
		return LocaleEnglish, nil
	case LocaleEnglish, LocaleGerman, LocaleSpanish, LocaleFrench, LocaleJapanese,
		LocaleBrazilianPortuguese, LocaleRussian, LocaleSimplifiedChinese:
		return locale, nil
	}

	return "", fmt.Errorf("%w: unsupported locale %q (use en, de, es, fr, ja, pt-BR, ru or zh-CN)", ErrInvalidConfig, locale)
}

// localized picks the name in a locale, falling back to English.
func localized(n geoip2.Names, locale string) string {
	var name string

	switch locale {
	case LocaleGerman:
		name = n.German
	case LocaleSpanish:
		name = n.Spanish
	case LocaleFrench:
		name = n.French
	case LocaleJapanese:
		name = n.Japanese
	case LocaleBrazilianPortuguese:
		name = n.BrazilianPortuguese
	case LocaleRussian:
		name = n.Russian
	case LocaleSimplifiedChinese:
		name = n.SimplifiedChinese
	}
	if name == "" {
		name = n.English
	}

	return clean(name)
}

// MaxMindDatabaseConfig configures a MaxMindDatabase.
type MaxMindDatabaseConfig struct {
	// Path is the GeoLite2 / GeoIP2 City (or Country) .mmdb file. Required.
	Path string
	// Locale is the language of place names: en (default), de, es, fr, ja,
	// pt-BR, ru or zh-CN.
	Locale string
}

// MaxMindDatabase reads a local MaxMind GeoLite2 or GeoIP2 database with
// github.com/oschwald/geoip2-golang/v2.
//
// The file is read on first use and reloaded when its modification time or
// size changes, so a database update while the application runs takes effect
// without a restart. The file is loaded into memory instead of memory-mapped,
// so replacing it can never invalidate a lookup in progress. It is safe for
// concurrent use.
type MaxMindDatabase struct {
	path   string
	locale string

	mu     sync.Mutex
	loaded *loadedDatabase
}

type loadedDatabase struct {
	reader  *geoip2.Reader
	modTime time.Time
	size    int64
}

// NewMaxMindDatabase validates cfg. It does not touch the file: a missing
// database is reported by the first lookup, so an application can start before
// the first download.
func NewMaxMindDatabase(cfg MaxMindDatabaseConfig) (*MaxMindDatabase, error) {
	if err := requireValue(DriverMaxMindDatabase, "a database path", cfg.Path); err != nil {
		return nil, err
	}
	locale, err := validateLocale(cfg.Locale)
	if err != nil {
		return nil, err
	}

	return &MaxMindDatabase{path: cfg.Path, locale: locale}, nil
}

// Name returns "maxmind_database".
func (d *MaxMindDatabase) Name() string { return DriverMaxMindDatabase }

// Path returns the database file this driver reads.
func (d *MaxMindDatabase) Path() string { return d.path }

// Locate looks the address up in the database. The returned error wraps
// ErrDatabase when the file is missing or unreadable and ErrNotFound when the
// database has no record for the address. The context is not consulted: the
// lookup is an in-memory operation.
func (d *MaxMindDatabase) Locate(_ context.Context, ip netip.Addr) (Location, error) {
	reader, err := d.reader()
	if err != nil {
		return Location{}, err
	}

	rec, err := reader.City(ip)
	if err != nil {
		return Location{}, fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	if !rec.HasData() {
		return Location{}, notFound(ip)
	}

	loc := Location{
		IP:         ip.String(),
		ISOCode:    clean(rec.Country.ISOCode),
		Country:    localized(rec.Country.Names, d.locale),
		City:       localized(rec.City.Names, d.locale),
		PostalCode: clean(rec.Postal.Code),
		Timezone:   clean(rec.Location.TimeZone),
		Continent:  clean(rec.Continent.Code),
		Driver:     DriverMaxMindDatabase,
	}
	if len(rec.Subdivisions) > 0 {
		loc.State = clean(rec.Subdivisions[0].ISOCode)
		loc.StateName = localized(rec.Subdivisions[0].Names, d.locale)
	}
	if rec.Location.Latitude != nil {
		loc.Lat = *rec.Location.Latitude
	}
	if rec.Location.Longitude != nil {
		loc.Lon = *rec.Location.Longitude
	}
	loc.Currency = CurrencyForCountry(loc.ISOCode)

	if !loc.IsKnown() {
		return Location{}, notFound(ip)
	}

	return loc, nil
}

// reader returns the current reader, (re)loading the file when needed.
func (d *MaxMindDatabase) reader() (*geoip2.Reader, error) {
	info, err := os.Stat(d.path)
	if err != nil {
		hint := ""
		if errors.Is(err, fs.ErrNotExist) {
			hint = " (download it with the Updater or the geoip:update command)"
		}

		return nil, fmt.Errorf("%w: cannot read %s%s: %w", ErrDatabase, d.path, hint, err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.loaded != nil && d.loaded.modTime.Equal(info.ModTime()) && d.loaded.size == info.Size() {
		return d.loaded.reader, nil
	}

	data, err := os.ReadFile(d.path)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot read %s: %w", ErrDatabase, d.path, err)
	}
	reader, err := geoip2.OpenBytes(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s is not a usable database: %w", ErrDatabase, d.path, err)
	}
	d.loaded = &loadedDatabase{reader: reader, modTime: info.ModTime(), size: info.Size()}

	return reader, nil
}
