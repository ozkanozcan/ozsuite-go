package paypal

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// API base URLs, the sandbox app id and the supported currencies.
const (
	// SandboxAPIURL is the sandbox REST API.
	SandboxAPIURL = "https://api-m.sandbox.paypal.com"
	// LiveAPIURL is the live REST API.
	LiveAPIURL = "https://api-m.paypal.com"
	// SandboxAppID is the fixed sandbox app id.
	SandboxAppID = "APP-80W284485P519543T"
)

// SupportedCurrencies are the currency codes PayPal accepts for the amount helpers.
var SupportedCurrencies = []string{
	"AUD", "BRL", "CAD", "CHF", "CNY", "CZK", "DKK", "EUR", "GBP", "HKD", "HUF", "ILS", "INR", "JPY", "MXN", "MYR",
	"NOK", "NZD", "PHP", "PLN", "SEK", "SGD", "THB", "TWD", "USD",
}

// ValidateCurrency trims and upper-cases a currency code and checks that PayPal supports it.
func ValidateCurrency(currency string) (string, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !slices.Contains(SupportedCurrencies, currency) {
		return "", configErrorf("'%s' is not a supported PayPal currency code. See https://developer.paypal.com/reference/currency-codes/ for the full list.", currency)
	}

	return currency, nil
}

// Mode selects the sandbox or the live API.
type Mode string

const (
	// ModeSandbox uses the sandbox API and the sandbox credentials.
	ModeSandbox Mode = "sandbox"
	// ModeLive uses the live API and the live credentials.
	ModeLive Mode = "live"
)

// ParseMode returns ModeSandbox for "sandbox" (any case) and ModeLive for anything else, like the PHP package.
func ParseMode(value string) Mode {
	if strings.EqualFold(strings.TrimSpace(value), "sandbox") {
		return ModeSandbox
	}

	return ModeLive
}

// APIURL returns the REST API base URL of the mode.
func (m Mode) APIURL() string {
	if m == ModeSandbox {
		return SandboxAPIURL
	}

	return LiveAPIURL
}

// IPNURL returns the classic IPN verification URL of the mode.
func (m Mode) IPNURL() string {
	if m == ModeSandbox {
		return "https://ipnpb.sandbox.paypal.com/cgi-bin/webscr"
	}

	return "https://ipnpb.paypal.com/cgi-bin/webscr"
}

// Credentials are the REST app credentials of one mode.
type Credentials struct {
	ClientID     string
	ClientSecret string
	// AppID is the app id (APP-...), used when PayPal's token answer carries none.
	AppID string
}

// String redacts the secret.
func (c Credentials) String() string {
	return fmt.Sprintf("Credentials{ClientID:%s ClientSecret:%s AppID:%s}", c.ClientID, redact(c.ClientSecret), c.AppID)
}

// GoString redacts the secret.
func (c Credentials) GoString() string { return c.String() }

func redact(secret string) string {
	if secret == "" {
		return "<unset>"
	}

	return "<redacted>"
}

// Config is the client's settings, the equivalent of config/paypal.php.
type Config struct {
	// Mode is the sandbox or the live API.
	Mode Mode
	// Sandbox and Live are the credentials of each mode; the active mode's are used.
	Sandbox Credentials
	Live    Credentials
	// Currency is the currency the amount helpers use (default USD).
	Currency string
	// Locale is sent as Accept-Language (default en_US).
	Locale string
	// SkipTLSVerify turns TLS certificate checks off (PAYPAL_VALIDATE_SSL=false). Leave it false.
	SkipTLSVerify bool
	// Timeout is the total request timeout (default 30s).
	Timeout time.Duration
	// ConnectTimeout is the connection timeout (default 10s).
	ConnectTimeout time.Duration
	// MaxRetries is how many times 5xx, 429 and connection errors are retried (default 2, 0 disables).
	MaxRetries int
	// PaymentAction is "CAPTURE" or "AUTHORIZE" (see NormalizePaymentAction).
	PaymentAction string
	// NotifyURL is the default notification URL.
	NotifyURL string
	// WebhookID is the id of the webhook used to verify incoming webhooks.
	WebhookID string
	// APIURL overrides the API base URL, for proxies and tests.
	APIURL string
}

// DefaultConfig returns the defaults with no credentials: sandbox mode, USD, en_US, 30s and 10s timeouts, two retries.
func DefaultConfig() Config {
	return Config{
		Mode:           ModeSandbox,
		Sandbox:        Credentials{AppID: SandboxAppID},
		Currency:       "USD",
		Locale:         "en_US",
		Timeout:        30 * time.Second,
		ConnectTimeout: 10 * time.Second,
		MaxRetries:     2,
		PaymentAction:  "CAPTURE",
	}
}

// SandboxConfig returns the defaults with sandbox credentials.
func SandboxConfig(clientID, clientSecret string) Config {
	cfg := DefaultConfig()
	cfg.Sandbox.ClientID = clientID
	cfg.Sandbox.ClientSecret = clientSecret

	return cfg
}

// LiveConfig returns the defaults in live mode with live credentials.
func LiveConfig(clientID, clientSecret string) Config {
	cfg := DefaultConfig()
	cfg.Mode = ModeLive
	cfg.Live = Credentials{ClientID: clientID, ClientSecret: clientSecret}

	return cfg
}

// Credentials returns the credentials of the active mode.
func (c Config) Credentials() Credentials {
	if c.Mode == ModeSandbox {
		return c.Sandbox
	}

	return c.Live
}

// BaseURL returns the API base URL without a trailing slash.
func (c Config) BaseURL() string {
	url := c.APIURL
	if url == "" {
		url = c.Mode.APIURL()
	}

	return strings.TrimRight(url, "/")
}

// Validate checks that the active mode has credentials and the currency is supported. It wraps ErrConfig.
func (c Config) Validate() error {
	creds := c.Credentials()
	for _, field := range []struct{ name, value string }{{"client_id", creds.ClientID}, {"client_secret", creds.ClientSecret}} {
		if field.value == "" {
			return configErrorf("%s missing from the %s configuration. Please add your application %s.", field.name, c.Mode, field.name)
		}
	}
	_, err := ValidateCurrency(c.Currency)

	return err
}

// NormalizePaymentAction maps "Sale", "Authorization", "Order" (any case) and the REST names to
// "CAPTURE" or "AUTHORIZE", like the PHP package.
func NormalizePaymentAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "authorization", "authorize", "order":
		return "AUTHORIZE"
	default:
		return "CAPTURE"
	}
}
