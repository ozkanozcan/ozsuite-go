package fcm_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/fcm"
)

const (
	project     = "test-project"
	accessToken = "ya29.test-access-token"
)

var (
	keyOnce sync.Once
	keyPEM  string
)

// serviceAccountJSON returns a service account key file around a throwaway RSA key.
func serviceAccountJSON(t testing.TB) string {
	t.Helper()
	keyOnce.Do(func() {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	})

	raw, err := json.Marshal(map[string]string{
		"type": "service_account", "project_id": project, "private_key_id": "k1", "private_key": keyPEM,
		"client_email": "fcm@test-project.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

type request struct {
	Path string
	Auth string
	Body map[string]any
}

// fakeGoogle plays the OAuth2 token endpoint (/token) and the FCM API.
type fakeGoogle struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
	reply    func(token string) (int, string)
}

func newGoogle(t *testing.T, reply func(token string) (int, string)) *fakeGoogle {
	t.Helper()
	if reply == nil {
		reply = func(string) (int, string) { return 200, `{"name":"projects/test-project/messages/0:1"}` }
	}

	g := &fakeGoogle{reply: reply}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		g.mu.Lock()
		g.requests = append(g.requests, request{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: body})
		g.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			_, _ = io.WriteString(w, `{"access_token":"`+accessToken+`","expires_in":3600}`)

			return
		}

		message, _ := body["message"].(map[string]any)
		token, _ := message["token"].(string)
		status, answer := g.reply(token)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(g.Close)

	return g
}

func (g *fakeGoogle) on(path string) []request {
	g.mu.Lock()
	defer g.mu.Unlock()

	var out []request
	for _, r := range g.requests {
		if r.Path == path {
			out = append(out, r)
		}
	}

	return out
}

func sendPath(p string) string { return "/v1/projects/" + p + "/messages:send" }

func unregistered() (int, string) {
	return 404, `{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND","details":[` +
		`{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`
}

func env(t testing.TB, g *fakeGoogle, extra map[string]string) map[string]string {
	vars := map[string]string{
		"FCM_CREDENTIALS_JSON": serviceAccountJSON(t),
		"FCM_API_URL":          g.URL,
		"FCM_TOKEN_URL":        g.URL + "/token",
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func app(t *testing.T, vars map[string]string, configure ...func(*fcm.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{fcm.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Tokens []string
	Topic  string
}

func (u *user) FCMTokens() []string { return u.Tokens }
func (u *user) FCMTopic() string    { return u.Topic }

func activated() fcm.Message {
	return fcm.NewMessage().
		WithNotification("Account Activated", "Your account has been activated.").
		WithData(map[string]string{"screen": "home"}).
		WithAndroid(map[string]any{"notification": map[string]any{"sound": "default"}})
}

// accountActivated pushes to the user's devices.
type accountActivated struct{ Project string }

func (n accountActivated) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{activated().WithProject(n.Project)}}, nil
}

// blogCreated pushes to a topic: the user's own, or the message's.
type blogCreated struct{}

func (blogCreated) Messages(context.Context, *user) (notification.Messages, error) {
	msg := fcm.NewMessage().WithNotification("New post", "Read it now").WithTopic("message-topic")

	return notification.Messages{Channels: []any{fcm.ForTopic(msg)}}, nil
}

type onDemand struct{}

func (onDemand) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{activated(), fcm.ForTopic(activated().WithTopic("fallback"))}}, nil
}

type empty struct{}

func (empty) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{fcm.NewMessage()}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, map[string]string{
		"FCM_PROJECT_ID": "override-id", "FCM_TIMEOUT": "5", "FCM_CONNECT_TIMEOUT": "2", "FCM_MAX_CONCURRENCY": "4",
		"FCM_PROXY": "http://proxy.example:3128", "FCM_LOGGING": "true",
		"FCM_PROJECTS": "admin, eu-west", "FCM_ADMIN_PROJECT_ID": "admin-project",
		"FCM_ADMIN_CREDENTIALS_JSON": serviceAccountJSON(t), "FCM_EU_WEST_CREDENTIALS_JSON": serviceAccountJSON(t),
	}))

	pkg := laravel.ServicesOf[*fcm.Package](client.Context())
	cfg := pkg.Config()

	if cfg.ProjectID != "override-id" || cfg.Timeout != 5*time.Second || cfg.ConnectTimeout != 2*time.Second ||
		cfg.MaxConcurrency != 4 || cfg.Proxy != "http://proxy.example:3128" || !cfg.Logging || cfg.BaseURL != g.URL {
		t.Errorf("config = %v", cfg)
	}
	if got := []string{}; true {
		for name := range cfg.Projects {
			got = append(got, name)
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"admin", "eu-west"}) {
			t.Errorf("projects = %v", got)
		}
	}
	if pkg.Client().ProjectID() != "override-id" || pkg.Project("admin").ProjectID() != "admin-project" ||
		pkg.Project("eu-west").ProjectID() != project || pkg.Project("nope") != nil {
		t.Error("the clients do not carry the configured projects")
	}
	if fcm.From(client.Context()) != pkg.Client() || fcm.FromProject(client.Context(), "admin") != pkg.Project("admin") {
		t.Error("From and FromProject do not return the package's clients")
	}
	if text := cfg.String(); strings.Contains(text, "PRIVATE KEY") {
		t.Errorf("config leaks the key: %s", text)
	}
}

