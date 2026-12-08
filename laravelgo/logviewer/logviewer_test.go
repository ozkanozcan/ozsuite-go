package logviewer_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/logviewer"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const (
	classic = "[2026-12-03 10:00:00] local.ERROR: classic failure <b>bold</b>\n#0 /app/main.php(1): run()\n[2026-12-03 10:00:01] local.INFO: classic ok\n"
	slogTxt = "time=2026-12-03T10:00:00.000+01:00 level=ERROR msg=\"slog failure\" order=42\ntime=2026-12-03T10:00:01.000+01:00 level=INFO msg=\"slog ok\"\n"
	jsonLog = "{\"time\":\"2026-12-03T10:00:00Z\",\"level\":\"warning\",\"message\":\"json warning\",\"context\":{\"user\":7}}\n"
)

func logs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"laravel-2026-12-01.log": classic,
		"laravel-2026-12-02.log": slogTxt,
		"laravel-2026-12-03.log": jsonLog,
		"worker/jobs.log":        classic,
		"notes.txt":              "keep me",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func app(t *testing.T, dir string, env map[string]string, configure ...func(*logviewer.Config)) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{"LOGVIEWER_STORAGE_PATH": dir}
	for k, v := range env {
		vars[k] = v
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{logviewer.New(configure...)},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/", func(*web.Request) *web.Response { return web.Text("home") })
		}},
	}, laraveltest.Env(vars)).WithoutRedirects()
}

// build creates an application without the test helper, so the application's
// own logger (and its daily channel) is in use and startup errors are returned.
func build(vars map[string]string, configure ...func(*logviewer.Config)) (*laravel.App, error) {
	env := map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SESSION_DRIVER": "memory", "CACHE_STORE": "memory",
		"QUEUE_CONNECTION": "sync", "MAIL_MAILER": "log", "BROADCAST_CONNECTION": "discard", "FEATURE_STORE": "memory",
		"WORKFLOW_STORE": "memory", "SMS_SENDER": "log", "OTEL_SDK_DISABLED": "true", "BCRYPT_ROUNDS": "4",
	}
	for k, v := range vars {
		env[k] = v
	}
	e := config.NewEnv(env)

	return laravel.New(laravel.Options{Packages: []laravel.Package{logviewer.New(configure...)}, Env: e, Config: config.FromEnv(e)})
}

func exists(t *testing.T, dir, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))

	return err == nil
}

func TestIndexListsFilesAndShowsNewest(t *testing.T) {
	c := app(t, logs(t), nil)
	res := c.Get("/log-viewer").AssertStatus(200).
		AssertHeader("Cache-Control", "no-store").
		AssertSee("laravel-2026-12-03.log").AssertSee("laravel-2026-12-02.log").AssertSee("worker").
		AssertSee("json warning").AssertSee(`context={"user":7}`)
	res.AssertDontSee("notes.txt").AssertDontSee("Clean").AssertDontSee("Delete").AssertSee("Download")
	if !strings.Contains(res.Header.Get("X-Robots-Tag"), "noindex") {
		t.Error("X-Robots-Tag")
	}
	home := c.Get("/").AssertStatus(200)
	home.AssertDontSee("log")
}

func TestShowsEachFormat(t *testing.T) {
	c := app(t, logs(t), nil)
	c.Get("/log-viewer?file=laravel-2026-12-01.log").AssertStatus(200).
		AssertSee("classic failure &lt;b&gt;bold&lt;/b&gt;").
		AssertSee("/app/main.php(1)").AssertSee("local")
	if body := c.Get("/log-viewer?file=laravel-2026-12-01.log").Body; strings.Contains(body, "<b>bold</b>") {
		t.Error("log text must be escaped")
	}
	c.Get("/log-viewer?file=laravel-2026-12-02.log").AssertStatus(200).
		AssertSee("slog failure").AssertSee("order=42").AssertSee("2026-12-03 10:00:00")
	c.Get("/log-viewer?file=worker%2Fjobs.log").AssertStatus(200).AssertSee("classic ok")
}

