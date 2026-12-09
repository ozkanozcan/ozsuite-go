package webpush_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/webpush"
)

// browser plays a user agent: it owns the receiver key pair and the auth
// secret of a subscription and decrypts what the push service received.
type browser struct {
	private *ecdh.PrivateKey
	auth    []byte
}

func newBrowser(t testing.TB) *browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	return &browser{private: key, auth: auth}
}

func (b *browser) subscription(endpoint string) webpush.Subscription {
	return webpush.Subscription{
		Endpoint: endpoint,
		P256DH:   base64.RawURLEncoding.EncodeToString(b.private.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(b.auth),
	}
}

// decrypt opens an aes128gcm body (RFC 8291) and returns the plaintext with
// its padding and the unpadded payload.
func (b *browser) decrypt(body []byte) (padded, payload []byte, err error) {
	if len(body) < 21 {
		return nil, nil, errors.New("body too short")
	}
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	idlen := int(body[20])
	if rs != 4096 || len(body) < 21+idlen {
		return nil, nil, errors.New("bad header")
	}
	keyID := body[21 : 21+idlen]
	ciphertext := body[21+idlen:]

	sender, err := ecdh.P256().NewPublicKey(keyID)
	if err != nil {
		return nil, nil, err
	}
	secret, err := b.private.ECDH(sender)
	if err != nil {
		return nil, nil, err
	}
	info := append(append([]byte("WebPush: info\x00"), b.private.PublicKey().Bytes()...), keyID...)
	ikm, _ := hkdf.Key(sha256.New, secret, b.auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	padded, err = gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, nil, err
	}

	// The last record ends with 0x02 followed by zero or more zero bytes.
	end := bytes.LastIndexFunc(padded, func(r rune) bool { return r != 0 })
	if end < 0 || padded[end] != 0x02 {
		return nil, nil, errors.New("no record delimiter")
	}

	return padded, padded[:end], nil
}

type received struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// pushService is an httptest server that records each request and answers
// with the status reply returns for its path.
type pushService struct {
	*httptest.Server
	mu       sync.Mutex
	requests []received
}

func newPushService(t testing.TB, reply func(path string) (int, string)) *pushService {
	t.Helper()
	if reply == nil {
		reply = func(string) (int, string) { return http.StatusCreated, "" }
	}

	s := &pushService{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.requests = append(s.requests, received{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		s.mu.Unlock()

		status, answer := reply(r.URL.Path)
		if status == http.StatusCreated {
			w.Header().Set("Location", "/messages/1")
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "30")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(s.Close)

	return s
}

func (s *pushService) received() []received {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]received(nil), s.requests...)
}

func newKeys(t testing.TB) *webpush.VAPIDKeys {
	t.Helper()
	keys, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	return keys
}

func newClient(t testing.TB, cfg webpush.Config, opts ...webpush.Option) *webpush.Client {
	t.Helper()
	if cfg.Subject == "" {
		cfg.Subject = "mailto:admin@example.com"
	}
	if cfg.Keys == nil && cfg.PublicKey == "" && cfg.PEMFile == "" {
		cfg.Keys = newKeys(t)
	}
	client, err := webpush.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return client
}

func b64(t testing.TB, s string) []byte {
	t.Helper()
	out, err := webpush.DecodeBase64(s)
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}

	return out
}
