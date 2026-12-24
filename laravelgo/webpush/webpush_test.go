package webpush_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/webpush"
	core "github.com/ozkanozcan/ozsuite-go/webpush"
)

// User is a notifiable model. Its morph name is "user".
type User struct {
	ID   int64
	Name string
}

func (u User) WebPushRoute() webpush.Route { return webpush.RouteFor(&u) }

// Team is a second notifiable model.
type Team struct{ ID int64 }

func (t Team) WebPushRoute() webpush.Route { return webpush.RouteFor(&t) }

func vapidEnv(t testing.TB) map[string]string {
	t.Helper()
	keys, err := core.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	return map[string]string{
		"VAPID_SUBJECT":     "mailto:admin@example.com",
		"VAPID_PUBLIC_KEY":  keys.PublicKey(),
		"VAPID_PRIVATE_KEY": keys.PrivateKey(),
	}
}

func newApp(t testing.TB, vars map[string]string, configure ...func(*webpush.Config)) *laraveltest.Client {
	t.Helper()
	env := map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_BASE_PATH": t.TempDir()}
	for k, v := range vars {
		env[k] = v
	}

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{webpush.New(configure...)},
	}, laraveltest.Env(env), laraveltest.RefreshDatabase)
}

// browser owns the keys of one subscription and decrypts what was sent to it.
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

