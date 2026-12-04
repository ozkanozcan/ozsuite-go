package mollie_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

// base64("app_123:secret")
const basic = "Basic YXBwXzEyMzpzZWNyZXQ="

func connect() *mollie.Connect {
	return mollie.NewConnect("app_123", "secret", "https://example.org/callback")
}

func TestTheAuthorizeURLHasEveryParameter(t *testing.T) {
	c := connect().WithScopes("profiles.read", "organizations.read")
	c.ApprovalPrompt = "force"
	eq(t, c.AuthorizeURL("st@te"),
		"https://my.mollie.com/oauth2/authorize?client_id=app_123&redirect_uri=https%3A%2F%2Fexample.org%2Fcallback"+
			"&scope=organizations.read%20profiles.read&response_type=code&state=st%40te&approval_prompt=force")
	u, _ := url.Parse(c.AuthorizeURL("x"))
	eq(t, u.Query().Get("scope"), "organizations.read profiles.read")
}

func TestScopesAreExtendedAndTheSecretStaysHidden(t *testing.T) {
	c := mollie.NewConnect("app_1", "s3cr3t", "")
	c.Scopes = []string{"payments.read", "payments.write"}
	if !strings.Contains(c.AuthorizeURL("x"), "scope=payments.read%20payments.write") || strings.Contains(c.String(), "s3cr3t") {
		t.Error("scopes / secret")
	}
	c.WebURL = "http://localhost:1/"
	if !strings.HasPrefix(c.AuthorizeURL("x"), "http://localhost:1/oauth2/authorize?") {
		t.Error("web url")
	}
	eq(t, len(mollie.NewConnect("a", "b", "").WithScopes("organizations.read").Scopes), 1)
}

func TestACodeIsExchangedWithBasicAuthAndAFormBody(t *testing.T) {
	f := newFake(t).on("POST /oauth2/tokens", 200, obj{"access_token": "access_abc", "refresh_token": "refresh_def", "expires_in": 3600, "token_type": "bearer", "scope": "organizations.read"})
	tok := must(connect().ExchangeCode(ctx, f.client(t), "auth_code_1"))
	if tok.AccessToken != "access_abc" || tok.RefreshToken != "refresh_def" || tok.ExpiresIn != 3600 || strings.Contains(tok.String(), "access_abc") {
		t.Errorf("token = %v", tok)
	}
	r := f.last()
	eq(t, r.Header.Get("Authorization"), basic)
	eq(t, r.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
	eq(t, string(r.Body), "code=auth_code_1&grant_type=authorization_code&redirect_uri=https%3A%2F%2Fexample.org%2Fcallback")
}

func TestARefreshTokenRenewsTheAccessToken(t *testing.T) {
	f := newFake(t).on("POST /oauth2/tokens", 200, obj{"access_token": "access_new", "expires_in": 3600})
	tok := must(connect().Refresh(ctx, f.client(t), "refresh_def"))
	eq(t, tok.AccessToken, "access_new")
	eq(t, tok.RefreshToken, "")
	eq(t, string(f.last().Body), "grant_type=refresh_token&refresh_token=refresh_def")
}

func TestARejectedCodeIsAnAPIError(t *testing.T) {
	f := newFake(t).on("POST /oauth2/tokens", 400, obj{"error": "invalid_grant", "error_description": "The authorization code is invalid"})
	_, err := connect().ExchangeCode(ctx, f.client(t), "bad")
	var api *mollie.APIError
	if !errors.As(err, &api) || api.Status != 400 || api.Title != "invalid_grant" || !strings.Contains(err.Error(), "authorization code is invalid") {
		t.Errorf("err = %v", err)
	}
}

func TestTokensAreRevokedWithAHint(t *testing.T) {
	f := newFake(t).on("DELETE /oauth2/tokens", 204, nil)
	noErr(t, connect().Revoke(ctx, f.client(t), "refresh_def", "refresh_token"))
	r := f.last()
	eq(t, r.Header.Get("Authorization"), basic)
	eq(t, string(r.Body), "token=refresh_def&token_type_hint=refresh_token")
	if err := connect().Revoke(ctx, f.client(t), "x", "bearer"); !errors.Is(err, mollie.ErrInvalidArgument) {
		t.Error(err)
	}
}

func TestTheUserIsTheOrganizationBehindTheToken(t *testing.T) {
	f := newFake(t).on("GET /v2/organizations/me", 200, obj{"resource": "organization", "id": "org_1", "name": "Acme", "email": "owner@acme.test"})
	u := must(connect().User(ctx, f.client(t), "access_abc"))
	if u.ID != "org_1" || u.Name != "Acme" || u.Nickname != "Acme" || u.Email != "owner@acme.test" || u.Avatar != "" || u.Raw["resource"] != "organization" {
		t.Errorf("user = %+v", u)
	}
	eq(t, f.last().Header.Get("Authorization"), "Bearer access_abc")
}