func TestRegisterDefaultsAndFirebaseVariableNames(t *testing.T) {
	g := newGoogle(t, nil)
	path := t.TempDir() + "/key.json"
	if err := writeFile(path, serviceAccountJSON(t)); err != nil {
		t.Fatal(err)
	}

	client := app(t, map[string]string{"FIREBASE_CREDENTIALS": path, "FCM_API_URL": g.URL})
	cfg := fcm.From(client.Context()).Config()

	if cfg.CredentialsFile != path || cfg.Timeout != 30*time.Second || cfg.ConnectTimeout != 10*time.Second || cfg.MaxConcurrency != 20 {
		t.Errorf("defaults = %v", cfg)
	}
	if fcm.From(client.Context()).ProjectID() != project {
		t.Errorf("project = %q", fcm.From(client.Context()).ProjectID())
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{fcm.New()}, Env: config.NewEnv(map[string]string{})})

	if err == nil || !strings.Contains(err.Error(), "FCM_CREDENTIALS") || !errors.Is(err, fcm.ErrMissingCredentials) {
		t.Errorf("error = %v", err)
	}
}

func TestRegisterFailsOnInvalidKeysAndNamedProjects(t *testing.T) {
	g := newGoogle(t, nil)
	for name, extra := range map[string]map[string]string{
		"key":           {"FCM_CREDENTIALS_JSON": "not json"},
		"named project": {"FCM_PROJECTS": "admin"},
		"named key":     {"FCM_PROJECTS": "admin", "FCM_ADMIN_CREDENTIALS_JSON": "{}"},
		"api url":       {"FCM_API_URL": "not a url"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{fcm.New()}, Env: config.NewEnv(env(t, g, extra))})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
		})
	}
}

func TestOnlyNamedProjectsAreEnoughButTheDefaultIsThenMissing(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, map[string]string{
		"FCM_API_URL": g.URL, "FCM_TOKEN_URL": g.URL + "/token",
		"FCM_PROJECTS": "admin", "FCM_ADMIN_CREDENTIALS_JSON": serviceAccountJSON(t),
	})

	if fcm.From(client.Context()) != nil || fcm.FromProject(client.Context(), "admin") == nil {
		t.Fatal("expected no default client and an admin client")
	}
	err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"t1"}})
	if !errors.Is(err, fcm.ErrMissingCredentials) {
		t.Errorf("error = %v, want ErrMissingCredentials", err)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	g := newGoogle(t, nil)
	other := newGoogle(t, nil)

	client := app(t, env(t, g, nil), func(c *fcm.Config) { c.BaseURL = other.URL }, func(c *fcm.Config) { c.TokenURL = other.URL + "/token" })

	if err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"t1"}}); err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 0 || len(other.on(sendPath(project))) != 1 {
		t.Errorf("requests: env server %d, override server %d", len(g.requests), len(other.on(sendPath(project))))
	}
}

