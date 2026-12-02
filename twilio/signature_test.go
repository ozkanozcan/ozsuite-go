package twilio_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/twilio"
)

// The example from Twilio's webhook security documentation.
const (
	docToken     = "12345"
	docURL       = "https://mycompany.com/myapp.php?foo=1&bar=2"
	docSignature = "GvWf1cFY/Q7PnoempGyD5oXAezc="
)

func docParams() url.Values {
	return url.Values{
		"CallSid": {"CA1234567890ABCDE"}, "Caller": {"+14158675310"}, "Digits": {"1234"},
		"From": {"+14158675310"}, "To": {"+18005551212"},
	}
}

func TestSignatureMatchesTwilioDocumentation(t *testing.T) {
	if got := twilio.Signature(docToken, docURL, docParams()); got != docSignature {
		t.Errorf("Signature = %q, want %q", got, docSignature)
	}
	if !twilio.ValidateSignature(docToken, docURL, docParams(), docSignature) {
		t.Error("the documented signature was rejected")
	}
}

func TestValidateSignatureRejects(t *testing.T) {
	tampered := docParams()
	tampered.Set("Digits", "9999")

	tests := []struct {
		name      string
		token     string
		url       string
		params    url.Values
		signature string
	}{
		{"wrong token", "other", docURL, docParams(), docSignature},
		{"wrong url", docToken, "https://mycompany.com/other.php?foo=1&bar=2", docParams(), docSignature},
		{"tampered param", docToken, docURL, tampered, docSignature},
		{"missing param", docToken, docURL, url.Values{"CallSid": {"CA1234567890ABCDE"}}, docSignature},
		{"empty signature", docToken, docURL, docParams(), ""},
		{"empty token", "", docURL, docParams(), docSignature},
		{"garbage", docToken, docURL, docParams(), "not-a-signature"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if twilio.ValidateSignature(tc.token, tc.url, tc.params, tc.signature) {
				t.Error("an invalid signature was accepted")
			}
		})
	}
}

func TestValidateSignatureToleratesDefaultPorts(t *testing.T) {
	tests := []struct{ name, signed, called string }{
		{"https signed without port, called with", "https://example.com/hook", "https://example.com:443/hook"},
		{"https signed with port, called without", "https://example.com:443/hook", "https://example.com/hook"},
		{"http", "http://example.com/hook", "http://example.com:80/hook"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sig := twilio.Signature(docToken, tc.signed, nil)
			if !twilio.ValidateSignature(docToken, tc.called, nil, sig) {
				t.Error("default port variant rejected")
			}
		})
	}

	sig := twilio.Signature(docToken, "https://example.com:8443/hook", nil)
	if twilio.ValidateSignature(docToken, "https://example.com/hook", nil, sig) {
		t.Error("a non-default port must not be ignored")
	}
}

func TestSignatureSortsRepeatedValues(t *testing.T) {
	a := twilio.Signature(docToken, "https://x/y", url.Values{"k": {"b", "a"}})
	b := twilio.Signature(docToken, "https://x/y", url.Values{"k": {"a", "b"}})
	if a != b {
		t.Error("value order must not change the signature")
	}
}

func TestValidateRequest(t *testing.T) {
	form := docParams()
	newRequest := func(sig string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/myapp.php?foo=1&bar=2", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if sig != "" {
			r.Header.Set(twilio.SignatureHeader, sig)
		}

		return r
	}

	r := newRequest(docSignature)
	if err := twilio.ValidateRequest(docToken, docURL, r); err != nil {
		t.Errorf("valid request rejected: %v", err)
	}
	if r.PostForm.Get("Digits") != "1234" {
		t.Error("the form must stay readable after validation")
	}

	for name, sig := range map[string]string{"missing": "", "wrong": "AAAA"} {
		if err := twilio.ValidateRequest(docToken, docURL, newRequest(sig)); !errors.Is(err, twilio.ErrInvalidSignature) {
			t.Errorf("%s signature: error = %v", name, err)
		}
	}

	get := httptest.NewRequest(http.MethodGet, "/hook", nil)
	get.Header.Set(twilio.SignatureHeader, twilio.Signature(docToken, "https://example.com/hook", nil))
	if err := twilio.ValidateRequest(docToken, "https://example.com/hook", get); err != nil {
		t.Errorf("GET request rejected: %v", err)
	}
}
