package paypal_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/paypal"
	core "github.com/ozkanozcan/ozsuite-go/paypal"
	"github.com/ozkanozcan/ozsuite-go/paypal/paypaltest"
)

// fakeAPI answers PayPal's REST API and records the paths it received.
type fakeAPI struct {
	*httptest.Server
	mu       sync.Mutex
	paths    []string
	bodies   []string
	verified string // verification_status to answer
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{verified: "SUCCESS"}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		f.bodies = append(f.bodies, string(raw))
		status := f.verified
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/oauth2/token":
			_, _ = io.WriteString(w, `{"access_token":"tok","token_type":"Bearer","expires_in":32400}`)
		case "/v1/notifications/verify-webhook-signature":
			_, _ = io.WriteString(w, `{"verification_status":"`+status+`"}`)
		case "/v2/checkout/orders":
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"id":"ORD-1","status":"CREATED","links":[{"href":"https://pp/approve","rel":"approve"}]}`)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeAPI) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.paths...)
}

func env(f *fakeAPI, extra map[string]string) map[string]string {
	vars := map[string]string{
		"PAYPAL_SANDBOX_CLIENT_ID": "client-id", "PAYPAL_SANDBOX_CLIENT_SECRET": "client-secret", "PAYPAL_API_URL": f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func app(t *testing.T, vars map[string]string, configure ...func(*paypal.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{paypal.New(configure...)}}, laraveltest.Env(vars))
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFakeAPI(t)
	client := app(t, env(f, map[string]string{
		"PAYPAL_MODE": "sandbox", "PAYPAL_CURRENCY": "eur", "PAYPAL_LOCALE": "de_DE", "PAYPAL_PAYMENT_ACTION": "Authorization",
		"PAYPAL_NOTIFY_URL": "https://x.test/ipn", "PAYPAL_VALIDATE_SSL": "false", "PAYPAL_TIMEOUT": "5",
		"PAYPAL_CONNECT_TIMEOUT": "2", "PAYPAL_MAX_RETRIES": "0", "PAYPAL_WEBHOOK_ID": "WH-1",
		"PAYPAL_WEBHOOK_VERIFICATION": "local", "PAYPAL_LIVE_APP_ID": "APP-LIVE", "PAYPAL_LIVE_CLIENT_ID": "live-id",
	}))

	pp := paypal.From(client.Context())
	cfg := pp.Config()
	if cfg.Mode != core.ModeSandbox || cfg.Currency != "EUR" || cfg.Locale != "de_DE" || cfg.PaymentAction != "AUTHORIZE" ||
		cfg.NotifyURL != "https://x.test/ipn" || !cfg.SkipTLSVerify || cfg.Timeout != 5*time.Second || cfg.ConnectTimeout != 2*time.Second ||
		cfg.MaxRetries != 0 || cfg.WebhookID != "WH-1" || cfg.APIURL != f.URL ||
		cfg.Sandbox.ClientID != "client-id" || cfg.Sandbox.AppID != core.SandboxAppID ||
		cfg.Live.ClientID != "live-id" || cfg.Live.AppID != "APP-LIVE" {
		t.Errorf("config = %v", cfg)
	}
	if pp.Currency() != "EUR" || pp.BaseURL() != f.URL {
		t.Errorf("client currency %q, base URL %q", pp.Currency(), pp.BaseURL())
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFakeAPI(t)
	client := app(t, map[string]string{"PAYPAL_SANDBOX_CLIENT_ID": "i", "PAYPAL_SANDBOX_CLIENT_SECRET": "s", "PAYPAL_API_URL": f.URL})
	cfg := paypal.From(client.Context()).Config()
	if cfg.Mode != core.ModeSandbox || cfg.Currency != "USD" || cfg.Locale != "en_US" || cfg.PaymentAction != "CAPTURE" ||
		cfg.SkipTLSVerify || cfg.Timeout != 30*time.Second || cfg.ConnectTimeout != 10*time.Second || cfg.MaxRetries != 2 ||
		cfg.Sandbox.AppID != core.SandboxAppID {
		t.Errorf("defaults = %v", cfg)
	}
	// Without PAYPAL_API_URL the sandbox API is used, and any other mode is live like in the PHP package.
	plain := app(t, map[string]string{"PAYPAL_SANDBOX_CLIENT_ID": "i", "PAYPAL_SANDBOX_CLIENT_SECRET": "s"})
	if paypal.From(plain.Context()).BaseURL() != core.SandboxAPIURL {
		t.Error("sandbox URL")
	}
	live := app(t, map[string]string{"PAYPAL_MODE": "production", "PAYPAL_LIVE_CLIENT_ID": "i", "PAYPAL_LIVE_CLIENT_SECRET": "s"})
	if paypal.From(live.Context()).BaseURL() != core.LiveAPIURL {
		t.Error("live URL")
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	for name, tc := range map[string]struct {
		vars map[string]string
		want string
	}{
		"sandbox": {map[string]string{}, "PAYPAL_SANDBOX_CLIENT_ID"},
		"live":    {map[string]string{"PAYPAL_MODE": "live", "PAYPAL_SANDBOX_CLIENT_ID": "i", "PAYPAL_SANDBOX_CLIENT_SECRET": "s"}, "PAYPAL_LIVE_CLIENT_SECRET"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{paypal.New()}, Env: config.NewEnv(tc.vars)})
			if err == nil || !strings.Contains(err.Error(), tc.want) || !errors.Is(err, paypal.ErrConfig) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestRegisterFailsOnAnUnsupportedCurrency(t *testing.T) {
	f := newFakeAPI(t)
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{paypal.New()}, Env: config.NewEnv(env(f, map[string]string{"PAYPAL_CURRENCY": "XYZ"}))})
	if !errors.Is(err, paypal.ErrConfig) {
		t.Fatalf("error = %v", err)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFakeAPI(t)
	client := app(t, env(f, nil), func(c *paypal.Config) { c.Currency = "GBP" }, func(c *paypal.Config) { c.MaxRetries = 7 })
	pp := paypal.From(client.Context())
	if pp.Currency() != "GBP" || pp.Config().MaxRetries != 7 {
		t.Errorf("config = %v", pp.Config())
	}
	// Credentials can come from code too.
	bare := app(t, map[string]string{"PAYPAL_API_URL": f.URL}, func(c *paypal.Config) { c.Sandbox.ClientID, c.Sandbox.ClientSecret = "i", "s" })
	if paypal.From(bare.Context()) == nil {
		t.Fatal("no client")
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFakeAPI(t)
	pkg := paypal.New()
	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if paypal.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
	if (paypal.New()).Client() != nil {
		t.Fatal("no client before Register")
	}
}

func TestClientTalksToPayPalAndSharesOneToken(t *testing.T) {
	f := newFakeAPI(t)
	client := app(t, env(f, nil))
	pp := paypal.From(client.Context())

	money, _ := paypal.NewMoney("19.99", "USD")
	order, err := pp.CreateOrder(client.Context(), paypal.CaptureOrderRequest().AddPurchaseUnit(paypal.NewPurchaseUnit(money)))
	if err != nil {
		t.Fatal(err)
	}
	if order.ID != "ORD-1" || order.ApproveLink() != "https://pp/approve" {
		t.Errorf("order = %+v", order)
	}
	if _, err := paypal.From(client.Context()).ListWebhooks(client.Context()); err != nil {
		t.Fatal(err)
	}
	tokens := 0
	for _, p := range f.seen() {
		if p == "POST /v1/oauth2/token" {
			tokens++
		}
	}
	if tokens != 1 {
		t.Errorf("token requests = %d, want 1 (paths %v)", tokens, f.seen())
	}
	var apiErr *paypal.APIError
	if _, err := pp.RefundCapturedPayment(client.Context(), "C", "", "x", ""); errors.As(err, &apiErr) || !errors.Is(err, paypal.ErrInvalidArgument) {
		t.Errorf("a bad amount is an argument error: %v", err)
	}
}

// --- webhook ---

const (
	certURL = "https://api.paypal.com/v1/notifications/certs/CERT-1"
	payload = `{"id":"WH-1","event_type":"PAYMENT.CAPTURE.COMPLETED","resource_type":"capture","summary":"Payment completed","create_time":"2026-12-02T10:00:00Z","resource":{"id":"CAP-1","status":"COMPLETED"}}`
)

func signedHeaders(t *testing.T, key *rsa.PrivateKey, webhookID, body string) map[string]string {
	t.Helper()
	message := fmt.Sprintf("tx-1|2026-12-02T10:00:00Z|%s|%d", webhookID, crc32.ChecksumIEEE([]byte(body)))
	digest := sha256.Sum256([]byte(message))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	return map[string]string{
		"PAYPAL-AUTH-ALGO": "SHA256withRSA", "PAYPAL-CERT-URL": certURL, "PAYPAL-TRANSMISSION-ID": "tx-1",
		"PAYPAL-TRANSMISSION-SIG": base64.StdEncoding.EncodeToString(sig), "PAYPAL-TRANSMISSION-TIME": "2026-12-02T10:00:00Z",
	}
}

type heard struct {
	mu     sync.Mutex
	events []paypal.WebhookEvent
	err    error
	ctxOK  bool
}

func (h *heard) listener() laravel.Listener {
	return laravel.Listen(func(ctx context.Context, e paypal.WebhookEvent) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.events = append(h.events, e)
		h.ctxOK = paypal.From(ctx) != nil

		return h.err
	})
}

func (h *heard) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.events)
}

func webhookApp(t *testing.T, h *heard, vars map[string]string, opts ...paypal.WebhookOption) *laraveltest.Client {
	t.Helper()
	handler := paypal.Webhook(opts...)

	return laraveltest.New(t, laravel.Options{
		Packages:  []laravel.Package{paypal.New()},
		Listeners: []laravel.Listener{h.listener()},
		Routes: laravel.Routes{
			API:  func(route *routing.Router, _ *config.Config) { route.Post("/paypal/webhook", handler) },
			Bare: func(route *routing.Router, _ *config.Config) { route.Any("/paypal/webhook", handler) },
		},
	}, laraveltest.Env(vars))
}

func post(c *laraveltest.Client, path, body string, headers map[string]string) int {
	for k, v := range headers {
		c = c.WithHeader(k, v)
	}

	return c.PostBody(path, "application/json", []byte(body)).Status
}

func TestWebhookVerifiedThroughTheAPIDispatchesTheEvent(t *testing.T) {
	f := newFakeAPI(t)
	h := &heard{}
	client := webhookApp(t, h, env(f, map[string]string{"PAYPAL_WEBHOOK_ID": "WH-TEST"}))
	headers := map[string]string{
		"PAYPAL-AUTH-ALGO": "SHA256withRSA", "PAYPAL-CERT-URL": certURL, "PAYPAL-TRANSMISSION-ID": "tx-1",
		"PAYPAL-TRANSMISSION-SIG": "c2ln", "PAYPAL-TRANSMISSION-TIME": "2026-12-02T10:00:00Z",
	}

	for _, path := range []string{"/api/paypal/webhook", "/paypal/webhook"} {
		if status := post(client, path, payload, headers); status != 200 {
			t.Fatalf("%s: status %d", path, status)
		}
	}
	if h.count() != 2 {
		t.Fatalf("events heard = %d", h.count())
	}
	e := h.events[0]
	if e.ID != "WH-1" || !e.Is("PAYMENT.CAPTURE.COMPLETED") || e.ResourceID() != "CAP-1" || !h.ctxOK {
		t.Errorf("event = %+v (From(ctx) ok: %v)", e, h.ctxOK)
	}
	var capture paypal.Capture
	if err := e.ResourceAs(&capture); err != nil || capture.Status != "COMPLETED" {
		t.Errorf("%v %v", capture, err)
	}
	var body string
	for i, p := range f.seen() {
		if p == "POST /v1/notifications/verify-webhook-signature" {
			f.mu.Lock()
			body = f.bodies[i]
			f.mu.Unlock()
		}
	}
	if !strings.Contains(body, `"webhook_id":"WH-TEST"`) || !strings.HasSuffix(body, `"webhook_event":`+payload+`}`) {
		t.Errorf("verify body = %s", body)
	}
}

func TestWebhookStatuses(t *testing.T) {
	f := newFakeAPI(t)
	headers := map[string]string{
		"PAYPAL-AUTH-ALGO": "SHA256withRSA", "PAYPAL-CERT-URL": certURL, "PAYPAL-TRANSMISSION-ID": "tx-1",
		"PAYPAL-TRANSMISSION-SIG": "c2ln", "PAYPAL-TRANSMISSION-TIME": "2026-12-02T10:00:00Z",
	}
	with := map[string]string{"PAYPAL_WEBHOOK_ID": "WH-TEST"}

	t.Run("not POST", func(t *testing.T) {
		h := &heard{}
		client := webhookApp(t, h, env(f, with))
		if status := client.Get("/paypal/webhook").Status; status != 405 {
			t.Errorf("status = %d", status)
		}
	})
	t.Run("invalid signature", func(t *testing.T) {
		bad := newFakeAPI(t)
		bad.verified = "FAILURE"
		h := &heard{}
		if status := post(webhookApp(t, h, env(bad, with)), "/api/paypal/webhook", payload, headers); status != 401 || h.count() != 0 {
			t.Errorf("status = %d, events = %d", status, h.count())
		}
	})
	t.Run("missing signature headers", func(t *testing.T) {
		h := &heard{}
		if status := post(webhookApp(t, h, env(f, with)), "/api/paypal/webhook", payload, nil); status != 400 {
			t.Errorf("status = %d", status)
		}
	})
	t.Run("not a JSON object", func(t *testing.T) {
		h := &heard{}
		if status := post(webhookApp(t, h, env(f, with)), "/api/paypal/webhook", "[1]", headers); status != 400 {
			t.Errorf("status = %d", status)
		}
	})
	t.Run("no webhook id", func(t *testing.T) {
		h := &heard{}
		if status := post(webhookApp(t, h, env(f, nil)), "/api/paypal/webhook", payload, headers); status != 500 || h.count() != 0 {
			t.Errorf("status = %d", status)
		}
	})
	t.Run("a failing listener answers 500 so PayPal retries", func(t *testing.T) {
		h := &heard{err: errors.New("db down")}
		if status := post(webhookApp(t, h, env(f, with)), "/api/paypal/webhook", payload, headers); status != 500 || h.count() != 1 {
			t.Errorf("status = %d, events = %d", status, h.count())
		}
	})
	t.Run("body over the limit", func(t *testing.T) {
		h := &heard{}
		if status := post(webhookApp(t, h, env(f, with), paypal.WithMaxBodyBytes(20)), "/api/paypal/webhook", payload, headers); status != 413 {
			t.Errorf("status = %d", status)
		}
	})
	t.Run("WithHandler runs after the dispatch and its error fails the route", func(t *testing.T) {
		h := &heard{}
		var seen string
		ok := webhookApp(t, h, env(f, with), paypal.WithHandler(func(_ context.Context, e paypal.WebhookEvent) error { seen = e.ID; return nil }))
		if status := post(ok, "/api/paypal/webhook", payload, headers); status != 200 || seen != "WH-1" {
			t.Errorf("status = %d, seen = %q", status, seen)
		}
		failing := webhookApp(t, &heard{}, env(f, with), paypal.WithHandler(func(context.Context, paypal.WebhookEvent) error { return errors.New("no") }))
		if status := post(failing, "/api/paypal/webhook", payload, headers); status != 500 {
			t.Errorf("status = %d", status)
		}
	})
}

// routedDoer serves PayPal's signing certificate itself and sends everything else to the fake API.
type routedDoer struct {
	certPEM string
	certs   int
}

func (d *routedDoer) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Host == "api.paypal.com" {
		d.certs++

		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(d.certPEM)), Request: req}, nil
	}

	return http.DefaultClient.Do(req)
}

func TestWebhookVerifiedLocally(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	doer := &routedDoer{certPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}

	f := newFakeAPI(t)
	h := &heard{}
	handler := paypal.Webhook()
	client := laraveltest.New(t, laravel.Options{
		Packages:  []laravel.Package{paypal.New(func(c *paypal.Config) { c.HTTPClient = doer })},
		Listeners: []laravel.Listener{h.listener()},
		Routes:    laravel.Routes{API: func(route *routing.Router, _ *config.Config) { route.Post("/paypal/webhook", handler) }},
	}, laraveltest.Env(env(f, map[string]string{"PAYPAL_WEBHOOK_ID": "WH-TEST", "PAYPAL_WEBHOOK_VERIFICATION": "local"})))

	// A genuine event is accepted and dispatched; the certificate is downloaded once.
	good := signedHeaders(t, key, "WH-TEST", payload)
	for range 2 {
		if status := post(client, "/api/paypal/webhook", payload, good); status != 200 {
			t.Fatalf("status = %d", status)
		}
	}
	if h.count() != 2 || doer.certs != 1 {
		t.Errorf("events = %d, certificate downloads = %d", h.count(), doer.certs)
	}
	// A body that does not match the signature, a signature for another webhook and an untrusted certificate URL are refused.
	if status := post(client, "/api/paypal/webhook", strings.Replace(payload, "WH-1", "WH-2", 1), good); status != 401 {
		t.Errorf("tampered body: status = %d", status)
	}
	if status := post(client, "/api/paypal/webhook", payload, signedHeaders(t, key, "WH-OTHER", payload)); status != 401 {
		t.Errorf("other webhook: status = %d", status)
	}
	evil := signedHeaders(t, key, "WH-TEST", payload)
	evil["PAYPAL-CERT-URL"] = "https://evil.example/cert.pem"
	if status := post(client, "/api/paypal/webhook", payload, evil); status != 401 {
		t.Errorf("untrusted certificate: status = %d", status)
	}
	if h.count() != 2 {
		t.Errorf("events = %d: nothing unverified may reach a listener", h.count())
	}
	for _, p := range f.seen() {
		if strings.Contains(p, "verify-webhook-signature") {
			t.Error("local verification must not call PayPal's verify endpoint")
		}
	}
}

func TestEventFakeRecordsTheWebhookEvent(t *testing.T) {
	f := newFakeAPI(t)
	h := &heard{}
	client := webhookApp(t, h, env(f, map[string]string{"PAYPAL_WEBHOOK_ID": "WH-TEST"}))
	dispatched := eventtest.New(client)

	headers := map[string]string{
		"PAYPAL-AUTH-ALGO": "SHA256withRSA", "PAYPAL-CERT-URL": certURL, "PAYPAL-TRANSMISSION-ID": "tx-1",
		"PAYPAL-TRANSMISSION-SIG": "c2ln", "PAYPAL-TRANSMISSION-TIME": "2026-12-02T10:00:00Z",
	}
	if status := post(client, "/api/paypal/webhook", payload, headers); status != 200 {
		t.Fatalf("status = %d", status)
	}
	dispatched.AssertDispatched(func(e paypal.WebhookEvent) bool { return e.Is("PAYMENT.CAPTURE.COMPLETED") && e.ID == "WH-1" })
	if h.count() != 0 {
		t.Error("the fake replaces the listeners")
	}
}

func TestMockFromTheCoreModuleWorksAsTheHTTPClient(t *testing.T) {
	mock := paypaltest.New()
	mock.AddResponse(map[string]any{"access_token": "t", "token_type": "Bearer", "expires_in": 32400}, 200)
	mock.AddResponse(map[string]any{"id": "ORD-1", "status": "CREATED"}, 201)

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{paypal.New(func(cfg *paypal.Config) { cfg.HTTPClient = mock })},
	}, laraveltest.Env(map[string]string{"PAYPAL_SANDBOX_CLIENT_ID": "id", "PAYPAL_SANDBOX_CLIENT_SECRET": "secret"}))

	order, err := paypal.From(client.Context()).ShowOrderDetails(client.Context(), "ORD-1")
	if err != nil || order.Status != "CREATED" {
		t.Fatalf("%v %v", order, err)
	}
	if mock.LastRequest().Path() != "/v2/checkout/orders/ORD-1" || mock.LastRequest().Header.Get("Authorization") != "Bearer t" {
		t.Errorf("request = %+v", mock.LastRequest())
	}
}