func TestFilterSearchAndPaging(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 7; i++ {
		level := "INFO"
		if i%3 == 0 {
			level = "ERROR"
		}
		sb.WriteString("[2026-12-03 10:00:0" + string(rune('0'+i)) + "] local." + level + ": entry-" + string(rune('a'+i)) + "\n")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.log"), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	c := app(t, dir, map[string]string{"LOGVIEWER_PER_PAGE": "3"})

	c.Get("/log-viewer").AssertStatus(200).AssertSee("entry-g").AssertSee("entry-e").AssertDontSee("entry-d").AssertSee("1-3 of 7").AssertSee("Older")
	c.Get("/log-viewer?file=a.log&page=3").AssertStatus(200).AssertSee("entry-a").AssertDontSee("entry-b").AssertSee("7-7 of 7")
	c.Get("/log-viewer?file=a.log&page=999").AssertStatus(200).AssertSee("7-7 of 7")
	c.Get("/log-viewer?file=a.log&level=error").AssertStatus(200).AssertSee("entry-g").AssertSee("entry-d").AssertSee("entry-a").AssertDontSee("entry-b")
	c.Get("/log-viewer?file=a.log&q=ENTRY-C").AssertStatus(200).AssertSee("entry-c").AssertSee("1-1 of 1").AssertDontSee("entry-d")
}

func TestJSON(t *testing.T) {
	c := app(t, logs(t), nil)
	c.GetJSON("/log-viewer?file=laravel-2026-12-02.log").AssertStatus(200).
		AssertJSONPath("current_file", "laravel-2026-12-02.log").
		AssertJSONPath("total", 2).
		AssertJSONPath("logs.0.level", "info").
		AssertJSONPath("logs.1.text", "slog failure").
		AssertJSONPath("logs.1.extra", "order=42").
		AssertJSONPath("logs.1.level_class", "danger").
		AssertJSONCount("files", 4)
}

func TestFileErrors(t *testing.T) {
	c := app(t, logs(t), nil)
	for _, file := range []string{"..%2Fsecret.log", "missing.log", "notes.txt", "%2Fetc%2Fpasswd", "worker"} {
		c.Get("/log-viewer?file=" + file).AssertStatus(404)
		c.Get("/log-viewer/download?file=" + file).AssertStatus(404)
	}
	c.Get("/log-viewer/download").AssertStatus(404)
}

func TestTooLargeFile(t *testing.T) {
	c := app(t, logs(t), map[string]string{"LOGVIEWER_MAX_FILE_SIZE": "20"})
	c.Get("/log-viewer?file=laravel-2026-12-01.log").AssertStatus(200).AssertSee("is not shown").AssertSee("Download it")
	c.Get("/log-viewer/download?file=laravel-2026-12-01.log").AssertStatus(200).AssertSee("classic failure")
}

func TestDownload(t *testing.T) {
	c := app(t, logs(t), nil)
	c.Get("/log-viewer/download?file=laravel-2026-12-03.log").AssertStatus(200).
		AssertHeaderContains("Content-Disposition", "attachment").
		AssertHeaderContains("Content-Disposition", "laravel-2026-12-03.log").
		AssertHeader("Cache-Control", "no-store").
		AssertSee("json warning")
	c.Get("/log-viewer/download?file=worker%2Fjobs.log").AssertStatus(200).AssertSee("classic ok")

	off := app(t, logs(t), map[string]string{"LOGVIEWER_ALLOW_DOWNLOAD": "false"})
	off.Get("/log-viewer/download?file=laravel-2026-12-03.log").AssertStatus(404)
	off.Get("/log-viewer").AssertStatus(200).AssertDontSee("Download")
}

func TestActionsAreOffByDefault(t *testing.T) {
	dir := logs(t)
	c := app(t, dir, nil)
	for _, p := range []string{"/log-viewer/clean", "/log-viewer/delete", "/log-viewer/delete-all"} {
		c.Post(p, url.Values{"file": {"laravel-2026-12-03.log"}}).AssertStatus(404)
	}
	if !exists(t, dir, "laravel-2026-12-03.log") {
		t.Fatal("file must stay")
	}
}

func TestCleanDeleteActions(t *testing.T) {
	dir := logs(t)
	c := app(t, dir, map[string]string{"LOGVIEWER_ALLOW_CLEAN": "true", "LOGVIEWER_ALLOW_DELETE": "true"})
	c.Get("/log-viewer").AssertSee("Clean").AssertSee("Delete all").AssertSee(`action="/log-viewer/delete"`)

	c.Post("/log-viewer/clean", url.Values{"file": {"laravel-2026-12-03.log"}}).
		AssertStatus(303).AssertRedirect("/log-viewer?file=laravel-2026-12-03.log&status=cleaned")
	if info, err := os.Stat(filepath.Join(dir, "laravel-2026-12-03.log")); err != nil || info.Size() != 0 {
		t.Errorf("clean: %v %v", info, err)
	}
	c.Get("/log-viewer?file=laravel-2026-12-03.log&status=cleaned").AssertSee("The log file was emptied.")
	c.Get("/log-viewer?status=<script>").AssertDontSee("<script>")

	c.Post("/log-viewer/delete", url.Values{"file": {"worker/jobs.log"}}).AssertStatus(303).AssertRedirect("/log-viewer?status=deleted")
	if exists(t, dir, "worker/jobs.log") {
		t.Error("delete")
	}
	c.Post("/log-viewer/delete", url.Values{"file": {"worker/jobs.log"}}).AssertStatus(404)
	c.Post("/log-viewer/delete", url.Values{"file": {"../x.log"}}).AssertStatus(404)
	c.Post("/log-viewer/clean", url.Values{"file": {"notes.txt"}}).AssertStatus(404)
	c.Post("/log-viewer/delete", nil).AssertStatus(404)

	c.Post("/log-viewer/delete-all", nil).AssertStatus(303).AssertRedirect("/log-viewer?status=deleted-all")
	for _, f := range []string{"laravel-2026-12-01.log", "laravel-2026-12-02.log", "laravel-2026-12-03.log"} {
		if exists(t, dir, f) {
			t.Errorf("%s survived delete-all", f)
		}
	}
	if !exists(t, dir, "notes.txt") {
		t.Error("notes.txt must stay")
	}
	c.Get("/log-viewer").AssertStatus(200).AssertSee("LOG_CHANNEL=daily")
}

func TestPostNeedsCSRFProtection(t *testing.T) {
	dir := logs(t)
	c := app(t, dir, map[string]string{"LOGVIEWER_ALLOW_DELETE": "true"}).WithHeader("Sec-Fetch-Site", "cross-site")
	if res := c.Post("/log-viewer/delete", url.Values{"file": {"laravel-2026-12-03.log"}}); res.Status != 403 {
		t.Errorf("status = %d, want 403", res.Status)
	}
	if !exists(t, dir, "laravel-2026-12-03.log") {
		t.Error("a cross-site post must not delete")
	}
}

func TestEnvironmentGuard(t *testing.T) {
	dir := logs(t)
	prod := map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"}

	// Off by default outside local and testing.
	c := app(t, dir, prod)
	c.Get("/log-viewer").AssertStatus(404)
	if logviewer.From(c.Context()) == nil {
		t.Error("the service is still registered")
	}

	// Enabled without a middleware: the application refuses to start.
	if _, err := build(map[string]string{"APP_ENV": "production", "LOGVIEWER_ENABLED": "true", "LOGVIEWER_STORAGE_PATH": dir}); !errors.Is(err, logviewer.ErrUnguarded) {
		t.Errorf("err = %v, want ErrUnguarded", err)
	}
	// Unset in production, it is simply off.
	if _, err := build(map[string]string{"APP_ENV": "production", "LOGVIEWER_STORAGE_PATH": dir}); err != nil {
		t.Errorf("production default: %v", err)
	}

	// With a middleware it runs, and the middleware decides.
	deny := logviewer.Authorize(func(r *web.Request) bool { return r.Header.Get("X-Admin") == "1" })
	g := app(t, dir, map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com", "LOGVIEWER_ENABLED": "true"}, func(c *logviewer.Config) { c.Middleware = []web.Middleware{deny} })
	g.Get("/log-viewer").AssertForbidden()
	g.Get("/log-viewer/download?file=laravel-2026-12-03.log").AssertForbidden()
	g.WithHeader("X-Admin", "1").Get("/log-viewer").AssertStatus(200).AssertSee("json warning")
	app(t, dir, map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com", "LOGVIEWER_ENABLED": "true"}, func(c *logviewer.Config) { c.Middleware = []web.Middleware{logviewer.Authorize(nil)} }).Get("/log-viewer").AssertForbidden()
	app(t, dir, map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com", "LOGVIEWER_ENABLED": "true"}, func(c *logviewer.Config) { c.AllowUnguarded = true }).
		Get("/log-viewer").AssertStatus(200)
}

func TestCustomPathAndSettings(t *testing.T) {
	dir := logs(t)
	pkg := logviewer.New(func(c *logviewer.Config) { c.Title = "Ops logs" })
	c := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}},
		laraveltest.Env(map[string]string{"LOGVIEWER_STORAGE_PATH": dir, "LOGVIEWER_PATH": "ops/logs/", "LOGVIEWER_PATTERN": "*.txt"})).WithoutRedirects()
	c.Get("/ops/logs").AssertStatus(200).AssertSee("Ops logs").AssertSee("notes.txt").AssertDontSee("laravel-2026")
	c.Get("/log-viewer").AssertStatus(404)
	cfg := pkg.Config()
	if cfg.Path != "/ops/logs" || cfg.PerPage != 50 || !cfg.AllowDownload || cfg.AllowClean || cfg.AllowDelete || !cfg.Enabled {
		t.Errorf("config = %+v", cfg)
	}
	if pkg.Viewer() == nil || logviewer.From(c.Context()) != pkg.Viewer() {
		t.Error("From must return the registered viewer")
	}
	if (&logviewer.Package{}).Viewer() != nil || (&logviewer.Package{}).Config().Path != "" {
		t.Error("an unregistered package has nothing")
	}
}

func TestDefaultDirIsStorageLogs(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "storage", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "storage", "logs", "laravel-2026-12-03.log"), []byte(slogTxt), 0o644); err != nil {
		t.Fatal(err)
	}
	c := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{logviewer.New()}},
		laraveltest.Env(map[string]string{"APP_BASE_PATH": base})).WithoutRedirects()
	c.Get("/log-viewer").AssertStatus(200).AssertSee("slog ok")
}

