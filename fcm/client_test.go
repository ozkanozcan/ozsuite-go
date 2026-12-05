package fcm_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/fcm"
)

var ctx = context.Background()

func note() fcm.Message { return fcm.NewMessage().WithNotification("Hello", "World") }

func TestTokenRequestIsASignedRS256JWTBearerGrant(t *testing.T) {
	g := newGoogle(t)
	before := time.Now().Unix()

	if _, err := g.client(t).Send(ctx, note().WithToken("device")); err != nil {
		t.Fatal(err)
	}

	req := g.on("/token")[0]
	if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("token request = %s %s", req.Method, req.Header.Get("Content-Type"))
	}
	if got := formField(t, req.Body, "grant_type"); got != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		t.Errorf("grant_type = %q", got)
	}

	header, claims := verifyJWT(t, formField(t, req.Body, "assertion"))
	if !reflect.DeepEqual(header, map[string]any{"alg": "RS256", "typ": "JWT", "kid": "key-id-1"}) {
		t.Errorf("header = %v", header)
	}
	if claims["iss"] != email || claims["scope"] != "https://www.googleapis.com/auth/firebase.messaging" || claims["aud"] != tokenURI {
		t.Errorf("claims = %v", claims)
	}
	iat, exp := int64(claims["iat"].(float64)), int64(claims["exp"].(float64))
	if iat < before || iat > before+60 || exp != iat+3600 {
		t.Errorf("iat = %d, exp = %d, before = %d", iat, exp, before)
	}
}

func TestSendPostsTheExactDocumentedPayload(t *testing.T) {
	g := newGoogle(t)

	msg := fcm.NewMessage().
		WithToken("device-token").
		WithNotification("Account Activated", "Your account has been activated.").
		WithImage("https://example.com/i.png").
		WithData(map[string]string{"data1": "value", "data2": "value2"}).
		WithAndroid(map[string]any{
			"notification": map[string]any{"color": "#0A0A0A", "sound": "default"},
			"fcm_options":  map[string]any{"analytics_label": "analytics"},
		}).
		WithAPNS(map[string]any{"payload": map[string]any{"aps": map[string]any{"sound": "default"}}}).
		WithWebpush(map[string]any{"headers": map[string]any{"TTL": "300"}}).
		WithFCMOptions(map[string]any{"analytics_label": "global"})

	name, err := g.client(t).Send(ctx, msg)
	if err != nil {
		t.Fatal(err)
	}
	if name != "projects/test-project/messages/0:1" {
		t.Errorf("name = %q", name)
	}

	req := g.on(sendPath())[0]
	if req.Header.Get("Authorization") != "Bearer "+accessToken {
		t.Errorf("Authorization = %q", req.Header.Get("Authorization"))
	}

	want := map[string]any{"message": map[string]any{
		"token": "device-token",
		"notification": map[string]any{
			"title": "Account Activated", "body": "Your account has been activated.", "image": "https://example.com/i.png",
		},
		"data": map[string]any{"data1": "value", "data2": "value2"},
		"android": map[string]any{
			"notification": map[string]any{"color": "#0A0A0A", "sound": "default"},
			"fcm_options":  map[string]any{"analytics_label": "analytics"},
		},
		"apns":        map[string]any{"payload": map[string]any{"aps": map[string]any{"sound": "default"}}},
		"webpush":     map[string]any{"headers": map[string]any{"TTL": "300"}},
		"fcm_options": map[string]any{"analytics_label": "global"},
	}}
	if got := decode(t, req.Body); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v\nwant   %v", got, want)
	}
}

