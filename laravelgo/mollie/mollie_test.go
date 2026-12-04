package mollie_test

import (
	"context"
	"errors"
	"io"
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

	"github.com/ozkanozcan/ozsuite-go/laravelgo/mollie"
	core "github.com/ozkanozcan/ozsuite-go/mollie"
	"github.com/ozkanozcan/ozsuite-go/mollie/molliletest"
)

const (
	key       = "test_dHar4XY7LxsDOtmnkVtjNVWXLSlXsM"
	eventBody = `{"resource":"event","id":"event_abc","type":"payment.paid","entityId":"tr_7UhSN1zuXS","_embedded":{"entity":{"resource":"payment","id":"tr_7UhSN1zuXS","status":"paid"}}}`
)

// fakeAPI answers Mollie's API from a table and records "METHOD path" and bodies.
type fakeAPI struct {
	*httptest.Server
	mu     sync.Mutex
	routes map[string]struct {
		status int
		body   string
	}
	seen   []string
	bodies []string
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{routes: map[string]struct {
		status int
		body   string
	}{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.seen = append(f.seen, r.Method+" "+r.URL.Path)
		f.bodies = append(f.bodies, string(raw))
		route, ok := f.routes[r.Method+" "+r.URL.Path]
		f.mu.Unlock()
		if !ok {
			route.status, route.body = 500, `{"status":500,"title":"unrouted","detail":"no route"}`
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(route.status)
		_, _ = io.WriteString(w, route.body)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeAPI) on(route string, status int, body string) *fakeAPI {
	f.mu.Lock()
	f.routes[route] = struct {
		status int
		body   string
	}{status, body}
	f.mu.Unlock()

	return f
}

func (f *fakeAPI) paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.seen...)
}

type heard struct {
	mu     sync.Mutex
	events []mollie.Event
	legacy []mollie.LegacyPaymentWebhook
	err    error
}

func (h *heard) listeners() []laravel.Listener {
	return []laravel.Listener{
		laravel.Listen(func(_ context.Context, e mollie.Event) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.events = append(h.events, e)

			return h.err
		}),
		laravel.Listen(func(_ context.Context, e mollie.LegacyPaymentWebhook) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.legacy = append(h.legacy, e)

			return nil
		}),
	}
}

func (h *heard) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.events)
}

func app(t *testing.T, vars map[string]string, h *heard, configure ...func(*mollie.Config)) *laraveltest.Client {
	t.Helper()
	if _, ok := vars["MOLLIE_KEY"]; !ok {
		vars["MOLLIE_KEY"] = key
	}
	hook, legacy := mollie.Webhook(), mollie.LegacyWebhook()
	opts := laravel.Options{
		Packages: []laravel.Package{mollie.New(configure...)},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Post("/mollie/webhook", hook)
			route.Post("/mollie/legacy", legacy)
		}},
	}
	if h != nil {
		opts.Listeners = h.listeners()
	}

	return laraveltest.New(t, opts, laraveltest.Env(vars))
}

func post(c *laraveltest.Client, path, body string, headers map[string]string) int {
	for k, v := range headers {
		c = c.WithHeader(k, v)
	}

	return c.PostBody(path, "application/json", []byte(body)).Status
}

func postForm(c *laraveltest.Client, path, body string) int {
	return c.PostBody(path, "application/x-www-form-urlencoded", []byte(body)).Status
}

