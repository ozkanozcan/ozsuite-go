package qrcode_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/qrcode"
)

func TestSimpleLinks(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{"phone", qrcode.Phone("+905551112233"), "tel:+905551112233"},
		{"sms without message", qrcode.SMS("555", ""), "sms:555"},
		{"sms", qrcode.SMS("555", "hello"), "sms:555&body=hello"},
		{"geo", qrcode.Geo(37.5, -122.25), "geo:37.5,-122.25"},
		{"geo precision", qrcode.Geo(37.822214, -122.481769), "geo:37.822214,-122.481769"},
		{"geo whole numbers", qrcode.Geo(10, -20), "geo:10,-20"},
		{"email bare", qrcode.Email("a@b.co", "", ""), "mailto:a@b.co"},
		{"email subject", qrcode.Email("a@b.co", "Hi there", ""), "mailto:a@b.co?subject=Hi%20there"},
		{"email body only", qrcode.Email("a@b.co", "", "x"), "mailto:a@b.co?body=x"},
		{"email both", qrcode.Email("a@b.co", "Hi there", "1 & 2"), "mailto:a@b.co?subject=Hi%20there&body=1%20%26%202"},
		{"email unicode", qrcode.Email("a@b.co", "caf\u00e9", ""), "mailto:a@b.co?subject=caf%C3%A9"},
		{"bitcoin bare", qrcode.Bitcoin("addr", qrcode.BitcoinRequest{}), "bitcoin:addr"},
		{"bitcoin amount", qrcode.Bitcoin("addr", qrcode.BitcoinRequest{Amount: "0.1"}), "bitcoin:addr?amount=0.1"},
		{"bitcoin all", qrcode.Bitcoin("addr", qrcode.BitcoinRequest{Amount: "0.1", Label: "Shop A", Message: "Order #5"}),
			"bitcoin:addr?amount=0.1&label=Shop%20A&message=Order%20%235"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}

func TestWiFi(t *testing.T) {
	tests := []struct {
		name string
		w    qrcode.WiFi
		want string
	}{
		{"wpa", qrcode.WiFi{SSID: "Office", Password: "s3cret"}, "WIFI:T:WPA;S:Office;P:s3cret;;"},
		{"escapes", qrcode.WiFi{SSID: "My;Net", Password: `p:ss\w0rd`, Hidden: true}, `WIFI:T:WPA;S:My\;Net;P:p\:ss\\w0rd;H:true;;`},
		{"wep", qrcode.WiFi{SSID: "Old", Password: "12345", Encryption: qrcode.WiFiWEP}, "WIFI:T:WEP;S:Old;P:12345;;"},
		{"open ignores the password", qrcode.WiFi{SSID: "Open", Password: "x", Encryption: qrcode.WiFiOpen}, "WIFI:T:nopass;S:Open;;"},
		{"no password", qrcode.WiFi{SSID: "Bare"}, "WIFI:T:WPA;S:Bare;;"},
	}

	for _, tt := range tests {
		if got := tt.w.String(); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	w := qrcode.WiFi{SSID: "Office", Password: "w0rd-secret"}
	if s := fmt.Sprintf("%#v", w); strings.Contains(s, "w0rd") || !strings.Contains(s, "redacted") {
		t.Errorf("%%#v should hide the password: %s", s)
	}
	if fmt.Sprint(w) != w.String() {
		t.Error("Sprint should print the payload")
	}
}

func TestVCard(t *testing.T) {
	card := qrcode.VCard{
		FirstName: "Ada", LastName: "Lovelace", Organization: "A;B", Title: "Countess",
		Phone: "+441", Email: "ada@example.com", URL: "https://example.com", Address: "1 St, London\nUK",
	}.String()

	want := strings.Join([]string{
		"BEGIN:VCARD", "VERSION:3.0", "N:Lovelace;Ada", "FN:Ada Lovelace", `ORG:A\;B`, "TITLE:Countess",
		"TEL:+441", "EMAIL:ada@example.com", "URL:https://example.com", `ADR:;;1 St\, London\nUK`, "END:VCARD",
	}, "\r\n")

	if card != want {
		t.Errorf("vCard:\n%q\nwant:\n%q", card, want)
	}

	minimal := qrcode.VCard{FirstName: "Ada"}.String()
	if minimal != "BEGIN:VCARD\r\nVERSION:3.0\r\nN:;Ada\r\nFN:Ada\r\nEND:VCARD" {
		t.Errorf("minimal vCard: %q", minimal)
	}
}

func TestURL(t *testing.T) {
	for _, ok := range []string{"https://laravel.com/go", " http://localhost:8080/x?y=1 "} {
		got, err := qrcode.URL(ok)
		if err != nil || got != strings.TrimSpace(ok) {
			t.Errorf("URL(%q) = %q, %v", ok, got, err)
		}
	}

	for _, bad := range []string{"", "laravel.com", "ftp://x.org", "javascript:alert(1)", "https://", "//x.org", "http://%zz"} {
		if _, err := qrcode.URL(bad); !errors.Is(err, qrcode.ErrInvalidURL) {
			t.Errorf("URL(%q): got %v, want ErrInvalidURL", bad, err)
		}
	}
}

func TestPayloadsScanBackToTheSameText(t *testing.T) {
	for _, payload := range []string{
		qrcode.WiFi{SSID: "Office", Password: "s3cret"}.String(),
		qrcode.Phone("+905551112233"),
		qrcode.Geo(37.822214, -122.481769),
	} {
		svg, err := qrcode.New().ErrorCorrection(qrcode.Low).SVG(payload)
		if err != nil {
			t.Fatal(err)
		}

		got, err := decodeRows(rowsOfSVG(t, svg, 4))
		if err != nil || got.Text != payload {
			t.Errorf("payload %q decoded as %q (%v)", payload, got.Text, err)
		}
	}
}
