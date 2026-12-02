package geoip

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Driver names, as used in configuration and in Location.Driver.
const (
	// DriverMaxMindDatabase is the local MaxMind GeoLite2 / GeoIP2 database.
	DriverMaxMindDatabase = "maxmind_database"
	// DriverMaxMindAPI is the MaxMind GeoIP web service.
	DriverMaxMindAPI = "maxmind_api"
	// DriverIPInfo is ipinfo.io.
	DriverIPInfo = "ipinfo"
	// DriverIPAPI is ip-api.com.
	DriverIPAPI = "ip_api"
	// DriverIPData is ipdata.co.
	DriverIPData = "ipdata"
	// DriverIPGeolocation is ipgeolocation.io.
	DriverIPGeolocation = "ipgeolocation"
	// DriverCloudflare names the location read from Cloudflare headers by
	// LocationFromCloudflare.
	DriverCloudflare = "cloudflare"
)

// Driver turns a public IP address into a Location. Implement it to add
// another source, for example an internal service.
//
// Locate must return an error wrapping ErrNotFound when the source does not
// know the address, so the client can try the next driver. Any other error is
// a failure. Drivers must be safe for concurrent use.
type Driver interface {
	// Name is the driver's name, used in configuration, logs and
	// Location.Driver.
	Name() string
	// Locate looks the address up. The client passes only public, unmapped
	// addresses.
	Locate(ctx context.Context, ip netip.Addr) (Location, error)
}

// Default endpoints of the web service drivers.
const (
	// EndpointMaxMindGeoLite is MaxMind's GeoLite web service (City).
	EndpointMaxMindGeoLite = "https://geolite.info/geoip/v2.1/city"
	// EndpointMaxMindPaid is MaxMind's paid GeoIP2 web service (City).
	EndpointMaxMindPaid = "https://geoip.maxmind.com/geoip/v2.1/city"
	// EndpointIPInfo is ipinfo.io.
	EndpointIPInfo = "https://ipinfo.io"
	// EndpointIPAPI is the free, HTTP only ip-api.com endpoint. Paid plans use
	// https://pro.ip-api.com/json.
	EndpointIPAPI = "http://ip-api.com/json"
	// EndpointIPData is ipdata.co.
	EndpointIPData = "https://api.ipdata.co"
	// EndpointIPGeolocation is ipgeolocation.io.
	EndpointIPGeolocation = "https://api.ipgeolocation.io/ipgeo"
	// EndpointMaxMindDownload is the base URL of MaxMind database downloads.
	EndpointMaxMindDownload = "https://download.maxmind.com/geoip/databases"
)

const (
	defaultTimeout        = 5 * time.Second
	defaultConnectTimeout = 3 * time.Second
	maxBodyBytes          = 4 << 20
	userAgent             = "ozsuite-go-geoip/0.1"
)

// HTTPOption configures the HTTP side of a web service driver or the Updater.
type HTTPOption func(*httpSettings)

type httpSettings struct {
	client         *http.Client
	baseURL        string
	timeout        time.Duration
	connectTimeout time.Duration
}

// WithHTTPClient makes the driver use client instead of building its own. The
// timeout options are then ignored: set them on the client.
func WithHTTPClient(client *http.Client) HTTPOption {
	return func(s *httpSettings) { s.client = client }
}

// WithBaseURL overrides the driver's endpoint, for proxies and tests.
func WithBaseURL(baseURL string) HTTPOption {
	return func(s *httpSettings) { s.baseURL = baseURL }
}

// WithTimeout sets the total request timeout of the client the driver builds
// (default 5 seconds; the Updater defaults to 10 minutes).
func WithTimeout(d time.Duration) HTTPOption {
	return func(s *httpSettings) { s.timeout = d }
}

// WithConnectTimeout sets the connection timeout of the client the driver
// builds (default 3 seconds).
func WithConnectTimeout(d time.Duration) HTTPOption {
	return func(s *httpSettings) { s.connectTimeout = d }
}

// httpBase is the shared HTTP plumbing of the web service drivers.
type httpBase struct {
	driver  string
	client  *http.Client
	baseURL string
}

// newHTTPBase applies opts and builds the client. defaultURL is used when no
// WithBaseURL was given; the result's baseURL has no trailing slash.
func newHTTPBase(driver, defaultURL string, defaultTimeoutValue time.Duration, opts []HTTPOption) (*httpBase, error) {
	s := httpSettings{
		baseURL:        defaultURL,
		timeout:        defaultTimeoutValue,
		connectTimeout: defaultConnectTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&s)
		}
	}

	s.baseURL = strings.TrimRight(strings.TrimSpace(s.baseURL), "/")
	if s.baseURL == "" {
		return nil, fmt.Errorf("%w: %s needs an endpoint URL", ErrInvalidConfig, driver)
	}
	if u, err := url.Parse(s.baseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: %s endpoint is not an http(s) URL", ErrInvalidConfig, driver)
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

	return &httpBase{driver: driver, client: client, baseURL: s.baseURL}, nil
}

// get performs a GET request. It returns the status and the (size limited)
// body. Transport errors are returned without the request URL, which may
// carry a key.
func (h *httpBase) get(ctx context.Context, rawURL string, configure func(*http.Request)) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("geoip: %s: cannot build request: %w", h.driver, scrub(err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if configure != nil {
		configure(req)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("geoip: %s request failed: %w", h.driver, scrub(err))
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("geoip: %s: reading the response failed: %w", h.driver, scrub(err))
	}

	return resp.StatusCode, body, nil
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

// apiError builds the APIError of a non-success answer, reading the
// service's error code and message from a JSON body when there is one.
func apiError(driver string, status int, body []byte) *APIError {
	code, message := parseErrorBody(body)

	return &APIError{Driver: driver, StatusCode: status, Code: code, Message: message}
}

// parseErrorBody understands the error shapes of the supported services:
// {"code","error"} (MaxMind), {"status","message"} (ip-api, ipdata,
// ipgeolocation) and {"status","error":{"title","message"}} (ipinfo).
func parseErrorBody(body []byte) (code, message string) {
	var raw struct {
		Code    json.RawMessage `json:"code"`
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Reason  string          `json:"reason"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return "", ""
	}

	var codeText string
	if json.Unmarshal(raw.Code, &codeText) == nil {
		code = codeText
	}

	message = raw.Message
	if message == "" {
		message = raw.Reason
	}

	var errText string
	if json.Unmarshal(raw.Error, &errText) == nil && errText != "" {
		message = errText
	} else {
		var errObj struct {
			Title   string `json:"title"`
			Message string `json:"message"`
		}
		if json.Unmarshal(raw.Error, &errObj) == nil {
			if errObj.Message != "" {
				message = errObj.Message
			} else if message == "" {
				message = errObj.Title
			}
		}
	}

	return clean(code), clean(truncate(message, 200))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n]
}

// decode parses a JSON body, reporting a bad body as an APIError so callers
// get one error type for "the service did not answer usefully".
func decode(driver string, status int, body []byte, dst any) error {
	if err := json.Unmarshal(body, dst); err != nil {
		return &APIError{Driver: driver, StatusCode: status, Message: "the response is not valid JSON"}
	}

	return nil
}

// notFound wraps ErrNotFound with the address, for drivers.
func notFound(ip netip.Addr) error { return fmt.Errorf("%w: %s", ErrNotFound, ip) }

// requireValue returns an ErrInvalidConfig error when value is blank.
func requireValue(driver, name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s needs %s", ErrInvalidConfig, driver, name)
	}

	return nil
}
