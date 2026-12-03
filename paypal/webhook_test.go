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
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/paypal"
	"github.com/ozkanozcan/ozsuite-go/paypal/paypaltest"
)

const (
	certURL = "https://api.paypal.com/v1/notifications/certs/CERT-360caa42-fca2a594-1d93a270"
	event   = `{"id":"WH-1","event_type":"PAYMENT.CAPTURE.COMPLETED","resource_type":"capture","summary":"Payment completed","create_time":"2026-12-02T10:00:00Z","resource":{"id":"CAP-1","status":"COMPLETED"}}`
)

type signer struct {
	key     *rsa.PrivateKey
	certPEM string
}

func newSigner(t *testing.T) *signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "messageverificationcerts.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return &signer{key: key, certPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func (s *signer) headers(t *testing.T, webhookID, body string) paypal.WebhookHeaders {
	t.Helper()
	message := fmt.Sprintf("tx-123|2026-12-02T10:00:00Z|%s|%d", webhookID, crc32.ChecksumIEEE([]byte(body)))
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	return paypal.WebhookHeaders{
		AuthAlgo: "SHA256withRSA", CertURL: certURL, TransmissionID: "tx-123",
		TransmissionSig: base64.StdEncoding.EncodeToString(signature), TransmissionTime: "2026-12-02T10:00:00Z",
	}
}

func TestWebhookEventParsesLikeThePHPValueObject(t *testing.T) {
	e := paypal.WebhookEventFromRawBody([]byte(event))
	equal(t, e.ID, "WH-1")
	if !e.Is("PAYMENT.CAPTURE.COMPLETED") || e.Is("X") {
		t.Fatal("Is")
	}
	equal(t, e.ResourceType, "capture")
	equal(t, e.Summary, "Payment completed")
	equal(t, e.CreateTime, "2026-12-02T10:00:00Z")
	equal(t, e.ResourceID(), "CAP-1")
	equal(t, e.RawPayload["resource"].(map[string]any)["status"].(string), "COMPLETED")
	var capture paypal.Capture
	if err := e.ResourceAs(&capture); err != nil {
		t.Fatal(err)
	}
	equal(t, capture.Status, "COMPLETED")
	equal(t, capture.ID, "CAP-1")

	for _, body := range []string{"{not json", "[]", "null", `"text"`, ""} {
		bad := paypal.WebhookEventFromRawBody([]byte(body))
		equal(t, bad.ID, "")
		equal(t, len(bad.Resource), 0)
		if bad.Resource == nil || bad.RawPayload == nil {
			t.Fatal("never nil")
		}
	}
	odd := paypal.WebhookEventFromRawBody([]byte(`{"id":12,"resource":"not an object"}`))
	equal(t, odd.ID, "12")
	equal(t, len(odd.Resource), 0)
}

func TestCertURLsMustBeHTTPSOnPayPalHosts(t *testing.T) {
	for url, want := range map[string]bool{
		"https://api.paypal.com/v1/notifications/certs/CERT-1":         true,
		"https://api-m.sandbox.paypal.com/v1/notifications/certs/CERT": true,
		"http://api.paypal.com/v1/notifications/certs/CERT-1":          false,
		"https://evil.example/cert":                                    false,
		"https://api.paypal.com.evil.example/cert":                     false,
		"https://user@api.paypal.com/cert":                             false,
		"https://evil.example/@api.paypal.com":                         false,
		"not a url":                                                    false,
		"":                                                             false,
	} {
		if paypal.IsValidCertURL(url) != want {
			t.Errorf("%q: want %v", url, want)
		}
	}
}

func TestWebhookHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("paypal-auth-algo", " SHA256withRSA ")
	h.Set("PAYPAL-CERT-URL", certURL)
	h.Set("Paypal-Transmission-Id", "tx")
	h.Set("Paypal-Transmission-Sig", "sig")
	got := paypal.WebhookHeadersFromHTTP(h)
	equal(t, got.AuthAlgo, "SHA256withRSA")
	if got.IsComplete() {
		t.Fatal("time is missing")
	}
	h.Set("Paypal-Transmission-Time", "now")
	if !paypal.WebhookHeadersFromHTTP(h).IsComplete() {
		t.Fatal("complete")
	}
}

