package fcm_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/fcm"
)

const (
	project     = "test-project"
	email       = "fcm@test-project.iam.gserviceaccount.com"
	tokenURI    = "https://oauth2.googleapis.com/token"
	accessToken = "ya29.test-access-token"
)

var (
	keyOnce sync.Once
	key     *rsa.PrivateKey
	keyPEM  string
)

// throwawayKey generates one RSA key for the whole test binary.
func throwawayKey(t testing.TB) (*rsa.PrivateKey, string) {
	t.Helper()
	keyOnce.Do(func() {
		var err error
		if key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			t.Fatalf("generate key: %v", err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatalf("marshal key: %v", err)
		}
		keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	})

	return key, keyPEM
}

// ServiceAccountJSON returns a service account key file for the throwaway key.
func serviceAccountJSON(t testing.TB) string {
	t.Helper()
	_, pemText := throwawayKey(t)
	raw, err := json.Marshal(map[string]string{
		"type": "service_account", "project_id": project, "private_key_id": "key-id-1",
		"private_key": pemText, "client_email": email, "token_uri": tokenURI,
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// fakeGoogle is an httptest server that plays the OAuth2 token endpoint (/token)
// and the FCM API (everything else).
type fakeGoogle struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
	// token answers the token endpoint; fcm answers a send, with the token of the message.
	token func(n int) (int, http.Header, string)
	fcm   func(token string) (int, http.Header, string)
}

func newGoogle(t *testing.T) *fakeGoogle {
	t.Helper()

	g := &fakeGoogle{
		token: func(int) (int, http.Header, string) {
			return 200, nil, `{"access_token":"` + accessToken + `","expires_in":3600,"token_type":"Bearer"}`
		},
		fcm: func(string) (int, http.Header, string) {
			return 200, nil, `{"name":"projects/test-project/messages/0:1"}`
		},
	}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		g.mu.Lock()
		g.requests = append(g.requests, recorded{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: raw})
		tokenCalls := 0
		for _, req := range g.requests {
			if req.Path == "/token" {
				tokenCalls++
			}
		}
		g.mu.Unlock()

		var status int
		var header http.Header
		var body string
		if r.URL.Path == "/token" {
			status, header, body = g.token(tokenCalls - 1)
		} else {
			var sent struct {
				Message struct {
					Token string `json:"token"`
				} `json:"message"`
			}
			_ = json.Unmarshal(raw, &sent)
			status, header, body = g.fcm(sent.Message.Token)
		}

		for k, v := range header {
			w.Header()[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(g.Close)

	return g
}

func (g *fakeGoogle) client(t *testing.T, mutate ...func(*fcm.Config)) *fcm.Client {
	t.Helper()
	cfg := fcm.Config{CredentialsJSON: serviceAccountJSON(t)}
	for _, m := range mutate {
		m(&cfg)
	}
	c, err := fcm.New(cfg, fcm.WithBaseURL(g.URL), fcm.WithTokenURL(g.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func (g *fakeGoogle) on(path string) []recorded {
	g.mu.Lock()
	defer g.mu.Unlock()

	var out []recorded
	for _, r := range g.requests {
		if r.Path == path {
			out = append(out, r)
		}
	}

	return out
}

func sendPath() string { return "/v1/projects/" + project + "/messages:send" }

// decode unmarshals a recorded JSON body.
func decode(t testing.TB, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("body %q is not JSON: %v", raw, err)
	}

	return out
}

// verifyJWT splits a JWT, checks its RS256 signature with the public key and returns header and claims.
func verifyJWT(t testing.TB, jwt string) (map[string]any, map[string]any) {
	t.Helper()
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("a JWT has three parts, got %d", len(parts))
	}
	part := func(i int) []byte {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil {
			t.Fatalf("part %d is not base64url: %v", i, err)
		}

		return raw
	}

	k, _ := throwawayKey(t)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&k.PublicKey, crypto.SHA256, digest[:], part(2)); err != nil {
		t.Fatalf("the RS256 signature does not verify: %v", err)
	}

	return decode(t, part(0)), decode(t, part(1))
}

func formField(t testing.TB, body []byte, name string) string {
	t.Helper()
	form, err := url.ParseQuery(string(body))
	if err != nil {
		t.Fatal(err)
	}

	return form.Get(name)
}

// fcmError builds the documented FCM v1 REST error body.
func fcmError(status int, canonical, code, message string) (int, http.Header, string) {
	body, _ := json.Marshal(map[string]any{"error": map[string]any{
		"code": status, "message": message, "status": canonical,
		"details": []any{map[string]any{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": code}},
	}})

	return status, nil, string(body)
}