func (b *browser) keys() (p256dh, auth string) {
	return base64.RawURLEncoding.EncodeToString(b.private.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(b.auth)
}

func (b *browser) decrypt(t testing.TB, body []byte) string {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	keyID, ciphertext := body[21:21+idlen], body[21+idlen:]
	sender, err := ecdh.P256().NewPublicKey(keyID)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := b.private.ECDH(sender)
	info := append(append([]byte("WebPush: info\x00"), b.private.PublicKey().Bytes()...), keyID...)
	ikm, _ := hkdf.Key(sha256.New, secret, b.auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain = bytes.TrimRight(plain, "\x00")

	return string(bytes.TrimSuffix(plain, []byte{0x02}))
}

type hit struct {
	Path   string
	Header http.Header
	Body   []byte
}

// pushService answers 201, or the status of its path in statuses.
type pushService struct {
	*httptest.Server
	mu   sync.Mutex
	hits []hit
}

func newPushService(t testing.TB, statuses map[string]int) *pushService {
	t.Helper()
	s := &pushService{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.hits = append(s.hits, hit{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		s.mu.Unlock()
		status, ok := statuses[r.URL.Path]
		if !ok {
			status = http.StatusCreated
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(s.Close)

	return s
}

func (s *pushService) received() map[string]hit {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]hit{}
	for _, h := range s.hits {
		out[h.Path] = h
	}

	return out
}

// must returns v and fails the test (through a panic, which go test reports)
// when err is not nil.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}

	return v
}

func subscribe(t testing.TB, ctx context.Context, user *User, endpoint string, b *browser, encoding string) webpush.PushSubscription {
	t.Helper()
	key, token := b.keys()

	return must(webpush.UpdatePushSubscription(ctx, user, endpoint, key, token, encoding))
}

type accountApproved struct{}

func (accountApproved) Messages(context.Context, *User) (notification.Messages, error) {
	message := webpush.NewMessage().
		WithTitle("Approved!").
		WithIcon("/approved-icon.png").
		WithBody("Your account was approved!").
		WithAction("View account", "view_account").
		WithTTL(1000)

	return notification.Messages{Channels: []any{message}}, nil
}

type declarativeApproved struct{}

func (declarativeApproved) Messages(context.Context, *User) (notification.Messages, error) {
	message := webpush.NewDeclarativeMessage().
		WithTitle("Approved!").
		WithAction("View account", "view_account", "https://myapp.com/accounts").
		WithNavigate("https://myapp.com")

	return notification.Messages{Channels: []any{message}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	vars := vapidEnv(t)
	vars["WEBPUSH_AUTOMATIC_PADDING"] = "false"
	vars["WEBPUSH_DB_TABLE"] = "browser_subscriptions"
	vars["VAPID_PEM_FILE"] = ""
	client := newApp(t, vars)
	pkg := webpush.From(client.Context())
	cfg := pkg.Config()

	if cfg.Subject != "mailto:admin@example.com" || cfg.PublicKey != vars["VAPID_PUBLIC_KEY"] || cfg.Padding != core.NoPadding ||
		cfg.Table != "browser_subscriptions" || cfg.Connection != "" || !strings.HasSuffix(cfg.EnvFile, ".env") {
		t.Errorf("config = %v, table %q", cfg, cfg.Table)
	}
	if strings.Contains(cfg.String(), vars["VAPID_PRIVATE_KEY"]) {
		t.Error("the config leaks the private key")
	}
	if c, err := pkg.Client(); err != nil || c == nil || pkg.PublicKey() != vars["VAPID_PUBLIC_KEY"] {
		t.Errorf("client %v, %v, public key %q", c, err, pkg.PublicKey())
	}

	ok, err := schema.HasTable(client.Context(), "browser_subscriptions")
	if err != nil || !ok {
		t.Fatalf("the migration did not create the configured table: %v", err)
	}
	user := &User{ID: 1}
	subscribe(t, client.Context(), user, "https://push.example.net/a", newBrowser(t), "")
	if subs := must(webpush.PushSubscriptions(client.Context(), user)); len(subs) != 1 {
		t.Errorf("%d subscriptions in the configured table", len(subs))
	}
}

func TestDefaults(t *testing.T) {
	vars := vapidEnv(t)
	delete(vars, "VAPID_SUBJECT")
	vars["APP_URL"] = "https://myapp.test"
	client := newApp(t, vars, func(c *webpush.Config) { c.MaxConcurrency = 3 })
	cfg := webpush.From(client.Context()).Config()

	if cfg.Subject != "https://myapp.test" || cfg.Padding != core.PadCompat || cfg.Table != "push_subscriptions" || cfg.MaxConcurrency != 3 {
		t.Errorf("defaults = %v, table %q", cfg, cfg.Table)
	}

	ok, err := schema.HasColumns(client.Context(), "push_subscriptions",
		"id", "subscribable_type", "subscribable_id", "endpoint", "public_key", "auth_token", "content_encoding", "created_at", "updated_at")
	if err != nil || !ok {
		t.Errorf("columns: %v", err)
	}
	if ok, err := schema.HasUnique(client.Context(), "push_subscriptions", "endpoint"); err != nil || !ok {
		t.Errorf("endpoint must be unique: %v", err)
	}
	if ok, err := schema.HasIndex(client.Context(), "push_subscriptions", "subscribable_type", "subscribable_id"); err != nil || !ok {
		t.Errorf("the morph columns must be indexed: %v", err)
	}
}

func TestMissingKeysFailAtSendNotAtBoot(t *testing.T) {
	service := newPushService(t, nil)
	client := newApp(t, map[string]string{"APP_URL": "https://myapp.test"})
	ctx := client.Context()

	if _, err := webpush.From(ctx).Client(); !errors.Is(err, webpush.ErrMissingVAPIDKeys) {
		t.Errorf("Client error = %v", err)
	}
	if webpush.From(ctx).PublicKey() != "" {
		t.Error("no public key expected")
	}

	user := &User{ID: 1}
	if err := notification.Send(ctx, accountApproved{}, user); err != nil {
		t.Errorf("a user without subscriptions is skipped: %v", err)
	}
	subscribe(t, ctx, user, service.URL+"/a", newBrowser(t), "")
	err := notification.Send(ctx, accountApproved{}, user)
	if !errors.Is(err, webpush.ErrMissingVAPIDKeys) || !strings.Contains(err.Error(), "webpush:vapid") {
		t.Errorf("send error = %v", err)
	}
	if len(service.received()) != 0 {
		t.Error("nothing may be sent without keys")
	}
}

func TestInvalidSettingsStopTheApplication(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"padding": {"WEBPUSH_AUTOMATIC_PADDING": "maybe"},
		"table":   {"WEBPUSH_DB_TABLE": "push subscriptions"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{webpush.New()}, Env: config.NewEnv(vars)})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
		})
	}
}

func TestSubscriptionHelpers(t *testing.T) {
	client := newApp(t, vapidEnv(t))
	ctx := client.Context()
	alice, bob := &User{ID: 1}, &User{ID: 2}
	b := newBrowser(t)

	first := subscribe(t, ctx, alice, "https://push.example.net/one", b, "aes128gcm")
	if first.SubscribableType != "user" || first.SubscribableID != 1 || first.ContentEncoding == nil || *first.ContentEncoding != "aes128gcm" {
		t.Errorf("created = %+v", first)
	}
	if !webpush.OwnsPushSubscription(alice, first) || webpush.OwnsPushSubscription(bob, first) || webpush.OwnsPushSubscription(&Team{ID: 1}, first) {
		t.Error("OwnsPushSubscription")
	}

	// Same owner, same endpoint: the keys are updated in place.
	updated := must(webpush.UpdatePushSubscription(ctx, alice, "https://push.example.net/one", "", "", ""))
	if updated.ID != first.ID || updated.PublicKey != nil || updated.AuthToken != nil || updated.ContentEncoding != nil {
		t.Errorf("updated = %+v", updated)
	}
	stored := must(webpush.FindPushSubscription(ctx, "https://push.example.net/one"))
	if stored == nil || stored.ID != first.ID || stored.PublicKey != nil {
		t.Errorf("stored = %+v", stored)
	}

	// Another owner takes the endpoint: the old row goes, a new one is created.
	moved := subscribe(t, ctx, bob, "https://push.example.net/one", b, "")
	if moved.ID == first.ID || !webpush.OwnsPushSubscription(bob, moved) {
		t.Errorf("moved = %+v", moved)
	}
	if subs := must(webpush.PushSubscriptions(ctx, alice)); len(subs) != 0 {
		t.Errorf("alice still has %d subscriptions", len(subs))
	}

	subscribe(t, ctx, alice, "https://push.example.net/two", b, "")
	subscribe(t, ctx, alice, "https://push.example.net/three", b, "")
	subs := must(webpush.PushSubscriptions(ctx, alice))
	if len(subs) != 2 || subs[0].Endpoint != "https://push.example.net/two" || subs[0].CreatedAt.IsZero() {
		t.Errorf("subscriptions = %+v", subs)
	}
	if sub := subs[0].Subscription(); sub.Endpoint != subs[0].Endpoint || sub.P256DH == "" || sub.Auth == "" || sub.Encoding() != core.AES128GCM {
		t.Errorf("core subscription = %+v", sub)
	}

	// Delete only touches the owner's rows.
	if err := webpush.DeletePushSubscription(ctx, bob, "https://push.example.net/two"); err != nil {
		t.Fatal(err)
	}
	if err := webpush.DeletePushSubscription(ctx, alice, "https://push.example.net/two"); err != nil {
		t.Fatal(err)
	}
	if subs := must(webpush.PushSubscriptions(ctx, alice)); len(subs) != 1 || subs[0].Endpoint != "https://push.example.net/three" {
		t.Errorf("after delete = %+v", subs)
	}
	if missing := must(webpush.FindPushSubscription(ctx, "https://push.example.net/two")); missing != nil {
		t.Error("the deleted subscription is still found")
	}

	// Validation.
	if _, err := webpush.UpdatePushSubscription(ctx, alice, "not a url", "", "", ""); !errors.Is(err, webpush.ErrInvalidSubscription) {
		t.Errorf("bad endpoint: %v", err)
	}
	if _, err := webpush.UpdatePushSubscription(ctx, alice, "https://push.example.net/x", "", "", "br"); !errors.Is(err, webpush.ErrUnsupportedEncoding) {
		t.Errorf("bad encoding: %v", err)
	}
	if _, err := webpush.UpdatePushSubscription(ctx, &User{}, "https://push.example.net/x", "", "", ""); !errors.Is(err, webpush.ErrUnsupportedKey) {
		t.Errorf("unsaved model: %v", err)
	}
	if (&User{}).WebPushRoute() != (webpush.Route{}) {
		t.Error("an unsaved model must have the zero route")
	}
}

func TestChannelSendsToEverySubscriptionAndCleansUp(t *testing.T) {
	service := newPushService(t, map[string]int{"/expired": 410, "/gone": 404, "/broken": 500})
	client := newApp(t, vapidEnv(t))
	ctx := client.Context()
	events := eventtest.New(client)

	alice, bob := &User{ID: 1}, &User{ID: 2}
	browsers := map[string]*browser{}
	for _, path := range []string{"/ok", "/expired", "/gone", "/broken"} {
		browsers[path] = newBrowser(t)
		subscribe(t, ctx, alice, service.URL+path, browsers[path], "")
	}
	subscribe(t, ctx, bob, service.URL+"/bob", newBrowser(t), "")

	if err := notification.Send(ctx, accountApproved{}, alice); err != nil {
		t.Fatalf("one failing subscription must not fail the send: %v", err)
	}

	hits := service.received()
	if len(hits) != 4 {
		t.Fatalf("%d requests, want 4 (bob's subscription must not be used)", len(hits))
	}
	ok := hits["/ok"]
	if got := browsers["/ok"].decrypt(t, ok.Body); got != `{"title":"Approved!","actions":[{"title":"View account","action":"view_account"}],"body":"Your account was approved!","icon":"/approved-icon.png"}` {
		t.Errorf("payload = %s", got)
	}
	if ok.Header.Get("Ttl") != "1000" || !strings.HasPrefix(ok.Header.Get("Authorization"), "vapid t=") || ok.Header.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("headers = %v", ok.Header)
	}

	// Expired subscriptions (404, 410) are deleted; a server error is kept.
	var left []string
	for _, sub := range must(webpush.PushSubscriptions(ctx, alice)) {
		left = append(left, strings.TrimPrefix(sub.Endpoint, service.URL))
	}
	if strings.Join(left, ",") != "/ok,/broken" {
		t.Errorf("subscriptions left = %v", left)
	}

	events.AssertDispatchedTimes[webpush.NotificationSent](1)
	events.AssertDispatchedTimes[webpush.NotificationFailed](3)
	events.AssertDispatched(func(e webpush.NotificationSent) bool {
		_, isMessage := e.Message.(webpush.Message)
		return e.Channel == "webpush" && e.Subscription.Endpoint == service.URL+"/ok" && e.Report.Status == 201 && isMessage
	})
	events.AssertDispatched(func(e webpush.NotificationFailed) bool {
		return e.Subscription.Endpoint == service.URL+"/expired" && e.Report.Expired() && errors.Is(e.Report.Err, webpush.ErrExpired)
	})
	events.AssertDispatched(func(e webpush.NotificationFailed) bool {
		var apiErr *webpush.APIError
		return e.Subscription.Endpoint == service.URL+"/broken" && !e.Report.Expired() && errors.As(e.Report.Err, &apiErr) && apiErr.Status == 500
	})
}

