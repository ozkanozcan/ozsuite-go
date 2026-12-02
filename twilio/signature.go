package twilio

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Twilio signs webhooks with HMAC-SHA1.
	"encoding/base64"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// SignatureHeader is the request header that carries the webhook signature.
const SignatureHeader = "X-Twilio-Signature"

// Signature computes the X-Twilio-Signature value Twilio sends for a webhook:
// the base64 HMAC-SHA1, keyed with the auth token, of the full request URL
// followed by every POST parameter name and value, sorted by name. params is
// empty for a GET request.
func Signature(authToken, requestURL string, params url.Values) string {
	var b strings.Builder
	b.WriteString(requestURL)

	names := make([]string, 0, len(params))
	for name := range params {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		values := append([]string(nil), params[name]...)
		sort.Strings(values)
		for _, v := range values {
			b.WriteString(name)
			b.WriteString(v)
		}
	}

	mac := hmac.New(sha1.New, []byte(authToken))
	mac.Write([]byte(b.String()))

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// ValidateSignature reports whether signature is the valid X-Twilio-Signature
// of a webhook. requestURL must be the public URL Twilio called, exactly as
// configured in the Twilio console (scheme, host, path and query). Because
// proxies often add or drop a default port, the URL is also tried with the
// port toggled (:443 for https, :80 for http). The comparison is constant time.
//
// Requests that Twilio signs over a JSON body (the bodySHA256 query parameter)
// are not covered; use Signature with the URL alone and verify the body hash
// yourself.
func ValidateSignature(authToken, requestURL string, params url.Values, signature string) bool {
	if authToken == "" || signature == "" {
		return false
	}

	ok := false
	for _, candidate := range urlVariants(requestURL) {
		if hmac.Equal([]byte(Signature(authToken, candidate, params)), []byte(signature)) {
			ok = true
		}
	}

	return ok
}

// ValidateRequest validates an incoming Twilio webhook request against
// publicURL, the URL Twilio was configured to call. For POST requests it reads
// the form body (calling r.ParseForm), so read r.PostForm afterwards instead of
// the raw body. It returns ErrInvalidSignature when the signature is missing or
// wrong.
func ValidateRequest(authToken, publicURL string, r *http.Request) error {
	var params url.Values
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			return ErrInvalidSignature
		}
		params = r.PostForm
	}
	if !ValidateSignature(authToken, publicURL, params, r.Header.Get(SignatureHeader)) {
		return ErrInvalidSignature
	}

	return nil
}

// urlVariants returns the URL as given plus the same URL with the default port
// added or removed.
func urlVariants(raw string) []string {
	variants := []string{raw}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return variants
	}

	defaultPort := map[string]string{"https": "443", "http": "80"}[u.Scheme]
	if defaultPort == "" {
		return variants
	}

	other := *u
	if port := u.Port(); port == "" {
		other.Host = u.Host + ":" + defaultPort
	} else if port == defaultPort {
		other.Host = strings.TrimSuffix(u.Host, ":"+port)
	} else {
		return variants
	}

	return append(variants, other.String())
}