func sig(secret string) map[string]string {
	return map[string]string{core.SignatureHeader: core.Sign([]byte(eventBody), secret)}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFakeAPI(t)
	client := app(t, map[string]string{
		"MOLLIE_RETRY_STRATEGY": "Exponential", "MOLLIE_RETRY_MAX_RETRIES": "3", "MOLLIE_RETRY_DELAY_MS": "250",
		"MOLLIE_RETRY_EXPONENTIAL_MULTIPLIER": "3.0", "MOLLIE_RETRY_EXPONENTIAL_MAX_DELAY_MS": "9000", "MOLLIE_RETRY_EXPONENTIAL_JITTER": "false",
		"MOLLIE_WEBHOOKS_ENABLED": "true", "MOLLIE_WEBHOOKS_PATH": "/hooks/m", "MOLLIE_WEBHOOK_SIGNING_SECRETS": "a, b",
		"MOLLIE_TESTMODE": "true", "MOLLIE_IDEMPOTENCY": "false", "MOLLIE_TIMEOUT": "5", "MOLLIE_CONNECT_TIMEOUT": "2",
		"MOLLIE_API_URL": f.URL, "MOLLIE_CLIENT_ID": "app_9", "MOLLIE_CLIENT_SECRET": "client-secret", "MOLLIE_REDIRECT_URI": "https://example.org/cb",
	}, nil)

	pkg := laravel.ServicesOf[*mollie.Package](client.Context())
	cfg := pkg.Config()
	p := cfg.Retry
	if cfg.Key != key || p.MaxRetries != 3 || p.Delay != 250*time.Millisecond || p.Strategy != core.Exponential || p.Multiplier != 3 ||
		p.MaxDelay != 9*time.Second || p.Jitter || !cfg.WebhooksEnabled || cfg.WebhooksPath != "/hooks/m" ||
		len(cfg.SigningSecrets) != 2 || cfg.SigningSecrets[1] != "b" || cfg.Testmode == nil || !*cfg.Testmode ||
		!cfg.DisableIdempotency || cfg.Timeout != 5*time.Second || cfg.ConnectTimeout != 2*time.Second || cfg.APIURL != f.URL {
		t.Errorf("config = %+v", cfg)
	}
	connect := pkg.Connect()
	if connect == nil || !strings.Contains(connect.AuthorizeURL("s"), "client_id=app_9") || strings.Contains(connect.String(), "client-secret") {
		t.Errorf("connect = %v", connect)
	}
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, map[string]string{}, nil)
	pkg := laravel.ServicesOf[*mollie.Package](client.Context())
	cfg := pkg.Config()
	if cfg.Retry.MaxRetries != 5 || cfg.Retry.Delay != time.Second || cfg.Retry.Strategy != core.Linear || cfg.WebhooksEnabled ||
		cfg.WebhooksPath != "/webhooks/mollie" || len(cfg.SigningSecrets) != 0 || cfg.Testmode != nil || cfg.DisableIdempotency ||
		cfg.Timeout != 30*time.Second || pkg.Connect() != nil {
		t.Errorf("defaults = %+v", cfg)
	}
	if mollie.From(client.Context()) == nil || mollie.From(client.Context()).UsesAccessToken() {
		t.Error("From")
	}
}

func TestRegisterFailsWithoutAKey(t *testing.T) {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{mollie.New()}, Env: config.NewEnv(map[string]string{})})
	if err == nil || !strings.Contains(err.Error(), "MOLLIE_KEY") || !errors.Is(err, mollie.ErrConfig) {
		t.Fatalf("error = %v", err)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"MOLLIE_RETRY_MAX_RETRIES": "3"}, nil, func(c *mollie.Config) { c.Retry.MaxRetries = 0 })
	if mollie.From(client.Context()).RetryPolicy().MaxRetries != 0 {
		t.Error("override")
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := mollie.New()
	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{"MOLLIE_KEY": key}))
		if mollie.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
	if mollie.New().Client() != nil {
		t.Fatal("no client before Register")
	}
}

func TestTheClientTalksToMollie(t *testing.T) {
	f := newFakeAPI(t).on("GET /v2/payments/tr_1", 200, `{"id":"tr_1","status":"paid"}`)
	client := app(t, map[string]string{"MOLLIE_API_URL": f.URL}, nil)
	p, err := mollie.From(client.Context()).GetPayment(client.Context(), "tr_1")
	if err != nil || !p.IsPaid() {
		t.Fatalf("%v %v", p, err)
	}
}

func TestAMockFromTheCoreModuleWorksAsTheHTTPClient(t *testing.T) {
	mock := molliletest.New()
	mock.AddResponse(map[string]any{"id": "tr_1", "status": "open"}, 200)
	client := app(t, map[string]string{}, nil, func(c *mollie.Config) { c.HTTPClient = mock })
	if _, err := mollie.From(client.Context()).GetPayment(client.Context(), "tr_1"); err != nil {
		t.Fatal(err)
	}
	mock.AssertSent(t, "GET", "/v2/payments/tr_1")
}