func TestDeclarativeChannel(t *testing.T) {
	service := newPushService(t, nil)
	client := newApp(t, vapidEnv(t))
	ctx := client.Context()
	b := newBrowser(t)
	user := &User{ID: 7}
	subscribe(t, ctx, user, service.URL+"/d", b, "")

	if err := notification.Send(ctx, declarativeApproved{}, user); err != nil {
		t.Fatal(err)
	}
	hit := service.received()["/d"]
	var payload map[string]any
	if err := json.Unmarshal([]byte(b.decrypt(t, hit.Body)), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["web_push"] != float64(8030) || payload["notification"].(map[string]any)["navigate"] != "https://myapp.com" {
		t.Errorf("payload = %v", payload)
	}
	if hit.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", hit.Header.Get("Content-Type"))
	}
}

type invalidDeclarative struct{}

func (invalidDeclarative) Messages(context.Context, *User) (notification.Messages, error) {
	return notification.Messages{Channels: []any{webpush.NewDeclarativeMessage().WithTitle("No navigate")}}, nil
}

func TestInvalidMessagesFailWhereTheNotificationIsBuilt(t *testing.T) {
	client := newApp(t, vapidEnv(t))
	if err := notification.Send(client.Context(), invalidDeclarative{}, &User{ID: 1}); !errors.Is(err, webpush.ErrNavigateRequired) {
		t.Errorf("error = %v", err)
	}
}

