package disposableemail

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// DefaultSource is the public list the PHP package uses by default, served by
// jsDelivr. jsDelivr is a free service without uptime guarantees.
const DefaultSource = "https://cdn.jsdelivr.net/gh/disposable/disposable-email-domains@master/domains.json"

const (
	defaultMaxBytes = 32 << 20
	defaultTimeout  = 30 * time.Second
)

// Fetcher downloads one source and returns its domains. Implement it to fetch
// through a proxy or from somewhere other than HTTP.
type Fetcher interface {
	Fetch(ctx context.Context, source string) ([]string, error)
}

// FetcherFunc adapts a function to [Fetcher].
type FetcherFunc func(ctx context.Context, source string) ([]string, error)

// Fetch implements Fetcher.
func (f FetcherFunc) Fetch(ctx context.Context, source string) ([]string, error) {
	return f(ctx, source)
}

// HTTPFetcher fetches a JSON array of domains over http or https.
type HTTPFetcher struct {
	// Client is the HTTP client. Nil means a client with a 30 second timeout.
	Client *http.Client
	// MaxBytes is the largest accepted response. Zero means 32 MiB.
	MaxBytes int64
	// UserAgent is sent with the request. Empty means "ozsuite-disposableemail".
	UserAgent string
}

// Fetch implements Fetcher. The source must be an http or https URL answering
// 2xx with a non-empty JSON array of strings. The result is normalized.
func (f HTTPFetcher) Fetch(ctx context.Context, source string) ([]string, error) {
	if source == "" {
		return nil, ErrEmptySource
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: %q is not an http(s) URL", ErrInvalidSource, redactURL(source))
	}

	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	limit := f.MaxBytes
	if limit <= 0 {
		limit = defaultMaxBytes
	}
	agent := f.UserAgent
	if agent == "" {
		agent = "ozsuite-disposableemail"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSource, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", agent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("disposableemail: fetching %s: %w", redactURL(source), redactErr(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("disposableemail: fetching %s: unexpected status %d", redactURL(source), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("disposableemail: reading %s: %w", redactURL(source), redactErr(err))
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", ErrInvalidSource, redactURL(source), limit)
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("%w: %s did not return JSON", ErrInvalidSource, redactURL(source))
	}
	list, err := ParseDomains(body)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%w: %s returned no domains", ErrInvalidSource, redactURL(source))
	}

	return list, nil
}

// FetchAll fetches every source with f (an [HTTPFetcher] when f is nil) and
// returns the merged, normalized list. It stops at the first failure so a
// partial list is never returned, and it returns [ErrNoSources] for no
// sources and [ErrEmptyList] if the merge is empty.
func FetchAll(ctx context.Context, f Fetcher, sources []string) ([]string, error) {
	if len(sources) == 0 {
		return nil, ErrNoSources
	}
	if f == nil {
		f = HTTPFetcher{}
	}
	var all []string
	for _, source := range sources {
		list, err := f.Fetch(ctx, source)
		if err != nil {
			return nil, err
		}
		all = append(all, list...)
	}
	all = NormalizeDomains(all)
	if len(all) == 0 {
		return nil, ErrEmptyList
	}

	return all, nil
}

// redactURL drops the query and any user info of a URL so credentials in a
// source URL never reach an error message.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""

	return u.String()
}

// redactErr unwraps a *url.Error so its URL (which may hold a query string)
// is not repeated in a message that already names the redacted URL.
func redactErr(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}

	return err
}
