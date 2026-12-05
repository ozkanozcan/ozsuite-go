package fcm

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Scope is the OAuth2 scope FCM requires.
const Scope = "https://www.googleapis.com/auth/firebase.messaging"

// DefaultTokenURL is the token endpoint used when the service account key names none.
const DefaultTokenURL = "https://oauth2.googleapis.com/token"

const (
	// expiryMargin is how long before Google's expiry a token is renewed.
	expiryMargin = 60 * time.Second
	// assertionLifetime is how long each signed assertion is valid. Google allows at most one hour.
	assertionLifetime = time.Hour
)

// ServiceAccount holds the fields of a Google service account key that FCM needs.
type ServiceAccount struct {
	// ProjectID is the Firebase project the key belongs to.
	ProjectID string `json:"project_id"`
	// ClientEmail is the service account email, the JWT issuer.
	ClientEmail string `json:"client_email"`
	// PrivateKey is the PEM encoded RSA private key. Redacted from fmt output.
	PrivateKey string `json:"private_key"`
	// PrivateKeyID is sent as the JWT kid.
	PrivateKeyID string `json:"private_key_id"`
	// TokenURI is the token endpoint named in the key file.
	TokenURI string `json:"token_uri"`
	// Type is "service_account" in a key file.
	Type string `json:"type"`
}

// String redacts the private key.
func (a ServiceAccount) String() string {
	return fmt.Sprintf("fcm.ServiceAccount{ProjectID:%q ClientEmail:%q PrivateKey:<redacted>}", a.ProjectID, a.ClientEmail)
}

// GoString makes %#v redact the private key too.
func (a ServiceAccount) GoString() string { return a.String() }

// ParseServiceAccount parses a service account key. The error wraps ErrInvalidCredentials.
func ParseServiceAccount(data []byte) (ServiceAccount, error) {
	var account ServiceAccount
	if err := json.Unmarshal(data, &account); err != nil {
		return ServiceAccount{}, fmt.Errorf("%w: not JSON", ErrInvalidCredentials)
	}
	if account.Type != "" && account.Type != "service_account" {
		return ServiceAccount{}, fmt.Errorf("%w: the key is not of type service_account", ErrInvalidCredentials)
	}
	if account.ClientEmail == "" || account.PrivateKey == "" {
		return ServiceAccount{}, fmt.Errorf("%w: client_email and private_key are required", ErrInvalidCredentials)
	}

	return account, nil
}

// loadServiceAccount reads the key named by the config.
func loadServiceAccount(cfg Config) (ServiceAccount, error) {
	if cfg.CredentialsJSON != "" {
		return ParseServiceAccount([]byte(cfg.CredentialsJSON))
	}

	data, err := os.ReadFile(cfg.CredentialsFile)
	if err != nil {
		return ServiceAccount{}, fmt.Errorf("%w: cannot read %s: %w", ErrInvalidCredentials, cfg.CredentialsFile, errors.Unwrap(err))
	}

	return ParseServiceAccount(data)
}

// parsePrivateKey decodes a PEM RSA key in PKCS#8 or PKCS#1 form.
func parsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, fmt.Errorf("%w: the private key is not valid PEM", ErrInvalidCredentials)
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("%w: the private key is not an RSA key", ErrInvalidCredentials)
		}

		return rsaKey, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}

	return nil, fmt.Errorf("%w: unusable RSA private key", ErrInvalidCredentials)
}

// signAssertion builds the RS256 JWT of the OAuth2 JWT bearer grant.
func signAssertion(account ServiceAccount, key *rsa.PrivateKey, audience string, issuedAt time.Time) (string, error) {
	header := map[string]string{"alg": "RS256", "typ": "JWT"}
	if account.PrivateKeyID != "" {
		header["kid"] = account.PrivateKeyID
	}
	claims := map[string]any{
		"iss":   account.ClientEmail,
		"scope": Scope,
		"aud":   audience,
		"iat":   issuedAt.Unix(),
		"exp":   issuedAt.Add(assertionLifetime).Unix(),
	}

	encode := func(v any) (string, error) {
		raw, err := json.Marshal(v)

		return base64.RawURLEncoding.EncodeToString(raw), err
	}
	h, err := encode(header)
	if err != nil {
		return "", err
	}
	c, err := encode(claims)
	if err != nil {
		return "", err
	}

	signingInput := h + "." + c
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("%w: cannot sign the JWT: %w", ErrInvalidCredentials, err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// tokenSource fetches access tokens and keeps each until shortly before it expires.
type tokenSource struct {
	account  ServiceAccount
	key      *rsa.PrivateKey
	audience string
	tokenURL string
	http     *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func newTokenSource(account ServiceAccount, tokenURL string, client *http.Client) (*tokenSource, error) {
	key, err := parsePrivateKey(account.PrivateKey)
	if err != nil {
		return nil, err
	}

	audience := account.TokenURI
	if audience == "" {
		audience = DefaultTokenURL
	}
	if tokenURL == "" {
		tokenURL = audience
	}

	return &tokenSource{account: account, key: key, audience: audience, tokenURL: tokenURL, http: client}, nil
}

// get returns a valid access token, from the cache or from the token endpoint.
// Concurrent callers share one exchange.
func (s *tokenSource) get(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token != "" && time.Now().Add(expiryMargin).Before(s.expires) {
		return s.token, nil
	}

	now := time.Now()
	assertion, err := signAssertion(s.account, s.key, s.audience, now)
	if err != nil {
		return "", err
	}

	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		return "", scrubURL(err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", scrubURL(err)
	}

	var answer struct {
		AccessToken      string `json:"access_token"`
		ExpiresIn        int64  `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &answer)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &AuthError{Status: resp.StatusCode, Code: answer.Error, Description: answer.ErrorDescription}
	}
	if answer.AccessToken == "" {
		return "", &AuthError{Status: resp.StatusCode, Description: "the token endpoint answered without an access_token"}
	}

	lifetime := time.Duration(answer.ExpiresIn) * time.Second
	if answer.ExpiresIn <= 0 {
		lifetime = assertionLifetime
	}
	s.token, s.expires = answer.AccessToken, now.Add(lifetime)

	return s.token, nil
}

// forget drops the cached token.
func (s *tokenSource) forget() {
	s.mu.Lock()
	s.token, s.expires = "", time.Time{}
	s.mu.Unlock()
}

// scrubURL removes the request URL from transport errors.
func scrubURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("fcm: %s: %w", urlErr.Op, urlErr.Err)
	}

	return err
}