func TestTheChannelSendsOneRequestPerTokenWithTheExactPayload(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))

	if err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"t1", "", "t2"}}); err != nil {
		t.Fatal(err)
	}

	sent := g.on(sendPath(project))
	if len(sent) != 2 || len(g.on("/token")) != 1 {
		t.Fatalf("%d sends, %d token requests", len(sent), len(g.on("/token")))
	}

	var tokens []string
	for _, req := range sent {
		if req.Auth != "Bearer "+accessToken {
			t.Errorf("Authorization = %q", req.Auth)
		}
		message := req.Body["message"].(map[string]any)
		tokens = append(tokens, message["token"].(string))
		delete(message, "token")

		want := map[string]any{
			"notification": map[string]any{"title": "Account Activated", "body": "Your account has been activated."},
			"data":         map[string]any{"screen": "home"},
			"android":      map[string]any{"notification": map[string]any{"sound": "default"}},
		}
		if !reflect.DeepEqual(message, want) {
			t.Errorf("message = %v", message)
		}
	}
	slices.Sort(tokens)
	if !slices.Equal(tokens, []string{"t1", "t2"}) {
		t.Errorf("tokens = %v", tokens)
	}
}

func TestANotifiableWithoutTokensIsSkipped(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))

	for _, tokens := range [][]string{nil, {""}} {
		if err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: tokens}); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.requests) != 0 {
		t.Errorf("%d requests", len(g.requests))
	}
}

func TestFailedTokensDispatchEventsAndTheNotificationStillSucceeds(t *testing.T) {
	g := newGoogle(t, func(token string) (int, string) {
		if token == "dead" {
			return unregistered()
		}

		return 200, `{"name":"projects/test-project/messages/ok"}`
	})
	client := app(t, env(t, g, nil))
	dispatched := eventtest.New(client)

	if err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"alive", "dead"}}); err != nil {
		t.Fatal(err)
	}

	dispatched.AssertDispatchedTimes[fcm.NotificationFailed](1)
	dispatched.AssertDispatched(func(e fcm.NotificationFailed) bool {
		return e.Channel == "fcm" && e.Project == "" &&
			e.Report.Target == (fcm.Target{Kind: "token", Value: "dead"}) &&
			e.Report.HasInvalidToken() && errors.Is(e.Report.Err, fcm.ErrUnregistered)
	})
}

func TestAMessageCanUseANamedProject(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, map[string]string{
		"FCM_PROJECTS": "admin", "FCM_ADMIN_PROJECT_ID": "admin-project", "FCM_ADMIN_CREDENTIALS_JSON": serviceAccountJSON(t),
	}))

	if err := notification.Send(client.Context(), accountActivated{Project: "admin"}, &user{Tokens: []string{"t1"}}); err != nil {
		t.Fatal(err)
	}
	if len(g.on(sendPath("admin-project"))) != 1 || len(g.on(sendPath(project))) != 0 {
		t.Error("the message did not go through the admin project")
	}

	err := notification.Send(client.Context(), accountActivated{Project: "nope"}, &user{Tokens: []string{"t1"}})
	if !errors.Is(err, fcm.ErrInvalidConfig) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown project: %v", err)
	}
}

func TestAMessageWithoutContentFailsWhereItIsBuilt(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))

	err := notification.Send(client.Context(), empty{}, &user{Tokens: []string{"t1"}})

	if !errors.Is(err, fcm.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(g.requests) != 0 {
		t.Errorf("%d requests", len(g.requests))
	}
}

