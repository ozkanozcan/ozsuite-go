package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

const (
	// MaxPayloadLength is the largest payload, in bytes, that fits one
	// aes128gcm record of 4096 bytes (RFC 8291 section 4).
	MaxPayloadLength = 4078
	// CompatPaddingLength is what automatic padding pads payloads to by default:
	// the length the PHP library considers safe for every push service.
	CompatPaddingLength = 2820

	recordSize = 4096
)

// Padding says how payloads are padded before encryption, which hides their
// length from the push service (WEBPUSH_AUTOMATIC_PADDING in the PHP package).
// The zero value pads to [CompatPaddingLength].
type Padding int

const (
	// PadCompat pads to CompatPaddingLength bytes, like automatic_padding = true.
	PadCompat Padding = 0
	// NoPadding only adds the record delimiter, like automatic_padding = false.
	// Firefox for Android with v1 endpoints needs it.
	NoPadding Padding = -1
)

// PadTo pads payloads to n bytes, like automatic_padding = n. Payloads longer
// than n are not padded. n must be between 1 and MaxPayloadLength.
func PadTo(n int) Padding { return Padding(n) }

// ParsePadding reads "true", "false" or a byte count, the values of
// WEBPUSH_AUTOMATIC_PADDING. An empty string means true.
func ParsePadding(s string) (Padding, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "true", "on", "yes", "1":
		return PadCompat, nil
	case "false", "off", "no", "0":
		return NoPadding, nil
	}

	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > MaxPayloadLength {
		return 0, fmt.Errorf("%w: automatic padding must be true, false or a byte count up to %d, got %q", ErrInvalidConfig, MaxPayloadLength, s)
	}

	return PadTo(n), nil
}

// Length returns the length payloads are padded to; 0 means no padding.
func (p Padding) Length() int {
	switch {
	case p == PadCompat:
		return CompatPaddingLength
	case p < 0:
		return 0
	}

	return int(p)
}

func (p Padding) validate() error {
	if p > MaxPayloadLength {
		return fmt.Errorf("%w: automatic padding must not exceed %d bytes", ErrInvalidConfig, MaxPayloadLength)
	}
	if p < NoPadding {
		return fmt.Errorf("%w: invalid padding %d", ErrInvalidConfig, p)
	}

	return nil
}

// entropy returns the ephemeral key and the salt of one message. Tests replace
// it to reproduce the RFC 8291 example.
type entropy func() (*ecdh.PrivateKey, []byte, error)

func randomEntropy() (*ecdh.PrivateKey, []byte, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, err
	}

	return key, salt, nil
}

// pad appends the record delimiter (0x02) and zeros up to padTo bytes, the
// way the PHP library pads aes128gcm payloads.
func pad(payload []byte, padTo int) []byte {
	size := max(len(payload)+1, padTo)
	out := make([]byte, size)
	copy(out, payload)
	out[len(payload)] = 0x02

	return out
}

// encrypt builds an aes128gcm body for one subscriber (RFC 8291 and RFC 8188):
// a single record whose header carries the salt, the record size and the
// ephemeral public key.
func encrypt(payload, uaPublic, authSecret []byte, padTo int, ephemeral *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(payload) > MaxPayloadLength {
		return nil, ErrPayloadTooLarge
	}

	receiver, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSubscription, err)
	}
	secret, err := ephemeral.ECDH(receiver)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSubscription, err)
	}
	asPublic := ephemeral.PublicKey().Bytes()

	// IKM = HKDF(salt=auth_secret, ikm=ecdh_secret, info="WebPush: info" || 0x00 || ua_public || as_public, L=32)
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPublic...), asPublic...)
	ikm, err := hkdf.Key(sha256.New, secret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext := pad(payload, padTo)
	if len(plaintext)+gcm.Overhead() > recordSize {
		return nil, ErrPayloadTooLarge
	}

	// Header: salt (16) || rs (uint32) || idlen (1) || keyid (as_public).
	body := make([]byte, 0, 16+4+1+len(asPublic)+len(plaintext)+gcm.Overhead())
	body = append(body, salt...)
	body = binary.BigEndian.AppendUint32(body, recordSize)
	body = append(body, byte(len(asPublic)))
	body = append(body, asPublic...)

	return gcm.Seal(body, nonce, plaintext, nil), nil
}
