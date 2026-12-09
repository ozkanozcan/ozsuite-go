package webpush

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ContentEncoding is the content coding a subscription asks for
// (PushManager.supportedContentEncodings in the browser).
type ContentEncoding string

const (
	// AES128GCM is the aes128gcm coding of RFC 8188 and RFC 8291, used by every
	// current browser. It is the default.
	AES128GCM ContentEncoding = "aes128gcm"
	// AESGCM is the legacy aesgcm coding of early drafts. It is recognized and
	// accepted, but not implemented as a coding: such subscriptions are sent to
	// with aes128gcm, which the sender may choose and every current browser
	// decrypts. Older PHP stacks stored it for browsers that use aes128gcm today.
	AESGCM ContentEncoding = "aesgcm"
)

// Subscription is a browser's push subscription: the endpoint of its push
// service and the keys to encrypt messages for it (PushSubscription in the
// browser, getKey('p256dh') and getKey('auth')).
type Subscription struct {
	// Endpoint is the push service URL. It is a capability: keep it private.
	Endpoint string `json:"endpoint"`
	// P256DH is the browser's P-256 public key (65 bytes, base64url).
	P256DH string `json:"p256dh"`
	// Auth is the browser's authentication secret (16 bytes, base64url).
	Auth string `json:"auth"`
	// ContentEncoding is the coding the browser asked for. Empty means aes128gcm.
	ContentEncoding ContentEncoding `json:"contentEncoding,omitempty"`
}

// ParseSubscription reads the JSON of PushSubscription.toJSON() in the
// browser: {"endpoint": "...", "keys": {"p256dh": "...", "auth": "..."}}. A
// "contentEncoding" member, which some frontends add, is read too. The result
// is validated.
func ParseSubscription(data []byte) (Subscription, error) {
	var raw struct {
		Endpoint        string          `json:"endpoint"`
		ContentEncoding ContentEncoding `json:"contentEncoding"`
		Keys            struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Subscription{}, fmt.Errorf("%w: %w", ErrInvalidSubscription, err)
	}

	sub := Subscription{Endpoint: raw.Endpoint, P256DH: raw.Keys.P256DH, Auth: raw.Keys.Auth, ContentEncoding: raw.ContentEncoding}

	return sub, sub.Validate()
}

// Encoding returns the content coding, aes128gcm when none is set.
func (s Subscription) Encoding() ContentEncoding {
	if s.ContentEncoding == "" {
		return AES128GCM
	}

	return ContentEncoding(strings.ToLower(string(s.ContentEncoding)))
}

// Validate checks the endpoint, the keys and the content coding. A subscription
// without keys can only receive messages without a payload. aes128gcm, aesgcm
// and an empty coding are accepted; any other coding wraps
// ErrUnsupportedEncoding, a bad endpoint or key ErrInvalidSubscription.
func (s Subscription) Validate() error {
	if _, err := Audience(s.Endpoint); err != nil {
		return err
	}
	if _, _, err := s.keys(); err != nil {
		return err
	}
	switch s.Encoding() {
	case AES128GCM, AESGCM:
		return nil
	}

	return fmt.Errorf("%w: %q", ErrUnsupportedEncoding, s.ContentEncoding)
}

// keys decodes the browser keys. Both are empty for a keyless subscription.
func (s Subscription) keys() (public, auth []byte, err error) {
	if s.P256DH == "" && s.Auth == "" {
		return nil, nil, nil
	}

	public, err = DecodeBase64(s.P256DH)
	if err != nil || len(public) != publicKeyLength || public[0] != 0x04 {
		return nil, nil, fmt.Errorf("%w: p256dh must be a 65-byte uncompressed P-256 key", ErrInvalidSubscription)
	}
	auth, err = DecodeBase64(s.Auth)
	if err != nil || len(auth) != 16 {
		return nil, nil, fmt.Errorf("%w: auth must be a 16-byte secret", ErrInvalidSubscription)
	}

	return public, auth, nil
}