func TestLegacyEncodingIsSentAsAES128GCM(t *testing.T) {
	service := newPushService(t, nil)
	client := newApp(t, vapidEnv(t))
	ctx := client.Context()
	events := eventtest.New(client)
	user := &User{ID: 1}
	b := newBrowser(t)
	subscribe(t, ctx, user, service.URL+"/legacy", b, "aesgcm")

	if err := notification.Send(ctx, accountApproved{}, user); err != nil {
		t.Fatal(err)
	}
	hit, ok := service.received()["/legacy"]
	if !ok {
		t.Fatal("the aesgcm subscription was not sent to")
	}
	if hit.Header.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("Content-Encoding = %q", hit.Header.Get("Content-Encoding"))
	}
	if got := b.decrypt(t, hit.Body); !strings.HasPrefix(got, `{"title":"Approved!"`) {
		t.Errorf("payload = %s", got)
	}
	events.AssertDispatchedTimes[webpush.NotificationSent](1)
	events.AssertNotDispatched[webpush.NotificationFailed]()

	subs := must(webpush.PushSubscriptions(ctx, user))
	if len(subs) != 1 || subs[0].ContentEncoding == nil || *subs[0].ContentEncoding != "aesgcm" {
		t.Errorf("the stored content_encoding must stay aesgcm: %+v", subs)
	}
}

