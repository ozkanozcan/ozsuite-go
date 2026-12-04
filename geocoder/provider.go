package geocoder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider is a geocoding backend. Implement it to add another one.
//
// An empty result with a nil error means "I do not know this place"; a Chain
// then asks the next provider. Providers must be safe for concurrent use.
type Provider interface {
	// Name is the provider's name, used in configuration, Geocoder.Using and
	// Address.ProvidedBy.
	Name() string
	// Geocode turns a text into addresses.
	Geocode(ctx context.Context, query GeocodeQuery) ([]Address, error)
	// Reverse turns a position into addresses.
	Reverse(ctx context.Context, query ReverseQuery) ([]Address, error)
}

// Provider names, as used in configuration and in Address.ProvidedBy.
const (
	// ProviderGoogleMaps is the Google Maps Geocoding API.
	ProviderGoogleMaps = "google_maps"
	// ProviderNominatim is OpenStreetMap Nominatim.
	ProviderNominatim = "nominatim"
	// ProviderMapbox is the Mapbox Geocoding API.
	ProviderMapbox = "mapbox"
	// ProviderOpenCage is the OpenCage Geocoding API.
	ProviderOpenCage = "opencage"
	// ProviderHere is the HERE Geocoding and Search API.
	ProviderHere = "here"
	// ProviderBingMaps is the Bing Maps Locations API.
	ProviderBingMaps = "bing_maps"
	// ProviderGeoPlugin is the GeoPlugin IP address service.
	ProviderGeoPlugin = "geo_plugin"
	// ProviderChain is the name of a Chain.
	ProviderChain = "chain"
)

// Default endpoints of the providers.
const (
	// EndpointGoogleMaps is the Google Maps host; the provider appends /maps/api/geocode/json.
	EndpointGoogleMaps = "https://maps.googleapis.com"
	// EndpointNominatim is the public OpenStreetMap Nominatim server.
	EndpointNominatim = "https://nominatim.openstreetmap.org"
	// EndpointMapbox is the Mapbox host; the provider appends /search/geocode/v6/....
	EndpointMapbox = "https://api.mapbox.com"
	// EndpointOpenCage is the OpenCage host; the provider appends /geocode/v1/json.
	EndpointOpenCage = "https://api.opencagedata.com"
	// EndpointHereGeocode is the HERE forward geocoding host.
	EndpointHereGeocode = "https://geocode.search.hereapi.com"
	// EndpointHereReverse is the HERE reverse geocoding host.
	EndpointHereReverse = "https://revgeocode.search.hereapi.com"
	// EndpointBingMaps is the Bing Maps host.
	EndpointBingMaps = "https://dev.virtualearth.net"
	// EndpointGeoPlugin is the GeoPlugin JSON service (HTTP only on the free plan).
	EndpointGeoPlugin = "http://www.geoplugin.net/json.gp"
)

const (
	defaultTimeout        = 10 * time.Second
	defaultConnectTimeout = 5 * time.Second
	maxBodyBytes          = 8 << 20
	userAgent             = "ozsuite-go-geocoder/0.1"
)

// HTTPOption configures the HTTP side of a provider.
type HTTPOption func(*httpSettings)

type httpSettings struct {
	client         *http.Client
	timeout        time.Duration
	connectTimeout time.Duration
}

// WithHTTPClient makes the provider use client instead of building its own.
// The timeout options are then ignored: set them on the client.
func WithHTTPClient(client *http.Client) HTTPOption {
	return func(s *httpSettings) { s.client = client }
}

// WithTimeout sets the total request timeout of the client the provider
// builds (default 10 seconds).
func WithTimeout(d time.Duration) HTTPOption {
	return func(s *httpSettings) { s.timeout = d }
}

// WithConnectTimeout sets the connection timeout of the client the provider
// builds (default 5 seconds).
func WithConnectTimeout(d time.Duration) HTTPOption {
	return func(s *httpSettings) { s.connectTimeout = d }
}

// httpBase is the shared HTTP plumbing of the providers.
type httpBase struct {
	provider  string
	client    *http.Client
	userAgent string
}

func newHTTPBase(provider string, agent string, opts []HTTPOption) (*httpBase, error) {
	s := httpSettings{timeout: defaultTimeout, connectTimeout: defaultConnectTimeout}
	for _, opt := range opts {
		if opt != nil {
			opt(&s)
		}
	}
	if s.timeout < 0 || s.connectTimeout < 0 {
		return nil, fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}
	client := s.client
	if client == nil {
		dialer := &net.Dialer{Timeout: s.connectTimeout, KeepAlive: 30 * time.Second}
		transport := &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         dialer.DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
		client = &http.Client{Transport: transport, Timeout: s.timeout}
	}
	if agent == "" {
		agent = userAgent
	}

	return &httpBase{provider: provider, client: client, userAgent: agent}, nil
}

// checkURL validates a base URL and trims the trailing slash.
func checkURL(provider, raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if trimmed == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: the %s endpoint is not an http(s) URL", ErrInvalidConfig, provider)
	}
	raw = trimmed

	return raw, nil
}

// getJSON performs a GET request and decodes the JSON body into dst. HTTP
// statuses become *APIError; transport errors lose the URL, which carries
// the key.
func (h *httpBase) getJSON(ctx context.Context, rawURL string, query url.Values, headers map[string]string, dst any) error {
	if len(query) > 0 {
		rawURL += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("geocoder: %s: cannot build request: %w", h.provider, scrub(err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", h.userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("geocoder: %s request failed: %w", h.provider, scrub(err))
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("geocoder: %s: reading the response failed: %w", h.provider, scrub(err))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		kind := kindOther
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			kind = kindAuth
		case http.StatusPaymentRequired, http.StatusTooManyRequests:
			kind = kindQuota
		}

		return &APIError{Provider: h.provider, StatusCode: resp.StatusCode, kind: kind}
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return &APIError{Provider: h.provider, StatusCode: resp.StatusCode, Message: "the response is not valid JSON"}
	}

	return nil
}

// scrub removes the URL from a *url.Error, keeping its cause so
// errors.Is(err, context.Canceled) and friends still work.
func scrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}

	return err
}

func missing(provider, name, env string) error {
	return fmt.Errorf("%w: %s needs %s (set %s in your .env file)", ErrInvalidConfig, provider, name, env)
}

func clampLimit(limit, max int) int {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > max {
		return max
	}

	return limit
}

func truncate(addresses []Address, limit int) []Address {
	if limit > 0 && len(addresses) > limit {
		return addresses[:limit]
	}

	return addresses
}