func TestWebhookVerifiedThroughTheAPIWithTheRawBody(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 200, `{"verification_status":"SUCCESS"}` })
	client := newClient(t, f)
	// Key order and spacing must survive: the body is spliced in byte for byte.
	raw := `{"z":1,  "id":"WH-1","amount":1.10}`
	headers := paypal.WebhookHeaders{AuthAlgo: "SHA256withRSA", CertURL: certURL, TransmissionID: "tx-123", TransmissionSig: "sig==", TransmissionTime: "2026-12-02T10:00:00Z"}

	ok, err := client.VerifyWebhook(ctx(), headers, "WH-TEST", []byte(raw))
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	req := f.last(t)
	equal(t, req.Path, "/v1/notifications/verify-webhook-signature")
	equal(t, string(req.Body), `{"auth_algo":"SHA256withRSA","cert_url":"`+certURL+`","transmission_id":"tx-123","transmission_sig":"sig==","transmission_time":"2026-12-02T10:00:00Z","webhook_id":"WH-TEST","webhook_event":`+raw+`}`)

	// FAILURE is false, not an error.
	f2 := newFake(t, func(int, rec) (int, string) { return 200, `{"verification_status":"FAILURE"}` })
	ok, err = newClient(t, f2).VerifyWebhook(ctx(), headers, "WH-TEST", []byte(raw))
	if err != nil || ok {
		t.Fatalf("%v %v", ok, err)
	}

	// Bad input never reaches PayPal.
	before := len(f.api())
	for name, call := range map[string]func() error{
		"incomplete headers": func() error {
			_, err := client.VerifyWebhook(ctx(), paypal.WebhookHeaders{}, "W", []byte(raw))
			return err
		},
		"no webhook id": func() error { _, err := client.VerifyWebhook(ctx(), headers, "", []byte(raw)); return err },
		"not json":      func() error { _, err := client.VerifyWebhook(ctx(), headers, "W", []byte("nope")); return err },
		"array":         func() error { _, err := client.VerifyWebhook(ctx(), headers, "W", []byte("[1]")); return err },
	} {
		if err := call(); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	equal(t, len(f.api()), before)

	// The configured webhook id is used by VerifyWebhookRequest.
	if _, err := client.VerifyWebhookRequest(ctx(), headers, []byte(raw)); !errors.Is(err, paypal.ErrConfig) {
		t.Fatal(err)
	}
	cfg := paypal.SandboxConfig("a", "b")
	cfg.APIURL, cfg.WebhookID = f.URL, "WH-CONFIGURED"
	configured, _ := paypal.New(cfg)
	if ok, err := configured.VerifyWebhookRequest(ctx(), headers, []byte(raw)); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	contains(t, string(f.last(t).Body), `"webhook_id":"WH-CONFIGURED"`)
}

