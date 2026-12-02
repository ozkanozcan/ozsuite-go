package qrcode

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// The functions and types below build the strings that phones turn into an
// action when a code is scanned. They are the counterparts of the PHP
// package's email(), phoneNumber(), SMS(), geo(), wiFi() and BTC() helpers,
// plus a vCard. Pass the result to any render method:
//
//	svg, err := qrcode.New().SVG(qrcode.Geo(37.822214, -122.481769))

// URL checks that raw is an absolute http or https URL and returns it
// trimmed. Failures match ErrInvalidURL.
func URL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)

	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: %q", ErrInvalidURL, raw)
	}

	return raw, nil
}

// Email returns a mailto: link. An empty subject or body is left out; they
// are percent-encoded.
func Email(to, subject, body string) string {
	return "mailto:" + to + query(
		"subject", subject,
		"body", body,
	)
}

// Phone returns a tel: link.
func Phone(number string) string { return "tel:" + number }

// SMS returns an sms: link in the PHP package's sms:<number>&body=<message>
// form. An empty message is left out. The message is not encoded, like in
// the PHP package.
func SMS(number, message string) string {
	if message == "" {
		return "sms:" + number
	}

	return "sms:" + number + "&body=" + message
}

// Geo returns a geo: location. The coordinates are not range-checked.
func Geo(latitude, longitude float64) string {
	return "geo:" + strconv.FormatFloat(latitude, 'f', -1, 64) + "," + strconv.FormatFloat(longitude, 'f', -1, 64)
}

// BitcoinRequest holds the optional parts of a Bitcoin payment request.
type BitcoinRequest struct {
	// Amount in BTC, passed through as written, for example "0.01".
	Amount string
	// Label names the payee.
	Label string
	// Message describes the payment.
	Message string
}

// Bitcoin returns a bitcoin: payment request (BTC() in the PHP package).
// Empty fields of request are left out.
func Bitcoin(address string, request BitcoinRequest) string {
	return "bitcoin:" + address + query(
		"amount", request.Amount,
		"label", request.Label,
		"message", request.Message,
	)
}

// WiFiEncryption is the security type of a Wi-Fi network.
type WiFiEncryption int

// Wi-Fi security types.
const (
	// WiFiWPA is WPA or WPA2. It is the zero value.
	WiFiWPA WiFiEncryption = iota
	// WiFiWEP is WEP.
	WiFiWEP
	// WiFiOpen is an open network without a password.
	WiFiOpen
)

// WiFi describes a network. Its String method returns the
// WIFI:T:WPA;S:ssid;P:password;H:true;; string.
type WiFi struct {
	// SSID is the network name.
	SSID string
	// Password is ignored for an open network.
	Password string
	// Encryption is the security type, WPA by default.
	Encryption WiFiEncryption
	// Hidden marks a network that does not broadcast its name.
	Hidden bool
}

// String returns the Wi-Fi payload.
func (w WiFi) String() string {
	var s strings.Builder

	s.WriteString("WIFI:")

	switch w.Encryption {
	case WiFiWEP:
		s.WriteString("T:WEP;")
	case WiFiOpen:
		s.WriteString("T:nopass;")
	default:
		s.WriteString("T:WPA;")
	}

	s.WriteString("S:" + escapeWiFi(w.SSID) + ";")

	if w.Password != "" && w.Encryption != WiFiOpen {
		s.WriteString("P:" + escapeWiFi(w.Password) + ";")
	}

	if w.Hidden {
		s.WriteString("H:true;")
	}

	s.WriteString(";")

	return s.String()
}

// GoString hides the password from %#v output.
func (w WiFi) GoString() string {
	password := ""
	if w.Password != "" {
		password = "<redacted>"
	}

	return fmt.Sprintf("qrcode.WiFi{SSID:%q, Password:%q, Encryption:%d, Hidden:%t}", w.SSID, password, w.Encryption, w.Hidden)
}

// VCard is a contact card. Its String method returns vCard 3.0 text with CRLF
// line ends.
type VCard struct {
	// FirstName and LastName form the N and FN lines.
	FirstName, LastName string
	// Organization, Title, Phone, Email, URL and Address are left out when
	// empty. Address is a one-line postal address.
	Organization, Title, Phone, Email, URL, Address string
}

// String returns the vCard text.
func (v VCard) String() string {
	var s strings.Builder

	line := func(format string, args ...any) { fmt.Fprintf(&s, format+"\r\n", args...) }

	line("BEGIN:VCARD")
	line("VERSION:3.0")
	line("N:%s;%s", escapeVCard(v.LastName), escapeVCard(v.FirstName))
	line("FN:%s", escapeVCard(strings.TrimSpace(v.FirstName+" "+v.LastName)))

	for _, f := range []struct{ key, value string }{
		{"ORG", v.Organization},
		{"TITLE", v.Title},
		{"TEL", v.Phone},
		{"EMAIL", v.Email},
		{"URL", v.URL},
	} {
		if f.value != "" {
			line("%s:%s", f.key, escapeVCard(f.value))
		}
	}

	if v.Address != "" {
		line("ADR:;;%s", escapeVCard(v.Address))
	}

	s.WriteString("END:VCARD")

	return s.String()
}

// query joins key/value pairs into "?k=v&k=v", skipping empty values.
func query(pairs ...string) string {
	var parts []string

	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			parts = append(parts, pairs[i]+"="+percentEncode(pairs[i+1]))
		}
	}

	if len(parts) == 0 {
		return ""
	}

	return "?" + strings.Join(parts, "&")
}

// percentEncode escapes everything except the RFC 3986 unreserved characters.
func percentEncode(value string) string {
	const hex = "0123456789ABCDEF"

	var s strings.Builder

	for i := 0; i < len(value); i++ {
		c := value[i]

		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			s.WriteByte(c)
		default:
			s.WriteByte('%')
			s.WriteByte(hex[c>>4])
			s.WriteByte(hex[c&15])
		}
	}

	return s.String()
}

func escapeWiFi(value string) string {
	var s strings.Builder

	for _, r := range value {
		if strings.ContainsRune(`\;,:"`, r) {
			s.WriteByte('\\')
		}

		s.WriteRune(r)
	}

	return s.String()
}

func escapeVCard(value string) string {
	var s strings.Builder

	for _, r := range value {
		switch r {
		case '\\', ';', ',':
			s.WriteByte('\\')
			s.WriteRune(r)
		case '\n':
			s.WriteString(`\n`)
		case '\r':
		default:
			s.WriteRune(r)
		}
	}

	return s.String()
}
