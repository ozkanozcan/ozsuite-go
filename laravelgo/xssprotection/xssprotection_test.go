package xssprotection_test

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/xssprotection"
)

const script = "test<script>script</script>"

// harness is an application with the package and a few routes that echo the
// input they receive.
type harness struct {
	*laraveltest.Client
	calls *atomic.Int32
}

func echo(calls *atomic.Int32) web.Handler {
	return func(r *web.Request) *web.Response {
		calls.Add(1)
		var body map[string]any
		if err := r.BindInto(&body); err != nil {
			return web.Fail(err)
		}
		var query struct {
			Q string `json:"q"`
		}
		if err := r.QueryInto(&query); err != nil {
			return web.Fail(err)
		}
		if body == nil {
			body = map[string]any{}
		}
		body["query_q"] = query.Q

		return web.JSON(body)
	}
}

func newApp(t *testing.T, vars map[string]string, configure ...func(*xssprotection.Config)) harness {
	t.Helper()

	calls := &atomic.Int32{}
	handler := echo(calls)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{xssprotection.New(configure...)},
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post("/clean", handler).Middleware(xssprotection.CleanInput{})
				route.Get("/clean", handler).Middleware(xssprotection.CleanInput{})
				route.Post("/except", handler).Middleware(xssprotection.CleanInput{Except: []string{"allow", "nested.allowed", "rows.*.html"}})
				route.Post("/admin/clean", handler).Middleware(xssprotection.CleanInput{})
				route.Post("/named", handler).Name("reports.clean").Middleware(xssprotection.CleanInput{})
				route.Post("/plain", handler)
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/global", handler)
			},
		},
	}, laraveltest.Env(vars))

	return harness{Client: client, calls: calls}
}

func decode(t *testing.T, body string) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}

	return out
}

func TestCompletelyReplacesMaliciousInputByDefault(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	res := app.PostJSON("/clean?q="+url.QueryEscape(script), map[string]any{
		"key":      script,
		"fine":     "hello <b>world</b>",
		"amp":      "Tom & Jerry <3 1 < 2",
		"yes":      true,
		"no":       false,
		"one":      1,
		"pi":       3.14,
		"null":     nil,
		"nested":   map[string]any{"key": script, "other": "ok"},
		"list":     []any{"ok", script, map[string]any{"deep": script}},
		"password": `<secret>&"pw"`,
	}).AssertOK()

	got := decode(t, res.Body)
	if got["key"] != nil || got["query_q"] != "" {
		t.Errorf("malicious values were kept: %v", got)
	}
	if got["fine"] != "hello <b>world</b>" || got["amp"] != "Tom & Jerry <3 1 < 2" {
		t.Errorf("harmless values changed: %v", got)
	}
	if got["yes"] != true || got["no"] != false || got["one"] != float64(1) || got["pi"] != 3.14 || got["null"] != nil {
		t.Errorf("non string values changed: %v", got)
	}
	nested := got["nested"].(map[string]any)
	if nested["key"] != nil || nested["other"] != "ok" {
		t.Errorf("nested: %v", nested)
	}
	list := got["list"].([]any)
	if list[0] != "ok" || list[1] != nil || list[2].(map[string]any)["deep"] != nil {
		t.Errorf("list: %v", list)
	}
	// Nothing is special about password fields: skip them with SkipKeys.
	if got["password"] != nil {
		t.Errorf("password: %v", got["password"])
	}
}

func TestPartialReplacement(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_COMPLETELY_REPLACE": "false"})
	got := decode(t, app.PostJSON("/clean?q="+url.QueryEscape(script), map[string]any{"key": script}).AssertOK().Body)
	if got["key"] != "test" || got["query_q"] != "test" {
		t.Errorf("got %v", got)
	}
}

func TestFormInputIsCleaned(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	got := decode(t, app.Post("/clean", url.Values{"key": {script}, "ok": {"fine"}, "user[bio]": {script}}).AssertOK().Body)
	if got["key"] != nil || got["ok"] != "fine" || got["user"].(map[string]any)["bio"] != nil {
		t.Errorf("got %v", got)
	}
}

func TestGetQueryIsCleaned(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	got := decode(t, app.Get("/clean?q="+url.QueryEscape(`<img src=x onerror=alert(1)>`)).AssertOK().Body)
	if got["query_q"] != "" {
		t.Errorf("got %v", got)
	}
}