func TestASignedWebhookDispatchesTheEvent(t *testing.T) {
	h := &heard{}
	client := app(t, map[string]string{"MOLLIE_WEBHOOK_SIGNING_SECRETS": "old-secret,new-secret"}, h)
	for _, secret := range []string{"new-secret", "old-secret"} {
		if status := post(client, "/api/mollie/webhook", eventBody, sig(secret)); status != 200 {
			t.Fatalf("%s: status = %d", secret, status)
		}
	}
	if h.count() != 2 || h.events[0].EntityID != "tr_7UhSN1zuXS" || !h.events[0].Is("payment.paid") {
		t.Errorf("events = %v", h.events)
	}
	var p core.Payment
	if err := h.events[0].Entity(&p); err != nil || !p.IsPaid() {
		t.Errorf("entity = %v %v", p, err)
	}
}

func TestMissingAndWrongSignaturesGet401(t *testing.T) {
	h := &heard{}
	client := app(t, map[string]string{"MOLLIE_WEBHOOK_SIGNING_SECRETS": "s"}, h)
	for name, status := range map[string]int{
		"none":     post(client, "/api/mollie/webhook", eventBody, nil),
		"stranger": post(client, "/api/mollie/webhook", eventBody, sig("stranger")),
		"tampered": post(client, "/api/mollie/webhook", strings.Replace(eventBody, "paid", "failed", 1), sig("s")),
	} {
		if status != 401 {
			t.Errorf("%s: status = %d", name, status)
		}
	}
	if h.count() != 0 {
		t.Error("nothing unverified may reach a listener")
	}
}

func TestBadBodiesAndMissingSecretsAreRefused(t *testing.T) {
	client := app(t, map[string]string{"MOLLIE_WEBHOOK_SIGNING_SECRETS": "s"}, nil)
	if status := post(client, "/api/mollie/webhook", "not json", map[string]string{core.SignatureHeader: core.Sign([]byte("not json"), "s")}); status != 400 {
		t.Errorf("not json: %d", status)
	}
	bare := app(t, map[string]string{}, nil)
	if status := post(bare, "/api/mollie/webhook", eventBody, sig("anything")); status != 500 {
		t.Errorf("no secrets: %d", status)
	}
}

func TestAFailingListenerAnswers500(t *testing.T) {
	h := &heard{err: errors.New("boom")}
	client := app(t, map[string]string{"MOLLIE_WEBHOOK_SIGNING_SECRETS": "s"}, h)
	if status := post(client, "/api/mollie/webhook", eventBody, sig("s")); status != 500 {
		t.Errorf("status = %d", status)
	}
}

func TestACustomDispatcherReplacesTheEventDispatch(t *testing.T) {
	var got []string
	hook := mollie.Webhook(mollie.WithDispatcher(func(_ context.Context, e mollie.Event) error { got = append(got, e.ID); return nil }))
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{mollie.New()},
		Routes:   laravel.Routes{API: func(route *routing.Router, _ *config.Config) { route.Post("/mollie/webhook", hook) }},
	}, laraveltest.Env(map[string]string{"MOLLIE_KEY": key, "MOLLIE_WEBHOOK_SIGNING_SECRETS": "s"}))
	if status := post(client, "/api/mollie/webhook", eventBody, sig("s")); status != 200 || len(got) != 1 || got[0] != "event_abc" {
		t.Errorf("status = %d, got = %v", status, got)
	}
}

func TestEventFakeRecordsTheWebhookEvent(t *testing.T) {
	client := app(t, map[string]string{"MOLLIE_WEBHOOK_SIGNING_SECRETS": "s"}, &heard{})
	dispatched := eventtest.New(client)
	if status := post(client, "/api/mollie/webhook", eventBody, sig("s")); status != 200 {
		t.Fatalf("status = %d", status)
	}
	dispatched.AssertDispatched(func(e mollie.Event) bool { return e.ID == "event_abc" && e.Is("payment.paid") })
}