func TestWebhookVerifiedLocallyAgainstTheCertificate(t *testing.T) {
	s := newSigner(t)
	mock := paypaltest.New()
	mock.AddRawResponse(200, nil, s.certPEM)
	client, err := mock.Client()
	if err != nil {
		t.Fatal(err)
	}
	headers := s.headers(t, "WH-TEST", event)

	if !client.VerifyWebhookLocally(ctx(), headers, "WH-TEST", []byte(event)) {
		t.Fatal("a genuine webhook must verify")
	}
	// The certificate is cached: no second download.
	if !client.VerifyWebhookLocally(ctx(), headers, "WH-TEST", []byte(event)) {
		t.Fatal("second verify")
	}
	equal(t, mock.RequestCount(), 1)
	equal(t, mock.LastRequest().URL.String(), certURL)
	equal(t, mock.LastRequest().Method, "GET")
	equal(t, mock.LastRequest().Header.Get("Authorization"), "") // no token goes to the certificate host

	// A tampered body, another webhook id, an untrusted certificate URL, a wrong algorithm or a bad signature fail.
	if client.VerifyWebhookLocally(ctx(), headers, "WH-TEST", []byte(`{"id":"WH-2"}`)) {
		t.Error("tampered body")
	}
	if client.VerifyWebhookLocally(ctx(), headers, "WH-OTHER", []byte(event)) {
		t.Error("other webhook id")
	}
	evil := headers
	evil.CertURL = "https://evil.example/cert.pem"
	if client.VerifyWebhookLocally(ctx(), evil, "WH-TEST", []byte(event)) {
		t.Error("untrusted cert url")
	}
	md5 := headers
	md5.AuthAlgo = "SHA1withRSA"
	if client.VerifyWebhookLocally(ctx(), md5, "WH-TEST", []byte(event)) {
		t.Error("only SHA256withRSA")
	}
	junk := headers
	junk.TransmissionSig = "!!!not base64!!!"
	if client.VerifyWebhookLocally(ctx(), junk, "WH-TEST", []byte(event)) {
		t.Error("bad signature encoding")
	}
	other := newSigner(t)
	if paypal.VerifyWithCertificate(headers, "WH-TEST", []byte(event), []byte(other.certPEM)) {
		t.Error("another key")
	}
	if paypal.VerifyWithCertificate(headers, "WH-TEST", []byte(event), []byte("not a pem")) {
		t.Error("bad pem")
	}
	// An empty algorithm defaults to SHA256withRSA.
	noAlgo := headers
	noAlgo.AuthAlgo = ""
	if !paypal.VerifyWithCertificate(noAlgo, "WH-TEST", []byte(event), []byte(s.certPEM)) {
		t.Error("default algorithm")
	}
}

func TestFailedCertificateDownloadsAreNotCached(t *testing.T) {
	s := newSigner(t)
	mock := paypaltest.New()
	mock.AddRawResponse(404, nil, "gone")
	mock.AddRawResponse(302, nil, "redirect page")
	mock.AddRawResponse(200, nil, s.certPEM)
	client, _ := mock.Client()
	headers := s.headers(t, "W", event)
	for i := range 2 {
		if client.VerifyWebhookLocally(ctx(), headers, "W", []byte(event)) {
			t.Fatalf("attempt %d must fail", i)
		}
	}
	if !client.VerifyWebhookLocally(ctx(), headers, "W", []byte(event)) {
		t.Fatal("the third download works")
	}
	equal(t, mock.RequestCount(), 3)
}

// --- the HTTP handler ---

type handlerFixture struct {
	t      *testing.T
	api    *fakePayPal
	client *paypal.Client
	signer *signer
	mu     sync.Mutex
	events []paypal.WebhookEvent
	fail   error
	status string
}

func newHandlerFixture(t *testing.T) *handlerFixture {
	t.Helper()
	h := &handlerFixture{t: t, signer: newSigner(t), status: "SUCCESS"}
	h.api = newFake(t, func(int, rec) (int, string) { return 200, `{"verification_status":"` + h.status + `"}` })

	return h
}

func (h *handlerFixture) handler(local bool, webhookID string) *paypal.WebhookHandler {
	cfg := paypal.SandboxConfig("a", "b")
	cfg.APIURL = h.api.URL
	opts := []paypal.Option{paypal.WithRetryPolicy(paypal.NoRetry())}
	if local {
		mock := paypaltest.New()
		for range 10 {
			mock.AddRawResponse(200, nil, h.signer.certPEM)
		}
		opts = append(opts, paypal.WithHTTPClient(mock))
	}
	client, err := paypal.New(cfg, opts...)
	if err != nil {
		h.t.Fatal(err)
	}
	client.SetAccessToken("t", "Bearer")

	return &paypal.WebhookHandler{
		Client: client, WebhookID: webhookID, Local: local, Logger: nil,
		Handle: func(_ context.Context, e paypal.WebhookEvent) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.events = append(h.events, e)

			return h.fail
		},
	}
}

func (h *handlerFixture) request(method, body string, headers paypal.WebhookHeaders) *http.Request {
	r := httptest.NewRequest(method, "/paypal/webhook", strings.NewReader(body))
	for name, value := range map[string]string{
		paypal.AuthAlgoHeader: headers.AuthAlgo, paypal.CertURLHeader: headers.CertURL, paypal.TransmissionIDHeader: headers.TransmissionID,
		paypal.TransmissionSigHeader: headers.TransmissionSig, paypal.TransmissionTimeHeader: headers.TransmissionTime,
	} {
		if value != "" {
			r.Header.Set(name, value)
		}
	}

	return r
}