func TestBladeEchoes(t *testing.T) {
	t.Parallel()

	input := map[string]any{"key": "test", "a": "{{ $test }}", "b": "{!! $test !!}", "c": "{{{ $test }}}", "d": "d{{ $test }}", "e": "e{!! $test !!}", "f": "f{{{ $test }}}"}

	partial := newApp(t, map[string]string{"XSS_PROTECTION_COMPLETELY_REPLACE": "false"})
	got := decode(t, partial.PostJSON("/clean", input).AssertOK().Body)
	want := map[string]any{"key": "test", "a": "", "b": "", "c": "", "d": "d", "e": "e", "f": "f", "query_q": ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}

	allowed := newApp(t, map[string]string{"XSS_PROTECTION_ALLOW_BLADE_ECHOES": "true"})
	got = decode(t, allowed.PostJSON("/clean", input).AssertOK().Body)
	if got["a"] != "{{ $test }}" || got["f"] != "f{{{ $test }}}" {
		t.Errorf("allowed echoes were removed: %v", got)
	}

	complete := newApp(t, nil)
	got = decode(t, complete.PostJSON("/clean", input).AssertOK().Body)
	if got["a"] != nil || got["d"] != nil || got["key"] != "test" {
		t.Errorf("default: %v", got)
	}
}

func TestTerminate(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_TERMINATE": "true"})
	app.PostJSON("/clean", map[string]any{"key": script}).AssertStatus(403)
	app.Post("/clean", url.Values{"key": {script}}).AssertStatus(403)
	app.Get("/clean?q=" + url.QueryEscape(script)).AssertStatus(403)
	if app.calls.Load() != 0 {
		t.Errorf("the handler ran %d times", app.calls.Load())
	}

	res := app.PostJSON("/clean", map[string]any{"key": "fine"}).AssertOK()
	if decode(t, res.Body)["key"] != "fine" || app.calls.Load() != 1 {
		t.Errorf("clean request: %v", res.Body)
	}

	var web403 *web.Error
	res = app.PostJSON("/clean", map[string]any{"key": script})
	if !errors.As(res.Cause, &web403) || web403.Message != xssprotection.MaliciousInputMessage {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestDispatchEvent(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_DISPATCH_EVENT": "true"})
	events := eventtest.New(app.Client)

	app.PostJSON("/clean", map[string]any{"fine": "ok"}).AssertOK()
	events.AssertNotDispatched[xssprotection.MaliciousInputFound]()

	app.PostJSON("/clean?q="+url.QueryEscape(script), map[string]any{
		"key": script, "nested": map[string]any{"b": script}, "list": []any{"ok", script}, "ok": "fine",
	}).AssertOK()

	got := events.Dispatched[xssprotection.MaliciousInputFound]()
	if len(got) != 1 {
		t.Fatalf("dispatched %d events", len(got))
	}
	want := []string{"key", "list.1", "nested.b", "q"}
	if !reflect.DeepEqual(got[0].SanitizedKeys, want) {
		t.Errorf("keys = %v, want %v", got[0].SanitizedKeys, want)
	}
	if got[0].Original["key"] != script || got[0].Original["q"] != script || got[0].Original["nested.b"] != script || len(got[0].Original) != 4 {
		t.Errorf("originals = %v", got[0].Original)
	}
	if got[0].Request == nil || got[0].Request.URL.Path != "/clean" {
		t.Errorf("request = %v", got[0].Request)
	}
	if app.calls.Load() != 2 {
		t.Errorf("handler calls = %d", app.calls.Load())
	}
}

func TestEventIsDispatchedBeforeTerminating(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_DISPATCH_EVENT": "true", "XSS_PROTECTION_TERMINATE": "true"})
	events := eventtest.New(app.Client)

	app.PostJSON("/clean", map[string]any{"key": script}).AssertStatus(403)
	events.AssertDispatchedTimes[xssprotection.MaliciousInputFound](1)
	if app.calls.Load() != 0 {
		t.Error("the handler ran")
	}
}

func TestUploadIsReportedInTheEvent(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_DISPATCH_EVENT": "true", "XSS_PROTECTION_ALLOW_FILE_UPLOADS": "false"})
	events := eventtest.New(app.Client)

	app.Upload("/clean", nil, webtest.FakeFile("avatar", "a.bin", 1)).AssertStatus(403)
	got := events.Dispatched[xssprotection.MaliciousInputFound]()
	if len(got) != 1 || !reflect.DeepEqual(got[0].SanitizedKeys, []string{"avatar"}) || got[0].Original["avatar"] != "a.bin" {
		t.Errorf("events = %+v", got)
	}
}

func TestSkipWhenAndSkipPathsAndRoutes(t *testing.T) {
	t.Parallel()

	skipHeader := func(cfg *xssprotection.Config) {
		cfg.SkipWhen(func(r *web.Request) bool { return r.Header.Get("X-Skip") == "1" })
		cfg.SkipWhen(nil)
	}
	app := newApp(t, map[string]string{
		"XSS_PROTECTION_SKIP_PATHS":  "admin/*",
		"XSS_PROTECTION_SKIP_ROUTES": "reports.*",
	}, skipHeader)

	body := map[string]any{"key": script}
	if got := decode(t, app.PostJSON("/clean", body).AssertOK().Body); got["key"] != nil {
		t.Errorf("not skipped: %v", got)
	}
	if got := decode(t, app.WithHeader("X-Skip", "1").PostJSON("/clean", body).AssertOK().Body); got["key"] != script {
		t.Errorf("SkipWhen: %v", got)
	}
	if got := decode(t, app.PostJSON("/admin/clean", body).AssertOK().Body); got["key"] != script {
		t.Errorf("SkipPaths: %v", got)
	}
	if got := decode(t, app.PostJSON("/named", body).AssertOK().Body); got["key"] != script {
		t.Errorf("SkipRoutes: %v", got)
	}
}

func TestSkipKeys(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_SKIP_KEYS": "password, profile.*"}, func(cfg *xssprotection.Config) {
		cfg.SkipKeyWhen(func(key string, value any, r *web.Request) bool {
			return r != nil && value == script && key == "callback"
		})
		cfg.SkipKeyWhen(nil)
	})

	got := decode(t, app.PostJSON("/clean", map[string]any{
		"key":      script,
		"password": script,
		"profile":  map[string]any{"bio": script},
		"callback": script,
		"other":    map[string]any{"callback": script},
	}).AssertOK().Body)
	if got["key"] != nil {
		t.Errorf("key: %v", got["key"])
	}
	if got["password"] != script || got["profile"].(map[string]any)["bio"] != script || got["callback"] != script {
		t.Errorf("skipped keys were cleaned: %v", got)
	}
	if got["other"].(map[string]any)["callback"] != nil {
		t.Errorf("nested callback key is another key: %v", got["other"])
	}
}