type onDemand struct{}

func (onDemand) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{webpush.NewMessage().WithTitle("Hello team")}}, nil
}

func TestOnDemandRouteAndQueuedRoundTrip(t *testing.T) {
	service := newPushService(t, nil)
	client := newApp(t, vapidEnv(t))
	ctx := client.Context()
	team := &Team{ID: 3}
	key, token := newBrowser(t).keys()
	must(webpush.UpdatePushSubscription(ctx, team, service.URL+"/team", key, token, ""))

	route := team.WebPushRoute()
	if route != (webpush.Route{Type: "team", ID: 3}) {
		t.Fatalf("route = %+v", route)
	}
	raw, _ := json.Marshal(route)
	var back webpush.Route
	if err := json.Unmarshal(raw, &back); err != nil || back != route {
		t.Errorf("route round trip: %s", raw)
	}

	if err := notification.Send(ctx, onDemand{}, notification.Routes{webpush.ChannelName: route}); err != nil {
		t.Fatal(err)
	}
	if _, ok := service.received()["/team"]; !ok {
		t.Error("the on-demand route was not sent to")
	}
}

func TestVAPIDCommandShowsKeys(t *testing.T) {
	client := newApp(t, nil)
	envFile := webpush.From(client.Context()).Config().EnvFile

	client.Command("webpush:vapid --show").AssertSuccessful().
		AssertOutputContains("VAPID_PUBLIC_KEY=").AssertOutputContains("VAPID_PRIVATE_KEY=")
	if _, err := os.Stat(envFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("--show must not write .env")
	}
}

func TestVAPIDCommandWritesTheEnvFile(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("APP_NAME=Demo\nVAPID_PUBLIC_KEY=\nDB_CONNECTION=sqlite"), 0o640); err != nil {
		t.Fatal(err)
	}
	client := newApp(t, map[string]string{"APP_BASE_PATH": dir})

	client.Command("webpush:vapid").AssertSuccessful().AssertErrorOutputContains("VAPID keys set successfully.").AssertOutputContains("applicationServerKey")

	written, _ := os.ReadFile(envFile)
	lines := strings.Split(strings.TrimSpace(string(written)), "\n")
	values := map[string]string{}
	for _, line := range lines {
		name, value, _ := strings.Cut(line, "=")
		values[name] = value
	}
	if len(lines) != 4 || values["APP_NAME"] != "Demo" || values["DB_CONNECTION"] != "sqlite" {
		t.Errorf(".env = %q", written)
	}
	if _, err := core.LoadVAPIDKeys(values["VAPID_PUBLIC_KEY"], values["VAPID_PRIVATE_KEY"]); err != nil {
		t.Errorf("the written keys do not load: %v", err)
	}
	if info, _ := os.Stat(envFile); info.Mode().Perm() != 0o640 {
		t.Errorf("mode changed to %v", info.Mode().Perm())
	}

	// Keys are set now: refuse without --force, replace with it.
	client.Command("webpush:vapid").AssertFailed().AssertErrorOutputContains("--force")
	unchanged, _ := os.ReadFile(envFile)
	if !bytes.Equal(unchanged, written) {
		t.Error("the refused run changed .env")
	}
	client.Command("webpush:vapid --force").AssertSuccessful()
	replaced, _ := os.ReadFile(envFile)
	if bytes.Equal(replaced, written) || strings.Count(string(replaced), "VAPID_PUBLIC_KEY=") != 1 {
		t.Errorf("--force did not replace the keys: %q", replaced)
	}
}

func TestVAPIDCommandRefusesWhenTheEnvironmentHasKeys(t *testing.T) {
	client := newApp(t, vapidEnv(t))
	client.Command("webpush:vapid").AssertFailed()
}
