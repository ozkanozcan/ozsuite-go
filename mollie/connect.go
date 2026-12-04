package mollie

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// WebURL is the Mollie web application, where merchants approve your app.
const WebURL = "https://my.mollie.com"

// DefaultScopes are the scopes the PHP provider requests by default.
var DefaultScopes = []string{"organizations.read"}

// OAuthToken is an OAuth token pair from POST /oauth2/tokens. String hides the tokens.
type OAuthToken struct {
	// AccessToken is used with Client.WithToken.
	AccessToken string `json:"access_token"`
	// RefreshToken renews the access token and does not expire; empty on a refresh.
	RefreshToken string `json:"refresh_token,omitempty"`
	// ExpiresIn is the lifetime of the access token in seconds.
	ExpiresIn int    `json:"expires_in,omitempty"`
	TokenType string `json:"token_type,omitempty"`
	// Scope is the granted scopes, space separated.
	Scope string `json:"scope,omitempty"`
}

// String hides the tokens.
func (t OAuthToken) String() string {
	return fmt.Sprintf("OAuthToken{AccessToken:%s, RefreshToken:%s, ExpiresIn:%d}", redact(t.AccessToken), redact(t.RefreshToken), t.ExpiresIn)
}

// GoString hides the tokens for %#v.
func (t OAuthToken) GoString() string { return t.String() }

// ConnectUser is the merchant behind an access token, mapped like the PHP provider's mapUserToObject.
type ConnectUser struct {
	ID       string
	Nickname string
	Name     string
	Email    string
	// Avatar is always empty; Mollie has no avatars.
	Avatar string
	// Raw is the organizations/me answer.
	Raw Object
}

// Connect is a Mollie Connect app: it builds the authorization URL and talks to the token endpoint
// (the counterpart of the PHP Socialite provider MollieConnectProvider).
type Connect struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// Scopes defaults to DefaultScopes.
	Scopes []string
	// WebURL overrides the authorize host (default WebURL).
	WebURL string
	// ApprovalPrompt is "force" to always show the consent screen.
	ApprovalPrompt string
}

// NewConnect returns an app with its client id (app_...), secret and redirect URI.
func NewConnect(clientID, clientSecret, redirectURI string) *Connect {
	return &Connect{ClientID: clientID, ClientSecret: clientSecret, RedirectURI: redirectURI, Scopes: append([]string(nil), DefaultScopes...)}
}

// String hides the client secret.
func (c *Connect) String() string {
	return "Connect{ClientID:" + c.ClientID + ", ClientSecret:" + redact(c.ClientSecret) + "}"
}

// WithScopes adds scopes on top of the current ones.
func (c *Connect) WithScopes(scopes ...string) *Connect {
	out := *c
	out.Scopes = append([]string(nil), c.Scopes...)
	for _, s := range scopes {
		if !contains(out.Scopes, s) {
			out.Scopes = append(out.Scopes, s)
		}
	}

	return &out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}

	return false
}

// AuthorizeURL is the URL to send the merchant to. Keep state (a random string) in the session and
// compare it with the state Mollie returns.
func (c *Connect) AuthorizeURL(state string) string {
	scopes := c.Scopes
	if len(scopes) == 0 {
		scopes = DefaultScopes
	}
	q := NewQuery().With("client_id", c.ClientID)
	if c.RedirectURI != "" {
		q = q.With("redirect_uri", c.RedirectURI)
	}
	q = q.With("scope", strings.Join(scopes, " ")).With("response_type", "code").With("state", state)
	if c.ApprovalPrompt != "" {
		q = q.With("approval_prompt", c.ApprovalPrompt)
	}
	host := strings.TrimRight(c.WebURL, "/")
	if host == "" {
		host = WebURL
	}

	return host + "/oauth2/authorize?" + q.Encode()
}

func (c *Connect) basic() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(c.ClientID+":"+c.ClientSecret))
}

func (c *Connect) tokenRequest(ctx context.Context, client *Client, form url.Values) (*OAuthToken, error) {
	return call[OAuthToken](ctx, client, request{method: http.MethodPost, path: "oauth2/tokens", form: form, basic: c.basic()})
}

// ExchangeCode exchanges the code of the redirect for tokens (grant_type=authorization_code).
func (c *Connect) ExchangeCode(ctx context.Context, client *Client, code string) (*OAuthToken, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}}
	if c.RedirectURI != "" {
		form.Set("redirect_uri", c.RedirectURI)
	}

	return c.tokenRequest(ctx, client, form)
}

// Refresh renews an access token (grant_type=refresh_token).
func (c *Connect) Refresh(ctx context.Context, client *Client, refreshToken string) (*OAuthToken, error) {
	return c.tokenRequest(ctx, client, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
}

// Revoke revokes an access token or refresh token (DELETE /oauth2/tokens). Revoking a refresh token
// revokes every access token of the authorization. hint is "access_token" or "refresh_token".
func (c *Connect) Revoke(ctx context.Context, client *Client, token, hint string) error {
	if hint != "access_token" && hint != "refresh_token" {
		return invalidf("the token type hint must be access_token or refresh_token")
	}
	_, err := client.do(ctx, request{
		method: http.MethodDelete, path: "oauth2/tokens", basic: c.basic(),
		form: url.Values{"token_type_hint": {hint}, "token": {token}},
	})

	return err
}

// User returns the merchant behind an access token: GET /v2/organizations/me.
func (c *Connect) User(ctx context.Context, client *Client, accessToken string) (*ConnectUser, error) {
	org, err := client.WithToken(accessToken).GetCurrentOrganization(ctx)
	if err != nil {
		return nil, err
	}
	var raw Object
	_ = decode(org.Raw, &raw)
	user := &ConnectUser{ID: org.ID, Nickname: org.Name, Name: org.Name, Email: org.Email, Raw: raw}

	return user, nil
}