func TestExceptOnTheMiddleware(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	got := decode(t, app.PostJSON("/except", map[string]any{
		"key":    script,
		"allow":  script,
		"nested": map[string]any{"key": script, "allowed": script},
		"rows":   []any{map[string]any{"html": script, "text": script}},
	}).AssertOK().Body)

	if got["key"] != nil || got["nested"].(map[string]any)["key"] != nil || got["rows"].([]any)[0].(map[string]any)["text"] != nil {
		t.Errorf("not cleaned: %v", got)
	}
	if got["allow"] != script || got["nested"].(map[string]any)["allowed"] != script || got["rows"].([]any)[0].(map[string]any)["html"] != script {
		t.Errorf("excepted keys were cleaned: %v", got)
	}
}

func TestFileUploadsAllowedByDefault(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	app.Upload("/clean", url.Values{"key": {"fine"}}, webtest.FakeFile("avatar", "a.bin", 4)).AssertOK()
}

func TestFileUploadsCanBeDisallowed(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_ALLOW_FILE_UPLOADS": "false"})
	app.Upload("/clean", url.Values{"key": {"fine"}}, webtest.FakeFile("avatar", "a.bin", 4)).AssertStatus(403)
	if app.calls.Load() != 0 {
		t.Error("the handler ran")
	}

	// A multipart form without files is fine, and so is a file input left empty.
	app.Upload("/clean", url.Values{"key": {"fine"}}).AssertOK()
	app.Upload("/clean", url.Values{"key": {"fine"}}, webtest.File{Field: "avatar", Name: "", Content: nil}).AssertOK()
	app.PostJSON("/clean", map[string]any{"key": "fine"}).AssertOK()
}

func TestGlobalAddsTheMiddlewareToTheStacks(t *testing.T) {
	t.Parallel()

	off := newApp(t, nil)
	if got := decode(t, off.PostJSON("/api/global", map[string]any{"key": script}).AssertOK().Body); got["key"] != script {
		t.Errorf("without Global: %v", got)
	}

	on := newApp(t, map[string]string{"XSS_PROTECTION_GLOBAL": "true"})
	if got := decode(t, on.PostJSON("/api/global", map[string]any{"key": script}).AssertOK().Body); got["key"] != nil {
		t.Errorf("with Global: %v", got)
	}
}

