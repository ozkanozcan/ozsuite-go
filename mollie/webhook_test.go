package mollie_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

const eventBody = `{"resource":"event","id":"event_abc","type":"payment.paid","entityId":"tr_7UhSN1zuXS","createdAt":"2026-12-03T10:00:00+00:00","_embedded":{"entity":{"resource":"payment","id":"tr_7UhSN1zuXS","mode":"test","status":"paid","amount":{"currency":"EUR","value":"10.00"}}},"_links":{"self":{"href":"https://api.mollie.com/v2/events/event_abc"}}}`

func TestAValidSignaturePasses(t *testing.T) {
	v := mollie.NewSignatureValidator("secret-1")
	header := mollie.Sign([]byte(eventBody), "secret-1")
	if !strings.HasPrefix(header, "sha256=") || len(header) != len("sha256=")+64 {
		t.Errorf("header = %s", header)
	}
	noErr(t, v.Validate([]byte(eventBody), header))
	eq(t, mollie.SignatureHeader, "X-Mollie-Signature")
}

func TestAKnownHMACVectorMatches(t *testing.T) {
	// RFC 4231 test case 2.
	eq(t, mollie.Sign([]byte("what do ya want for nothing?"), "Jefe"), "sha256=5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843")
}

func TestATamperedBodyOrWrongSecretFails(t *testing.T) {
	v := mollie.NewSignatureValidator("secret-1")
	header := mollie.Sign([]byte(eventBody), "secret-1")
	err := v.Validate([]byte("{}"), header)
	if !errors.Is(err, mollie.ErrInvalidSignature) || !strings.Contains(err.Error(), "does not match") {
		t.Error(err)
	}
	if v.Validate([]byte(eventBody), mollie.Sign([]byte(eventBody), "other")) == nil {
		t.Error("wrong secret")
	}
}

func TestSeveralSecretsAndSignaturesCoverARotation(t *testing.T) {
	v := mollie.NewSignatureValidator(mollie.ParseSecrets(" old , new ,, ")...)
	byOld, byNew := mollie.Sign([]byte(eventBody), "old"), mollie.Sign([]byte(eventBody), "new")
	bogus := "sha256=" + strings.Repeat("0", 64)
	for _, h := range []string{byOld, byNew, bogus + ", " + byNew} {
		noErr(t, v.Validate([]byte(eventBody), h))
	}
}

func TestMissingMalformedAndUnconfiguredCasesAreRejected(t *testing.T) {
	v := mollie.NewSignatureValidator("secret-1")
	for _, h := range []string{"", "  ", "abcdef", "sha256=zz", "sha256=abc", "md5=00"} {
		if err := v.Validate([]byte("{}"), h); !errors.Is(err, mollie.ErrInvalidSignature) {
			t.Errorf("%q: %v", h, err)
		}
	}
	if err := mollie.NewSignatureValidator().Validate([]byte("{}"), "sha256=00"); err == nil || !strings.Contains(err.Error(), "no signing secrets") {
		t.Error(err)
	}
	if mollie.NewSignatureValidator(" ", "").HasSecrets() || strings.Contains(v.String(), "secret-1") {
		t.Error("HasSecrets / String")
	}
}

func TestAFullEventExposesItsEntity(t *testing.T) {
	e := must(mollie.ParseEvent([]byte(eventBody)))
	if e.ID != "event_abc" || !e.Is("payment.paid") || e.Category() != "payment" || e.EntityID != "tr_7UhSN1zuXS" || !e.HasEntity() {
		t.Errorf("event = %+v", e)
	}
	var p mollie.Payment
	noErr(t, e.Entity(&p))
	if !p.IsPaid() || p.ID != "tr_7UhSN1zuXS" {
		t.Errorf("payment = %+v", p)
	}
}

func TestASimpleEventHasNoEntity(t *testing.T) {
	e := must(mollie.ParseEvent([]byte(`{"resource":"event","id":"event_1","type":"payment-link.paid","entityId":"pl_1"}`)))
	eq(t, e.Category(), "payment-link")
	var p mollie.Payment
	if e.HasEntity() || !errors.Is(e.Entity(&p), mollie.ErrDecode) {
		t.Error("simple payload")
	}
	if _, err := mollie.ParseEvent([]byte("not json")); !errors.Is(err, mollie.ErrDecode) {
		t.Error(err)
	}
}