func TestTopicAndConditionMessagesCarryOnlyTheirTarget(t *testing.T) {
	g := newGoogle(t)
	c := g.client(t)

	if _, err := c.Send(ctx, note().WithName("n").WithTopic("news").WithData(map[string]string{"k": "v"})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(ctx, note().WithCondition("'a' in topics && 'b' in topics")); err != nil {
		t.Fatal(err)
	}

	sent := g.on(sendPath())
	notification := map[string]any{"title": "Hello", "body": "World"}
	if got, want := decode(t, sent[0].Body), (map[string]any{"message": map[string]any{
		"name": "n", "topic": "news", "data": map[string]any{"k": "v"}, "notification": notification,
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("topic body = %v", got)
	}
	if got, want := decode(t, sent[1].Body), (map[string]any{"message": map[string]any{
		"condition": "'a' in topics && 'b' in topics", "notification": notification,
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("condition body = %v", got)
	}
}

func TestValidateSetsValidateOnly(t *testing.T) {
	g := newGoogle(t)

	if err := g.client(t).Validate(ctx, note().WithToken("t")); err != nil {
		t.Fatal(err)
	}
	if body := decode(t, g.on(sendPath())[0].Body); body["validate_only"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestAMessageWithoutATargetFailsBeforeAnyRequest(t *testing.T) {
	g := newGoogle(t)

	if _, err := g.client(t).Send(ctx, note()); !errors.Is(err, fcm.ErrMissingTarget) {
		t.Errorf("error = %v, want ErrMissingTarget", err)
	}
	if n := len(g.on(sendPath())); n != 0 {
		t.Errorf("%d send requests", n)
	}
}

func TestTheAccessTokenIsCachedUntilItNearsExpiry(t *testing.T) {
	g := newGoogle(t)
	c := g.client(t)

	for range 3 {
		if _, err := c.Send(ctx, note().WithToken("t")); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(g.on("/token")); n != 1 {
		t.Errorf("%d token requests, want 1", n)
	}

	c.ForgetAccessToken()
	if _, err := c.AccessToken(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(g.on("/token")); n != 2 {
		t.Errorf("%d token requests after forgetting, want 2", n)
	}
}

func TestATokenAboutToExpireIsFetchedAgain(t *testing.T) {
	g := newGoogle(t)
	// 30 seconds is inside the 60 second renewal margin, so every send renews the token.
	g.token = func(int) (int, http.Header, string) {
		return 200, nil, `{"access_token":"` + accessToken + `","expires_in":30}`
	}
	c := g.client(t)

	for range 2 {
		if _, err := c.Send(ctx, note().WithToken("t")); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(g.on("/token")); n != 2 {
		t.Errorf("%d token requests, want 2", n)
	}
}

func TestConcurrentSendsShareOneTokenExchange(t *testing.T) {
	g := newGoogle(t)
	c := g.client(t)

	done := make(chan error, 8)
	for range 8 {
		go func() { _, err := c.Send(ctx, note().WithToken("t")); done <- err }()
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if n := len(g.on("/token")); n != 1 {
		t.Errorf("%d token requests, want 1", n)
	}
}

func TestMulticastReportsEachTokenWithMixedResults(t *testing.T) {
	g := newGoogle(t)
	g.fcm = func(token string) (int, http.Header, string) {
		switch token {
		case "dead":
			return fcmError(404, "NOT_FOUND", "UNREGISTERED", "Requested entity was not found.")
		case "malformed":
			return 400, nil, `{"error":{"code":400,"message":"The registration token is not a valid FCM registration token","status":"INVALID_ARGUMENT","details":[` +
				`{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"message.token","description":"Invalid registration token"}]},` +
				`{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"INVALID_ARGUMENT"}]}}`
		case "bad-payload":
			return fcmError(400, "INVALID_ARGUMENT", "INVALID_ARGUMENT", "Invalid JSON payload received.")
		}

		return 200, nil, `{"name":"projects/test-project/messages/` + token + `"}`
	}

	tokens := []string{"good-1", "dead", "good-2", "", "malformed", "bad-payload"}
	report, err := g.client(t, func(c *fcm.Config) { c.MaxConcurrency = 2 }).SendMulticast(ctx, note().WithTopic("ignored"), tokens)
	if err != nil {
		t.Fatal(err)
	}

	// The empty token is skipped; the others keep their order.
	if len(report) != 5 || !report.HasFailures() || len(report.Failures()) != 3 {
		t.Fatalf("report = %+v", report)
	}
	if got := report.ValidTokens(); !slices.Equal(got, []string{"good-1", "good-2"}) {
		t.Errorf("valid = %v", got)
	}
	if got := report.InvalidTokens(); !slices.Equal(got, []string{"dead", "malformed"}) {
		t.Errorf("invalid = %v", got)
	}
	if report[0].Name != "projects/test-project/messages/good-1" {
		t.Errorf("name = %q", report[0].Name)
	}
	if !errors.Is(report[1].Err, fcm.ErrUnregistered) || report[1].Target != (fcm.Target{Kind: fcm.KindToken, Value: "dead"}) {
		t.Errorf("report[1] = %+v", report[1])
	}
	var apiErr *fcm.APIError
	if !errors.As(report[3].Err, &apiErr) || !slices.Equal(apiErr.Fields, []string{"message.token"}) {
		t.Errorf("report[3] = %+v", report[3])
	}
	if report[4].HasInvalidToken() {
		t.Error("a payload problem is not a dead token")
	}

	// 5 requests, none carrying the topic of the message.
	sent := g.on(sendPath())
	if len(sent) != 5 {
		t.Fatalf("%d send requests", len(sent))
	}
	for _, req := range sent {
		if _, ok := decode(t, req.Body)["message"].(map[string]any)["topic"]; ok {
			t.Errorf("a token send carried the topic: %s", req.Body)
		}
	}
}

func TestAPIErrorsAreMappedToFCMErrorCodes(t *testing.T) {
	cases := []struct {
		status    int
		canonical string
		code      string
		sentinel  error
		retryable bool
		permanent bool
	}{
		{404, "NOT_FOUND", "UNREGISTERED", fcm.ErrUnregistered, false, true},
		{400, "INVALID_ARGUMENT", "INVALID_ARGUMENT", fcm.ErrInvalidArgument, false, true},
		{429, "RESOURCE_EXHAUSTED", "QUOTA_EXCEEDED", fcm.ErrQuotaExceeded, true, false},
		{503, "UNAVAILABLE", "UNAVAILABLE", fcm.ErrUnavailable, true, false},
		{500, "INTERNAL", "INTERNAL", fcm.ErrInternal, true, false},
		{403, "PERMISSION_DENIED", "SENDER_ID_MISMATCH", fcm.ErrSenderIDMismatch, false, true},
		{401, "UNAUTHENTICATED", "THIRD_PARTY_AUTH_ERROR", fcm.ErrThirdPartyAuth, false, true},
		{403, "PERMISSION_DENIED", "THIRD_PARTY_PERMISSION_DENIED", fcm.ErrThirdPartyPermissionDenied, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			g := newGoogle(t)
			g.fcm = func(string) (int, http.Header, string) { return fcmError(tc.status, tc.canonical, tc.code, "boom") }

			_, err := g.client(t).Send(ctx, note().WithToken("t"))

			var apiErr *fcm.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want *APIError", err)
			}
			if apiErr.Status != tc.status || string(apiErr.Code) != tc.code || apiErr.GoogleStatus != tc.canonical || apiErr.Message != "boom" {
				t.Errorf("apiErr = %+v", apiErr)
			}
			if !errors.Is(err, tc.sentinel) || !errors.Is(err, &fcm.APIError{Code: fcm.ErrorCode(tc.code)}) {
				t.Errorf("errors.Is does not match %v", tc.sentinel)
			}
			if errors.Is(err, fcm.ErrInternal) && tc.code != "INTERNAL" {
				t.Error("matches the wrong category")
			}
			if apiErr.Retryable() != tc.retryable || apiErr.Permanent() != tc.permanent {
				t.Errorf("Retryable = %v, Permanent = %v", apiErr.Retryable(), apiErr.Permanent())
			}
		})
	}
}

func TestAnErrorWithoutAnFCMDetailFallsBackToTheCanonicalStatus(t *testing.T) {
	g := newGoogle(t)
	g.fcm = func(string) (int, http.Header, string) {
		return 503, http.Header{"Retry-After": {"17"}}, `{"error":{"code":503,"message":"overloaded","status":"UNAVAILABLE"}}`
	}

	_, err := g.client(t).Send(ctx, note().WithToken("t"))

	var apiErr *fcm.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != fcm.CodeUnavailable || apiErr.RetryAfter != 17*time.Second {
		t.Errorf("error = %+v", err)
	}
}

func TestANonJSONErrorBodyIsStillAnAPIError(t *testing.T) {
	g := newGoogle(t)
	g.fcm = func(string) (int, http.Header, string) { return 502, nil, "Bad Gateway" }

	_, err := g.client(t).Send(ctx, note().WithToken("t"))

	var apiErr *fcm.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 502 || apiErr.Code != fcm.CodeUnspecified || apiErr.Message != "Bad Gateway" {
		t.Errorf("error = %+v", err)
	}
}

func TestARefusedAssertionIsAnAuthErrorAndNothingIsSent(t *testing.T) {
	g := newGoogle(t)
	g.token = func(int) (int, http.Header, string) {
		return 400, nil, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`
	}
	c := g.client(t)

	_, err := c.Send(ctx, note().WithToken("t"))

	var authErr *fcm.AuthError
	if !errors.As(err, &authErr) || authErr.Code != "invalid_grant" || authErr.Description != "Invalid JWT Signature." || !authErr.Permanent() {
		t.Errorf("error = %v", err)
	}
	if _, err := c.SendMulticast(ctx, note(), []string{"a"}); err == nil {
		t.Error("a multicast without an access token must fail")
	}
	if n := len(g.on(sendPath())); n != 0 {
		t.Errorf("%d send requests", n)
	}
}

func TestProjectIDOverridesTheKeysProject(t *testing.T) {
	g := newGoogle(t)
	c := g.client(t, func(c *fcm.Config) { c.ProjectID = "other-project" })

	if c.ProjectID() != "other-project" {
		t.Errorf("ProjectID = %q", c.ProjectID())
	}
	if _, err := c.Send(ctx, note().WithToken("t")); err != nil {
		t.Fatal(err)
	}
	if n := len(g.on("/v1/projects/other-project/messages:send")); n != 1 {
		t.Errorf("%d requests to the overridden project", n)
	}
}

func TestBadCredentialsAreReportedClearly(t *testing.T) {
	if _, err := fcm.New(fcm.Config{}); !errors.Is(err, fcm.ErrMissingCredentials) || !errors.Is(err, fcm.ErrInvalidConfig) {
		t.Errorf("no credentials: %v", err)
	}
	if _, err := fcm.New(fcm.Config{CredentialsJSON: "not json"}); !errors.Is(err, fcm.ErrInvalidCredentials) {
		t.Errorf("not json: %v", err)
	}
	if _, err := fcm.New(fcm.Config{CredentialsFile: "/nonexistent/key.json"}); !errors.Is(err, fcm.ErrInvalidCredentials) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := fcm.New(fcm.Config{CredentialsJSON: `{"type":"authorized_user","client_email":"e","private_key":"k"}`}); !errors.Is(err, fcm.ErrInvalidCredentials) {
		t.Errorf("wrong type: %v", err)
	}
	badKey := `{"type":"service_account","project_id":"p","client_email":"e","private_key":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}`
	if _, err := fcm.New(fcm.Config{CredentialsJSON: badKey}); !errors.Is(err, fcm.ErrInvalidCredentials) {
		t.Errorf("bad key: %v", err)
	}
	for name, cfg := range map[string]fcm.Config{
		"timeout":     {CredentialsJSON: "{}", Timeout: -1},
		"concurrency": {CredentialsJSON: "{}", MaxConcurrency: -1},
		"proxy":       {CredentialsJSON: "{}", Proxy: "::nope"},
	} {
		if err := cfg.Validate(); !errors.Is(err, fcm.ErrInvalidConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := fcm.New(fcm.Config{CredentialsJSON: serviceAccountJSON(t)}, fcm.WithBaseURL("nope")); !errors.Is(err, fcm.ErrInvalidConfig) {
		t.Errorf("base url: %v", err)
	}
}

func TestCredentialsLoadFromAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service-account.json")
	if err := os.WriteFile(path, []byte(serviceAccountJSON(t)), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := fcm.New(fcm.Config{CredentialsFile: path})
	if err != nil {
		t.Fatal(err)
	}
	if c.ProjectID() != project {
		t.Errorf("ProjectID = %q", c.ProjectID())
	}
	if want := "https://fcm.googleapis.com/v1/projects/test-project/messages:send"; c.Endpoint() != want {
		t.Errorf("Endpoint = %q", c.Endpoint())
	}
}

func TestTheKeyIsRedactedFromFormattedOutput(t *testing.T) {
	cfg := fcm.Config{CredentialsJSON: serviceAccountJSON(t)}
	account, err := fcm.ParseServiceAccount([]byte(cfg.CredentialsJSON))
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{cfg.String(), cfg.GoString(), account.String(), account.GoString()} {
		if strings.Contains(text, "PRIVATE KEY") || strings.Contains(text, "private_key") {
			t.Errorf("%q leaks the key", text)
		}
	}
}
