package webpush

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
)

const (
	publicKeyLength  = 65
	privateKeyLength = 32
)

// VAPIDKeys is an application server key pair on the P-256 curve (RFC 8292).
// Create one with [GenerateVAPIDKeys], [LoadVAPIDKeys], [ParseVAPIDKeysPEM] or
// [LoadVAPIDKeysFile]. It is immutable and safe for concurrent use.
type VAPIDKeys struct {
	private *ecdsa.PrivateKey
	public  []byte // uncompressed point, 65 bytes
	scalar  []byte // private scalar, 32 bytes
}

// GenerateVAPIDKeys returns a new random key pair, like `webpush:vapid` in the
// PHP package and `web-push generate-vapid-keys` in npm.
func GenerateVAPIDKeys() (*VAPIDKeys, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	return fromECDH(key)
}

// LoadVAPIDKeys reads a key pair in the format the PHP package, the npm
// web-push tool and most guides print: the public key is the 65-byte
// uncompressed point and the private key the 32-byte scalar, both base64url.
// Padded, unpadded and standard base64 are all accepted. The public key must
// belong to the private key.
func LoadVAPIDKeys(publicKey, privateKey string) (*VAPIDKeys, error) {
	if strings.TrimSpace(publicKey) == "" || strings.TrimSpace(privateKey) == "" {
		return nil, ErrMissingVAPIDKeys
	}

	public, err := DecodeBase64(publicKey)
	if err != nil || len(public) != publicKeyLength {
		return nil, fmt.Errorf("%w: the public key must be 65 bytes of base64url", ErrInvalidVAPIDKeys)
	}
	scalar, err := DecodeBase64(privateKey)
	if err != nil || len(scalar) != privateKeyLength {
		return nil, fmt.Errorf("%w: the private key must be 32 bytes of base64url", ErrInvalidVAPIDKeys)
	}

	key, err := ecdh.P256().NewPrivateKey(scalar)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidVAPIDKeys, err)
	}
	keys, err := fromECDH(key)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(keys.public, public) {
		return nil, fmt.Errorf("%w: the public key does not belong to the private key", ErrInvalidVAPIDKeys)
	}

	return keys, nil
}

// ParseVAPIDKeysPEM reads a P-256 private key in PEM form, either SEC1
// ("EC PRIVATE KEY", as `openssl ecparam -genkey` writes) or PKCS#8
// ("PRIVATE KEY"). Other PEM blocks, such as EC PARAMETERS, are skipped.
func ParseVAPIDKeysPEM(data []byte) (*VAPIDKeys, error) {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("%w: no EC PRIVATE KEY or PRIVATE KEY block in the PEM data", ErrInvalidVAPIDKeys)
		}

		var key any
		var err error
		switch block.Type {
		case "EC PRIVATE KEY":
			key, err = x509.ParseECPrivateKey(block.Bytes)
		case "PRIVATE KEY":
			key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidVAPIDKeys, err)
		}

		ec, ok := key.(*ecdsa.PrivateKey)
		if !ok || ec.Curve != elliptic.P256() {
			return nil, fmt.Errorf("%w: the PEM key is not a P-256 EC key", ErrInvalidVAPIDKeys)
		}
		converted, err := ec.ECDH()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidVAPIDKeys, err)
		}

		return fromECDH(converted)
	}
}

// LoadVAPIDKeysFile reads a PEM file (see [ParseVAPIDKeysPEM]), the
// VAPID_PEM_FILE of the PHP package.
func LoadVAPIDKeysFile(path string) (*VAPIDKeys, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidVAPIDKeys, err)
	}

	return ParseVAPIDKeysPEM(data)
}

// PublicKey returns the public key as unpadded base64url: the value for
// VAPID_PUBLIC_KEY and for applicationServerKey in the browser's
// pushManager.subscribe call.
func (k *VAPIDKeys) PublicKey() string { return base64.RawURLEncoding.EncodeToString(k.public) }

// PrivateKey returns the private scalar as unpadded base64url, the value for
// VAPID_PRIVATE_KEY. Keep it secret.
func (k *VAPIDKeys) PrivateKey() string { return base64.RawURLEncoding.EncodeToString(k.scalar) }

// PublicKeyBytes returns a copy of the 65-byte uncompressed public key.
func (k *VAPIDKeys) PublicKeyBytes() []byte { return bytes.Clone(k.public) }

// String keeps the private key out of logs.
func (k *VAPIDKeys) String() string {
	return "VAPIDKeys{public: " + k.PublicKey() + ", private: <redacted>}"
}

// GoString keeps the private key out of %#v output.
func (k *VAPIDKeys) GoString() string { return k.String() }

func fromECDH(key *ecdh.PrivateKey) (*VAPIDKeys, error) {
	public := key.PublicKey().Bytes()
	scalar := key.Bytes()
	if len(public) != publicKeyLength || len(scalar) != privateKeyLength {
		return nil, errors.New("webpush: unexpected P-256 key size")
	}

	// crypto/ecdsa in Go 1.24 has no raw key constructor, so build the key from
	// the coordinates of the uncompressed point (0x04 || X || Y).
	private := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(public[1:33]),
			Y:     new(big.Int).SetBytes(public[33:]),
		},
		D: new(big.Int).SetBytes(scalar),
	}

	return &VAPIDKeys{private: private, public: public, scalar: scalar}, nil
}

// DecodeBase64 decodes base64url or standard base64, with or without padding,
// as browsers and key tools produce them. Whitespace is ignored.
func DecodeBase64(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		case '+':
			return '-'
		case '/':
			return '_'
		}

		return r
	}, s)

	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