func TestUnprotectedRouteIsNotTouched(t *testing.T) {
	t.Parallel()

	app := newApp(t, nil)
	if got := decode(t, app.PostJSON("/plain", map[string]any{"key": script}).AssertOK().Body); got["key"] != script {
		t.Errorf("got %v", got)
	}
}

func TestProfileEvilTagsAndAttributes(t *testing.T) {
	t.Parallel()

	text := newApp(t, map[string]string{"XSS_PROTECTION_PROFILE": "text", "XSS_PROTECTION_COMPLETELY_REPLACE": "false"})
	if got := decode(t, text.PostJSON("/clean", map[string]any{"key": "<b>bold</b>"}).AssertOK().Body); got["key"] != "bold" {
		t.Errorf("text profile: %v", got)
	}

	evil := newApp(t, map[string]string{
		"XSS_PROTECTION_EVIL_TAGS":          "b",
		"XSS_PROTECTION_EVIL_ATTRIBUTES":    "title",
		"XSS_PROTECTION_COMPLETELY_REPLACE": "false",
	})
	got := decode(t, evil.PostJSON("/clean", map[string]any{"a": "<b>x</b>", "b": `<p title="t">x</p>`, "c": "<i>x</i>"}).AssertOK().Body)
	if got["a"] != "x" || got["b"] != "<p>x</p>" || got["c"] != "<i>x</i>" {
		t.Errorf("got %v", got)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_TERMINATE": "true"}, func(cfg *xssprotection.Config) {
		cfg.Terminate = false
		cfg.BladeEchoTags = [][2]string{{"[[", "]]"}}
	})
	got := decode(t, app.PostJSON("/clean", map[string]any{"a": script, "b": "x[[ y ]]", "c": "{{ y }}"}).AssertOK().Body)
	if got["a"] != nil || got["b"] != nil || got["c"] != "{{ y }}" {
		t.Errorf("got %v", got)
	}
}

func TestRegisterRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	for name, vars := range map[string]map[string]string{
		"unknown profile": {"XSS_PROTECTION_PROFILE": "nope"},
		"peek bytes":      {"XSS_PROTECTION_UPLOAD_PEEK_BYTES": "0"},
		"bad bool":        {"XSS_PROTECTION_TERMINATE": "maybe"},
	} {
		_, err := laravel.New(laravel.Options{Packages: []laravel.Package{xssprotection.New()}, Env: config.NewEnv(vars)})
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{xssprotection.New()}, Env: config.NewEnv(map[string]string{"XSS_PROTECTION_PROFILE": "nope"})})
	if !errors.Is(err, xssprotection.ErrInvalidConfig) {
		t.Errorf("err = %v", err)
	}
}

func TestHelpersUseTheApplicationSettings(t *testing.T) {
	t.Parallel()

	app := newApp(t, map[string]string{"XSS_PROTECTION_COMPLETELY_REPLACE": "false"})
	ctx := app.Context()

	if out, found := xssprotection.Clean(ctx, script); !found || out != "test" {
		t.Errorf("Clean = %q, %v", out, found)
	}
	out, res := xssprotection.CleanMap(ctx, map[string]any{"a": script, "b": "ok"})
	if out["a"] != "test" || out["b"] != "ok" || !reflect.DeepEqual(res.Keys, []string{"a"}) {
		t.Errorf("CleanMap = %v, %v", out, res)
	}
	if xssprotection.From(ctx).CompletelyReplaces() {
		t.Error("From should carry the settings")
	}
	if !xssprotection.KeyMatches("a.*", "a.1") || len(xssprotection.DefaultBladeEchoTags()) != 3 {
		t.Error("re-exports")
	}
}

func TestPackageAccessors(t *testing.T) {
	t.Parallel()

	p := xssprotection.New()
	if p.Protector() != nil || !reflect.DeepEqual(p.Config(), xssprotection.Config{}) {
		t.Error("before Register")
	}
	if _, err := laravel.New(laravel.Options{Packages: []laravel.Package{p}, Env: config.NewEnv(nil)}); err != nil {
		t.Fatal(err)
	}
	cfg := p.Config()
	if p.Protector() == nil || !cfg.AllowFileUploads || !cfg.CompletelyReplace || cfg.Terminate || cfg.UploadPeekBytes != xssprotection.DefaultUploadPeekBytes {
		t.Errorf("after Register: %+v", cfg)
	}
}