func serve(handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	return w
}

func TestWebhookHandlerStatuses(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(fmt.Sprintf("local=%v", local), func(t *testing.T) {
			h := newHandlerFixture(t)
			signed := h.signer.headers(t, "WH-TEST", event)
			handler := h.handler(local, "WH-TEST")

			// 200 and the event reaches the handler.
			w := serve(handler, h.request("POST", event, signed))
			equal(t, w.Code, 200)
			equal(t, len(h.events), 1)
			equal(t, h.events[0].ID, "WH-1")
			equal(t, h.events[0].ResourceID(), "CAP-1")

			// 405 with an Allow header.
			w = serve(handler, h.request("GET", "", signed))
			equal(t, w.Code, 405)
			equal(t, w.Header().Get("Allow"), "POST")

			// 400: not JSON, a JSON array, missing headers.
			equal(t, serve(handler, h.request("POST", "{nope", signed)).Code, 400)
			equal(t, serve(handler, h.request("POST", "[1]", signed)).Code, 400)
			incomplete := signed
			incomplete.TransmissionID = ""
			equal(t, serve(handler, h.request("POST", event, incomplete)).Code, 400)

			// 401 for a signature that does not match (wrong body for the signature, or PayPal says FAILURE).
			if local {
				equal(t, serve(handler, h.request("POST", `{"id":"other"}`, signed)).Code, 401)
			} else {
				h.status = "FAILURE"
				equal(t, serve(handler, h.request("POST", event, signed)).Code, 401)
				h.status = "SUCCESS"
			}
			equal(t, len(h.events), 1) // nothing unverified reached the handler

			// 500 when the handler fails, so PayPal retries.
			h.fail = errors.New("db down")
			equal(t, serve(handler, h.request("POST", event, signed)).Code, 500)
			h.fail = nil

			// 413 for a body over the limit.
			small := h.handler(local, "WH-TEST")
			small.MaxBodyBytes = 10
			equal(t, serve(small, h.request("POST", event, signed)).Code, 413)

			// 500 without a webhook id (and nothing configured).
			equal(t, serve(h.handler(local, ""), h.request("POST", event, signed)).Code, 500)
		})
	}
}

func TestWebhookHandlerTakesTheWebhookIDFromTheConfig(t *testing.T) {
	h := newHandlerFixture(t)
	cfg := paypal.SandboxConfig("a", "b")
	cfg.APIURL, cfg.WebhookID = h.api.URL, "WH-FROM-CONFIG"
	client, _ := paypal.New(cfg, paypal.WithoutCredentialCheck())
	client.SetAccessToken("t", "Bearer")
	handler := &paypal.WebhookHandler{Client: client}

	headers := h.signer.headers(t, "x", event)
	equal(t, serve(handler, h.request("POST", event, headers)).Code, 200) // no Handle: verified and acknowledged
	contains(t, string(h.api.last(t).Body), `"webhook_id":"WH-FROM-CONFIG"`)

	event, status := handler.Verify(h.request("POST", event, headers))
	equal(t, status, 200)
	equal(t, event.EventType, "PAYMENT.CAPTURE.COMPLETED")
}

func TestWebhookHandlerAPIFailureIs500(t *testing.T) {
	h := newHandlerFixture(t)
	failing := newFake(t, func(int, rec) (int, string) { return 500, `{"name":"INTERNAL_SERVER_ERROR","message":"x"}` })
	cfg := paypal.SandboxConfig("a", "b")
	cfg.APIURL = failing.URL
	client, _ := paypal.New(cfg, paypal.WithoutCredentialCheck(), paypal.WithRetryPolicy(paypal.NoRetry()))
	client.SetAccessToken("t", "Bearer")
	handler := &paypal.WebhookHandler{Client: client, WebhookID: "W"}
	equal(t, serve(handler, h.request("POST", event, h.signer.headers(t, "W", event))).Code, 500)
}