func TestTheTopicChannelPrefersTheRouteAndFallsBackToTheMessage(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))

	for _, topic := range []string{"news", fcm.MessageRoute, ""} {
		if err := notification.Send(client.Context(), blogCreated{}, &user{Topic: topic}); err != nil {
			t.Fatal(err)
		}
	}

	sent := g.on(sendPath(project))
	if len(sent) != 2 {
		t.Fatalf("%d sends, want 2 (an empty route skips)", len(sent))
	}
	for i, want := range []string{"news", "message-topic"} {
		message := sent[i].Body["message"].(map[string]any)
		if message["topic"] != want || message["token"] != nil {
			t.Errorf("message %d = %v", i, message)
		}
	}
}

func TestOnDemandRoutesReachBothChannels(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))

	err := notification.Send(client.Context(), onDemand{}, notification.Routes{
		fcm.ChannelName:      fcm.Route("t1", "t2"),
		fcm.TopicChannelName: "news",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int{}
	for _, req := range g.on(sendPath(project)) {
		message := req.Body["message"].(map[string]any)
		switch {
		case message["topic"] != nil:
			got["topic:"+message["topic"].(string)]++
		case message["token"] != nil:
			got["token:"+message["token"].(string)]++
		}
	}
	if !reflect.DeepEqual(got, map[string]int{"token:t1": 1, "token:t2": 1, "topic:news": 1}) {
		t.Errorf("sends = %v", got)
	}
}

func TestTheTopicChannelUsesAConditionAndReportsFailures(t *testing.T) {
	g := newGoogle(t, func(string) (int, string) {
		return 503, `{"error":{"code":503,"message":"try later","status":"UNAVAILABLE","details":[` +
			`{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNAVAILABLE"}]}}`
	})
	client := app(t, env(t, g, nil))
	dispatched := eventtest.New(client)

	condition := fcm.ForTopic(fcm.NewMessage().WithNotification("Hi", "There").WithCondition("'a' in topics"))
	if err := notification.Send(client.Context(), conditionNotice{condition}, &user{Topic: fcm.MessageRoute}); err != nil {
		t.Fatal(err)
	}

	if message := g.on(sendPath(project))[0].Body["message"].(map[string]any); message["condition"] != "'a' in topics" {
		t.Errorf("message = %v", message)
	}
	dispatched.AssertDispatched(func(e fcm.NotificationFailed) bool {
		var apiErr *fcm.APIError

		return e.Channel == "fcm_topic" && e.Report.Target == (fcm.Target{Kind: "condition", Value: "'a' in topics"}) &&
			errors.As(e.Report.Err, &apiErr) && apiErr.Retryable()
	})
}

type conditionNotice struct{ message fcm.TopicMessage }

func (n conditionNotice) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.message}}, nil
}

func TestAuthFailuresFailTheDelivery(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`)
	}))
	t.Cleanup(bad.Close)

	g := newGoogle(t, nil)
	client := app(t, env(t, g, map[string]string{"FCM_TOKEN_URL": bad.URL}))

	err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"t1"}})

	var authErr *fcm.AuthError
	if !errors.As(err, &authErr) || authErr.Code != "invalid_grant" {
		t.Errorf("error = %v", err)
	}
}

func TestNotificationsAreRecordedByTheNotificationFake(t *testing.T) {
	g := newGoogle(t, nil)
	client := app(t, env(t, g, nil))
	sent := notificationtest.New(client)

	if err := notification.Send(client.Context(), accountActivated{}, &user{Tokens: []string{"t1"}}); err != nil {
		t.Fatal(err)
	}

	u := &user{Tokens: []string{"t1", "t2"}}
	if err := notification.Send(client.Context(), accountActivated{}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[accountActivated]) bool {
		msg, ok := s.Message[fcm.Message]()

		return ok && msg.Notification != nil && msg.Notification.Title == "Account Activated"
	})
	if len(g.requests) != 0 {
		t.Errorf("a faked notification reached the network: %d requests", len(g.requests))
	}
}

func writeFile(path, content string) error { return os.WriteFile(path, []byte(content), 0o600) }