func TestALegacyWebhookFetchesThePaymentAndDispatchesIt(t *testing.T) {
	f := newFakeAPI(t).
		on("GET /v2/payments/tr_7UhSN1zuXS", 200, `{"id":"tr_7UhSN1zuXS","status":"paid"}`).
		on("GET /v2/payments/tr_gone", 404, `{"status":404,"title":"Not Found","detail":"gone"}`)
	h := &heard{}
	client := app(t, map[string]string{"MOLLIE_API_URL": f.URL}, h)

	if status := postForm(client, "/api/mollie/legacy", "id=tr_7UhSN1zuXS"); status != 200 {
		t.Fatalf("status = %d", status)
	}
	if len(h.legacy) != 1 || !h.legacy[0].Payment.IsPaid() {
		t.Errorf("legacy = %v", h.legacy)
	}
	if status := postForm(client, "/api/mollie/legacy", "id=tr_gone"); status != 404 {
		t.Errorf("unknown: %d", status)
	}
	if status := postForm(client, "/api/mollie/legacy", "nothing"); status != 400 {
		t.Errorf("no id: %d", status)
	}
}

const permissions = `{"count":1,"_embedded":{"permissions":[{"id":"webhooks.write","granted":true}]}}`

func TestTheSetupCommandCreatesTheWebhookAndPrintsTheSecret(t *testing.T) {
	f := newFakeAPI(t).
		on("GET /v2/permissions", 200, permissions).
		on("POST /v2/webhooks", 201, `{"resource":"webhook","id":"hook_1","webhookSecret":"whsec_fresh"}`)
	client := app(t, map[string]string{"MOLLIE_KEY": "access_token_for_tests", "MOLLIE_API_URL": f.URL, "MOLLIE_WEBHOOK_SIGNING_SECRETS": "existing"}, nil)

	client.Command("mollie:setup-webhook --url=https://shop.example/webhooks/mollie --events=payment.paid,refund.refunded --testmode=no").
		AssertSuccessful().
		AssertOutputContains("MOLLIE_WEBHOOK_SIGNING_SECRETS=existing,whsec_fresh")

	f.mu.Lock()
	defer f.mu.Unlock()
	body := f.bodies[len(f.bodies)-1]
	for _, want := range []string{`"url":"https://shop.example/webhooks/mollie"`, `"eventTypes":["payment.paid","refund.refunded"]`, `"testmode":false`} {
		if !strings.Contains(body, want) {
			t.Errorf("body %s lacks %s", body, want)
		}
	}
}

func TestTheSetupCommandExplainsWhenTheKeyIsNotAnAccessToken(t *testing.T) {
	client := app(t, map[string]string{}, nil)
	client.Command("mollie:setup-webhook --url=https://shop.example/hook").
		AssertSuccessful().
		AssertErrorOutputContains("you need to provide an access token")
}

func TestTheSetupCommandChecksItsInput(t *testing.T) {
	client := app(t, map[string]string{}, nil)
	client.Command("mollie:setup-webhook --url=https://x.test --events=bogus.event").AssertFailed()
	client.Command("mollie:setup-webhook").AssertFailed()
}

func TestTheSetupCommandStopsWithoutThePermission(t *testing.T) {
	f := newFakeAPI(t).on("GET /v2/permissions", 200, `{"count":1,"_embedded":{"permissions":[{"id":"webhooks.write","granted":false}]}}`)
	client := app(t, map[string]string{"MOLLIE_KEY": "access_x", "MOLLIE_API_URL": f.URL}, nil)
	client.Command("mollie:setup-webhook --url=https://x.test/h").AssertSuccessful().AssertErrorOutputContains("do not have permission")
	for _, p := range f.paths() {
		if strings.HasPrefix(p, "POST") {
			t.Error("must not create the webhook")
		}
	}
}

func TestTheSetupCommandReportsMollieRejectingTheRequest(t *testing.T) {
	f := newFakeAPI(t).
		on("GET /v2/permissions", 200, permissions).
		on("POST /v2/webhooks", 422, `{"status":422,"title":"Unprocessable Entity","detail":"URL must be public","field":"url"}`)
	client := app(t, map[string]string{"MOLLIE_KEY": "access_x", "MOLLIE_API_URL": f.URL}, nil)
	client.Command("mollie:setup-webhook --url=http://localhost/h").AssertFailed().AssertOutputContains("url: URL must be public")
}
