package geoip

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	geoip2 "github.com/oschwald/geoip2-golang/v2"
)

const (
	defaultUpdateTimeout = 10 * time.Minute
	// maxDatabaseBytes bounds the unpacked database: GeoLite2-City is about
	// 70 MB, the paid GeoIP2-Enterprise a few hundred.
	maxDatabaseBytes = 1 << 30
	// DefaultEdition is the database edition downloaded by default.
	DefaultEdition = "GeoLite2-City"
)

// UpdaterConfig configures an Updater.
type UpdaterConfig struct {
	// AccountID is the MaxMind account ID. Required.
	AccountID string
	// LicenseKey is the MaxMind license key. Required. It is sent only in the
	// Authorization header and never appears in an error.
	LicenseKey string
	// Edition is the database to download, for example GeoLite2-City
	// (default), GeoLite2-Country or GeoIP2-City.
	Edition string
	// Target is the .mmdb file to create or replace. Required.
	Target string
	// URL is the download base URL, EndpointMaxMindDownload by default.
	URL string
}

// UpdateReport describes what an update produced.
type UpdateReport struct {
	// Path is the file that was written.
	Path string
	// Bytes is the size of the written .mmdb file.
	Bytes int64
}

// Updater downloads a MaxMind database edition and replaces the local file,
// following MaxMind's "Updating databases" guide: GET
// {url}/{edition}/download?suffix=tar.gz with HTTP Basic authentication.
type Updater struct {
	base       *httpBase
	accountID  string
	licenseKey string
	edition    string
	target     string
}

// NewUpdater validates cfg and builds the updater. The returned error wraps
// ErrInvalidConfig for missing credentials or target, or an edition that is
// not a plain name such as GeoLite2-City. The default request timeout is 10
// minutes, see WithTimeout.
func NewUpdater(cfg UpdaterConfig, opts ...HTTPOption) (*Updater, error) {
	if err := requireValue("updater", "an account ID", cfg.AccountID); err != nil {
		return nil, err
	}
	if err := requireValue("updater", "a license key", cfg.LicenseKey); err != nil {
		return nil, err
	}
	if err := requireValue("updater", "a target file", cfg.Target); err != nil {
		return nil, err
	}
	edition := cfg.Edition
	if edition == "" {
		edition = DefaultEdition
	}
	if !validEdition(edition) {
		return nil, fmt.Errorf("%w: %q is not a valid database edition", ErrInvalidConfig, edition)
	}
	endpoint := cfg.URL
	if endpoint == "" {
		endpoint = EndpointMaxMindDownload
	}
	base, err := newHTTPBase("maxmind_download", endpoint, defaultUpdateTimeout, opts)
	if err != nil {
		return nil, err
	}

	return &Updater{base: base, accountID: cfg.AccountID, licenseKey: cfg.LicenseKey, edition: edition, target: cfg.Target}, nil
}

func validEdition(edition string) bool {
	for _, r := range edition {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}

	return edition != ""
}

// Update downloads the edition and atomically replaces the target file. The
// archive is unpacked next to the target and opened with the MaxMind reader to
// make sure it is a valid database before it is moved over the old file, so a
// failed download never leaves a broken database behind. A MaxMindDatabase
// driver reading the file notices the new one on its next lookup.
//
// Every error wraps ErrUpdate. A refusal by MaxMind also wraps an *APIError
// (401 and 403 match ErrAuth, 429 matches ErrRateLimited).
func (u *Updater) Update(ctx context.Context) (UpdateReport, error) {
	rawURL := u.base.baseURL + "/" + u.edition + "/download?" + url.Values{"suffix": {"tar.gz"}}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: %w", ErrUpdate, scrub(err))
	}
	req.SetBasicAuth(u.accountID, u.licenseKey)
	req.Header.Set("User-Agent", userAgent)

	resp, err := u.base.client.Do(req)
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: download failed: %w", ErrUpdate, scrub(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		hint := map[int]string{
			http.StatusUnauthorized:    "check the account ID and license key",
			http.StatusForbidden:       "the license key may not include this edition",
			http.StatusTooManyRequests: "download limit reached, try again tomorrow",
		}[resp.StatusCode]

		return UpdateReport{}, fmt.Errorf("%w: %w", ErrUpdate,
			&APIError{Driver: "maxmind_download", StatusCode: resp.StatusCode, Message: hint})
	}

	report, err := ExtractDatabase(resp.Body, u.target)
	if err != nil {
		return UpdateReport{}, err
	}

	return report, nil
}

// ExtractDatabase reads a tar.gz archive, takes its first .mmdb file, checks
// that it is a valid MaxMind database and atomically moves it to target. Every
// error wraps ErrUpdate. The archive entry names are never used as paths.
func ExtractDatabase(archive io.Reader, target string) (UpdateReport, error) {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: unreadable archive: %w", ErrUpdate, err)
	}
	defer func() { _ = gz.Close() }()

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return UpdateReport{}, fmt.Errorf("%w: cannot create %s: %w", ErrUpdate, dir, err)
	}

	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return UpdateReport{}, fmt.Errorf("%w: the archive holds no .mmdb file", ErrUpdate)
		}
		if err != nil {
			return UpdateReport{}, fmt.Errorf("%w: unreadable archive: %w", ErrUpdate, err)
		}
		if header.Typeflag != tar.TypeReg || !strings.EqualFold(path.Ext(header.Name), ".mmdb") {
			continue
		}

		return installDatabase(tr, target)
	}
}

// installDatabase streams one database to a temporary file next to target,
// validates it and renames it into place.
func installDatabase(src io.Reader, target string) (UpdateReport, error) {
	tmp, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".download-*")
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: cannot write next to %s: %w", ErrUpdate, target, err)
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	written, err := io.Copy(tmp, io.LimitReader(src, maxDatabaseBytes+1))
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: unreadable archive: %w", ErrUpdate, err)
	}
	if written > maxDatabaseBytes {
		return UpdateReport{}, fmt.Errorf("%w: the database is larger than %d bytes", ErrUpdate, int64(maxDatabaseBytes))
	}
	if err := tmp.Chmod(0o644); err != nil {
		return UpdateReport{}, fmt.Errorf("%w: %w", ErrUpdate, err)
	}
	if err := tmp.Close(); err != nil {
		return UpdateReport{}, fmt.Errorf("%w: cannot write %s: %w", ErrUpdate, tmpName, err)
	}

	reader, err := geoip2.Open(tmpName)
	if err != nil {
		return UpdateReport{}, fmt.Errorf("%w: the downloaded file is not a valid database: %w", ErrUpdate, err)
	}
	_ = reader.Close()

	if err := os.Rename(tmpName, target); err != nil {
		return UpdateReport{}, fmt.Errorf("%w: cannot replace %s: %w", ErrUpdate, target, err)
	}
	done = true

	return UpdateReport{Path: target, Bytes: written}, nil
}
