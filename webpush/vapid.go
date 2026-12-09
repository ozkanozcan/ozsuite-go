package webpush

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultVAPIDExpiration is how long a VAPID token is valid by default, as
	// in the PHP library.
	DefaultVAPIDExpiration = 12 * time.Hour
	// MaxVAPIDExpiration is the longest validity RFC 8292 allows.
	MaxVAPIDExpiration = 24 * time.Hour
)

// ValidateSubject checks a VAPID subject (the JWT sub claim): an http(s) URL
// with a host, or a mailto: address. Apple's push service rejects tokens with
// a missing or invalid subject.
func ValidateSubject(subject string) error {
	u, err := url.Parse(subject)
	switch {
	case err != nil:
		return ErrInvalidSubject
	case u.Scheme == "mailto" && strings.Contains(u.Opaque, "@"):
		return nil
	case (u.Scheme == "https" || u.Scheme == "http") && u.Host != "":
		return nil
	}

	return ErrInvalidSubject
}

// Audience returns the origin of an endpoint (scheme, host and port), the
// aud claim of the VAPID token sent to it.
func Audience(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("%w: the endpoint must be an absolute http(s) URL", ErrInvalidSubscription)
	}

	return u.Scheme + "://" + u.Host, nil
}

// Token returns a signed VAPID JWT (ES256) for the audience, which is the
// origin of a push endpoint (see [Audience]). The signature is the raw r||s
// form JWS requires, not ASN.1.
func (k *VAPIDKeys) Token(audience, subject string, expires time.Time) (string, error) {
	header, err := json.Marshal(struct {
		Typ string `json:"typ"`
		Alg string `json:"alg"`
	}{"JWT", "ES256"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{audience, expires.Unix(), subject})
	if err != nil {
		return "", err
	}

	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])

	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// AuthorizationHeader returns the value of the Authorization header for the
// aes128gcm content coding: "vapid t=<jwt>, k=<public key>" (RFC 8292 section 3).
func (k *VAPIDKeys) AuthorizationHeader(audience, subject string, expires time.Time) (string, error) {
	token, err := k.Token(audience, subject, expires)
	if err != nil {
		return "", err
	}

	return "vapid t=" + token + ", k=" + k.PublicKey(), nil
}