func TestDailyChannelHint(t *testing.T) {
	empty := t.TempDir()
	app(t, empty, nil).Get("/log-viewer").AssertStatus(200).AssertSee("LOG_CHANNEL=daily").AssertSee("stderr")
	daily := app(t, empty, map[string]string{"LOG_CHANNEL": "stderr,daily"}).Get("/log-viewer")
	daily.AssertStatus(200).AssertDontSee("LOG_CHANNEL=daily").AssertSee("No log files were found.")
}

// A real application with LOG_CHANNEL=daily writes storage/logs/laravel-DATE.log
// in the slog text format, and the viewer shows it.
func TestReadsLaravelGoDailyChannel(t *testing.T) {
	base := t.TempDir()
	app, err := build(map[string]string{"APP_BASE_PATH": base, "LOG_CHANNEL": "daily", "LOG_LEVEL": "debug"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

		return rec
	}
	get("/no-such-page-xyz")
	files, _ := filepath.Glob(filepath.Join(base, "storage", "logs", "laravel-*.log"))
	if len(files) != 1 {
		t.Fatalf("daily files = %v", files)
	}
	raw, _ := os.ReadFile(files[0])
	if !strings.Contains(string(raw), "no-such-page-xyz") {
		t.Skipf("this Laravel Go version does not log requests to the daily file: %q", raw)
	}

	rec := get("/log-viewer")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "no-such-page-xyz") || !strings.Contains(rec.Body.String(), `class="badge`) {
		t.Errorf("status %d body %.600s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "LOG_CHANNEL=daily") {
		t.Error("no hint expected when the daily channel is on")
	}
}

func TestRenderOverride(t *testing.T) {
	c := app(t, logs(t), nil, func(cfg *logviewer.Config) {
		cfg.Render = func(r *web.Request, p logviewer.Page) *web.Response {
			return web.Text("custom " + p.Current.Name + " " + p.Title)
		}
	})
	c.Get("/log-viewer").AssertStatus(200).AssertSee("custom laravel-2026-12-03.log Log viewer")
}

func TestInvalidSettings(t *testing.T) {
	dir := logs(t)
	for name, env := range map[string]map[string]string{
		"path":    {"LOGVIEWER_PATH": "/a/{b}"},
		"per":     {"LOGVIEWER_PER_PAGE": "0"},
		"pattern": {"LOGVIEWER_PATTERN": "[a"},
		"number":  {"LOGVIEWER_PER_PAGE": "many"},
	} {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{"LOGVIEWER_STORAGE_PATH": dir}
			for k, v := range env {
				vars[k] = v
			}
			_, err := build(vars)
			if err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