func TestEveryDocumentedEventTypeIsListed(t *testing.T) {
	for _, name := range []string{"*", "payment.paid", "payment-link.paid", "refund.refunded", "profile.verified", "sales-invoice.issued"} {
		if !mollie.IsEventType(name) {
			t.Errorf("%s missing", name)
		}
	}
	if mollie.IsEventType("bogus.event") {
		t.Error("bogus")
	}
}

func TestLegacyWebhooksCarryAnIDAsAFormOrJSON(t *testing.T) {
	for body, want := range map[string]string{"id=tr_7UhSN1zuXS": "tr_7UhSN1zuXS", "foo=1&id=tr_a%2Fb": "tr_a/b", `{"id":"tr_json"}`: "tr_json"} {
		eq(t, must(mollie.ParseLegacyWebhook([]byte(body))), want)
	}
	for _, bad := range []string{"", "id=", "other=1"} {
		if _, err := mollie.ParseLegacyWebhook([]byte(bad)); !errors.Is(err, mollie.ErrInvalidArgument) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestALegacyWebhookFetchesThePaymentByID(t *testing.T) {
	f := newFake(t).on("GET /v2/payments/tr_7UhSN1zuXS", 200, payment("tr_7UhSN1zuXS", "paid"))
	c := f.client(t)
	if !must(c.PaymentFromWebhook(context.Background(), []byte("id=tr_7UhSN1zuXS"))).IsPaid() {
		t.Error("paid")
	}
	if _, err := c.PaymentFromWebhook(context.Background(), []byte("nothing")); err == nil {
		t.Error("no id")
	}
}

func serve(h http.Handler, method, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/webhooks/mollie", strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestTheHandlerVerifiesAndDelivers(t *testing.T) {
	var got []mollie.Event
	h := &mollie.WebhookHandler{
		Validator: mollie.NewSignatureValidator("old", "new"),
		Handle:    func(_ context.Context, e mollie.Event) error { got = append(got, e); return nil },
	}
	sig := func(secret string) map[string]string {
		return map[string]string{mollie.SignatureHeader: mollie.Sign([]byte(eventBody), secret)}
	}

	for _, secret := range []string{"new", "old"} {
		rec := serve(h, "POST", eventBody, sig(secret))
		body, _ := io.ReadAll(rec.Body)
		if rec.Code != 200 || string(body) != "[]" {
			t.Errorf("%s: %d %s", secret, rec.Code, body)
		}
	}
	if len(got) != 2 || got[0].EntityID != "tr_7UhSN1zuXS" {
		t.Errorf("events = %v", got)
	}
	got = nil
	eq(t, serve(h, "POST", eventBody, nil).Code, 401)
	eq(t, serve(h, "POST", eventBody, sig("stranger")).Code, 401)
	eq(t, serve(h, "POST", strings.Replace(eventBody, "paid", "failed", 1), sig("new")).Code, 401)
	if len(got) != 0 {
		t.Error("nothing may be delivered")
	}
}

func TestTheHandlerRefusesOtherMethodsBadBodiesAndMissingSecrets(t *testing.T) {
	h := &mollie.WebhookHandler{Validator: mollie.NewSignatureValidator("s")}
	rec := serve(h, "GET", "", nil)
	if rec.Code != 405 || rec.Header().Get("Allow") != "POST" {
		t.Errorf("GET: %d", rec.Code)
	}
	eq(t, serve(h, "POST", "not json", map[string]string{mollie.SignatureHeader: mollie.Sign([]byte("not json"), "s")}).Code, 400)
	eq(t, serve(&mollie.WebhookHandler{Validator: mollie.NewSignatureValidator()}, "POST", eventBody, nil).Code, 500)
	small := &mollie.WebhookHandler{Validator: mollie.NewSignatureValidator("s"), MaxBodyBytes: 10}
	eq(t, serve(small, "POST", eventBody, nil).Code, 413)
}

func TestAFailingHandlerAnswers500SoMollieRetries(t *testing.T) {
	h := &mollie.WebhookHandler{
		Validator: mollie.NewSignatureValidator("s"),
		Handle:    func(context.Context, mollie.Event) error { return errors.New("boom") },
	}
	eq(t, serve(h, "POST", eventBody, map[string]string{mollie.SignatureHeader: mollie.Sign([]byte(eventBody), "s")}).Code, 500)
}
