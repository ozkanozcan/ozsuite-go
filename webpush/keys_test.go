package webpush_test

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/webpush"
)

func TestGeneratedKeysLoadBack(t *testing.T) {
	keys := newKeys(t)

	if len(b64(t, keys.PublicKey())) != 65 || len(b64(t, keys.PrivateKey())) != 32 {
		t.Fatalf("key sizes: public %q private (len %d)", keys.PublicKey(), len(keys.PrivateKey()))
	}
	if strings.ContainsAny(keys.PublicKey()+keys.PrivateKey(), "+/=") {
		t.Error("keys must be unpadded base64url")
	}

	loaded, err := webpush.LoadVAPIDKeys(keys.PublicKey(), keys.PrivateKey())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PublicKey() != keys.PublicKey() || loaded.PrivateKey() != keys.PrivateKey() {
		t.Error("loaded keys differ")
	}
	if strings.Contains(fmt.Sprint(keys), keys.PrivateKey()) || strings.Contains(fmt.Sprintf("%#v", keys), keys.PrivateKey()) {
		t.Error("the private key leaks through fmt")
	}
}

func TestLoadVAPIDKeysAcceptsEveryBase64Form(t *testing.T) {
	keys := newKeys(t)
	public, private := b64(t, keys.PublicKey()), b64(t, keys.PrivateKey())

	for name, enc := range map[string]*base64.Encoding{
		"raw url": base64.RawURLEncoding, "padded url": base64.URLEncoding,
		"standard": base64.StdEncoding, "raw standard": base64.RawStdEncoding,
	} {
		if _, err := webpush.LoadVAPIDKeys(enc.EncodeToString(public), enc.EncodeToString(private)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadVAPIDKeysRejectsBadKeys(t *testing.T) {
	keys, other := newKeys(t), newKeys(t)
	for name, tc := range map[string]struct {
		public, private string
		want            error
	}{
		"missing":       {"", keys.PrivateKey(), webpush.ErrMissingVAPIDKeys},
		"short public":  {keys.PublicKey()[:20], keys.PrivateKey(), webpush.ErrInvalidVAPIDKeys},
		"short private": {keys.PublicKey(), keys.PrivateKey()[:20], webpush.ErrInvalidVAPIDKeys},
		"not base64":    {"!!!", keys.PrivateKey(), webpush.ErrInvalidVAPIDKeys},
		"mismatch":      {other.PublicKey(), keys.PrivateKey(), webpush.ErrInvalidVAPIDKeys},
		"zero scalar":   {keys.PublicKey(), base64.RawURLEncoding.EncodeToString(make([]byte, 32)), webpush.ErrInvalidVAPIDKeys},
	} {
		if _, err := webpush.LoadVAPIDKeys(tc.public, tc.private); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", name, err, tc.want)
		}
	}
}

func TestPEMKeysLoad(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sec1, _ := x509.MarshalECPrivateKey(ec)
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(ec)
	params := pem.EncodeToMemory(&pem.Block{Type: "EC PARAMETERS", Bytes: []byte{0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07}})

	converted, err := ec.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	want := base64.RawURLEncoding.EncodeToString(converted.PublicKey().Bytes())

	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"sec1":             pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1}),
		"pkcs8":            pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}),
		"openssl ecparams": append(params, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1})...),
	} {
		path := filepath.Join(dir, name+".pem")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		keys, err := webpush.LoadVAPIDKeysFile(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if keys.PublicKey() != want {
			t.Errorf("%s: public key %s, want %s", name, keys.PublicKey(), want)
		}
		// The client accepts the PEM file as configuration too.
		if _, err := webpush.New(webpush.Config{Subject: "https://example.com", PEMFile: path}); err != nil {
			t.Errorf("%s: New: %v", name, err)
		}
	}

	rsaLike := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")})
	if _, err := webpush.ParseVAPIDKeysPEM(rsaLike); !errors.Is(err, webpush.ErrInvalidVAPIDKeys) {
		t.Errorf("no key block: %v", err)
	}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(p384)
	if _, err := webpush.ParseVAPIDKeysPEM(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})); !errors.Is(err, webpush.ErrInvalidVAPIDKeys) {
		t.Errorf("P-384: %v", err)
	}
	if _, err := webpush.LoadVAPIDKeysFile(filepath.Join(dir, "missing.pem")); !errors.Is(err, webpush.ErrInvalidVAPIDKeys) {
		t.Errorf("missing file: %v", err)
	}
}

type jwtParts struct {
	header map[string]any
	claims map[string]any
}

// verifyJWT checks an ES256 token with the public key and returns its parts.
func verifyJWT(t *testing.T, token string, publicKey []byte) jwtParts {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q has %d parts", token, len(parts))
	}

	var out jwtParts
	for i, target := range []*map[string]any{&out.header, &out.claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil {
			t.Fatalf("part %d is not unpadded base64url: %v", i, err)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			t.Fatal(err)
		}
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != 64 {
		t.Fatalf("the signature must be 64 bytes r||s, got %d (%v)", len(signature), err)
	}
	if _, err := ecdh.P256().NewPublicKey(publicKey); err != nil {
		t.Fatal(err)
	}
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(publicKey[1:33]), Y: new(big.Int).SetBytes(publicKey[33:])}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Fatal("the JWT signature does not verify with the VAPID public key")
	}

	return out
}

func TestVAPIDToken(t *testing.T) {
	keys := newKeys(t)
	expires := time.Unix(1_900_000_000, 0)

	header, err := keys.AuthorizationHeader("https://push.example.net", "mailto:admin@example.com", expires)
	if err != nil {
		t.Fatal(err)
	}
	token, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	if !strings.HasPrefix(header, "vapid t=") || !ok || key != keys.PublicKey() {
		t.Fatalf("header = %q", header)
	}

	parts := verifyJWT(t, token, keys.PublicKeyBytes())
	if parts.header["typ"] != "JWT" || parts.header["alg"] != "ES256" {
		t.Errorf("header = %v", parts.header)
	}
	if parts.claims["aud"] != "https://push.example.net" || parts.claims["sub"] != "mailto:admin@example.com" ||
		parts.claims["exp"] != float64(1_900_000_000) {
		t.Errorf("claims = %v", parts.claims)
	}
}

func TestSubjectAndAudience(t *testing.T) {
	for subject, ok := range map[string]bool{
		"mailto:admin@example.com": true, "https://example.com": true, "http://localhost": true,
		"": false, "example.com": false, "mailto:nobody": false, "ftp://example.com": false,
	} {
		if err := webpush.ValidateSubject(subject); (err == nil) != ok {
			t.Errorf("ValidateSubject(%q) = %v", subject, err)
		}
	}

	for endpoint, want := range map[string]string{
		"https://fcm.googleapis.com/fcm/send/abc":            "https://fcm.googleapis.com",
		"https://updates.push.services.mozilla.com/wpush/v2": "https://updates.push.services.mozilla.com",
		"http://127.0.0.1:8080/push/1":                       "http://127.0.0.1:8080",
	} {
		if got, err := webpush.Audience(endpoint); err != nil || got != want {
			t.Errorf("Audience(%q) = %q, %v", endpoint, got, err)
		}
	}
	if _, err := webpush.Audience("/relative"); !errors.Is(err, webpush.ErrInvalidSubscription) {
		t.Errorf("relative endpoint: %v", err)
	}
}
