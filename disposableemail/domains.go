package disposableemail

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

//go:embed domains.json.gz
var embeddedGzip []byte

var (
	embeddedOnce sync.Once
	embedded     []string
	embeddedErr  error
)

// Embedded returns the disposable domains bundled with the package, sorted and
// lower-cased. The bundled snapshot comes from the MIT licensed project
// disposable/disposable-email-domains. Every call returns a fresh copy.
func Embedded() ([]string, error) {
	embeddedOnce.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(embeddedGzip))
		if err != nil {
			embeddedErr = fmt.Errorf("disposableemail: embedded list: %w", err)
			return
		}
		defer zr.Close()
		raw, err := io.ReadAll(zr)
		if err != nil {
			embeddedErr = fmt.Errorf("disposableemail: embedded list: %w", err)
			return
		}
		embedded, embeddedErr = ParseDomains(raw)
	})
	if embeddedErr != nil {
		return nil, embeddedErr
	}

	return append([]string(nil), embedded...), nil
}

// ParseDomains decodes a JSON array of domain strings and normalizes it with
// [NormalizeDomains]. It returns [ErrInvalidSource] when the text is not a JSON
// array of strings.
func ParseDomains(data []byte) ([]string, error) {
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%w: expected a JSON array of strings: %v", ErrInvalidSource, err)
	}

	return NormalizeDomains(list), nil
}

// NormalizeDomains trims, lower-cases, drops empty entries and duplicates, and
// returns the domains sorted. The input is not modified.
func NormalizeDomains(domains []string) []string {
	seen := make(map[string]struct{}, len(domains))
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		d = normalizeDomain(d)
		if d == "" {
			continue
		}
		if _, dup := seen[d]; dup {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	sort.Strings(out)

	return out
}

// normalizeDomain lower-cases a domain and removes surrounding spaces, a
// leading "@" and a trailing root dot.
func normalizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, "@")

	return strings.TrimSuffix(d, ".")
}

// DomainOf returns the lower-cased domain of an email address: the text after
// the first "@". It returns "" when there is none.
func DomainOf(email string) string {
	_, domain, ok := strings.Cut(email, "@")
	if !ok {
		return ""
	}

	return normalizeDomain(domain)
}
