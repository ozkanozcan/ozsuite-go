package purifier_test

import (
	"context"
	"errors"
	"html/template"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/purifier"
)

// boot builds an application without the test client, so a Register error can
// be inspected instead of failing the test.
func boot(p *purifier.Package, vars map[string]string) error {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{p}, Env: config.NewEnv(vars)})

	return err
}

func app(t *testing.T, vars map[string]string, extra laravel.Options, configure ...func(*purifier.Config)) *laraveltest.Client {
	t.Helper()

	extra.Packages = append(extra.Packages, purifier.New(configure...))

	return laraveltest.New(t, extra, laraveltest.Env(vars))
}

func TestRegisterUsesTheDefaults(t *testing.T) {
	t.Parallel()

	client := app(t, nil, laravel.Options{})
	ctx := client.Context()

	if got := purifier.Clean(ctx, `<p onclick="x()">Hi</p><script>x()</script>`); got != "<p>Hi</p>" {
		t.Errorf("Clean = %q", got)
	}
	if got, err := purifier.CleanWith(ctx, `<a href="https://a.test">x</a>`, "comment"); err != nil || got != `<a href="https://a.test" rel="nofollow noreferrer">x</a>` {
		t.Errorf("CleanWith = %q, %v", got, err)
	}
	if _, err := purifier.CleanWith(ctx, "x", "missing"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("unknown profile: %v", err)
	}

	p := purifier.From(ctx)
	if p.DefaultProfileName() != "default" || len(p.Profiles()) != 5 {
		t.Errorf("default %q profiles %v", p.DefaultProfileName(), p.Profiles())
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{
		"PURIFIER_PROFILE":  "strict",
		"PURIFIER_MODE":     "escape",
		"PURIFIER_NOFOLLOW": "true",
	}, laravel.Options{})
	ctx := client.Context()

	if got := purifier.Clean(ctx, "<b>x</b><blink>y</blink>"); got != "<b>x</b>&lt;blink&gt;y&lt;/blink&gt;" {
		t.Errorf("default profile or mode not applied: %q", got)
	}
	got, _ := purifier.CleanWith(ctx, `<a href="https://a.test">x</a>`, "default")
	if got != `<a href="https://a.test" rel="nofollow noreferrer">x</a>` {
		t.Errorf("PURIFIER_NOFOLLOW not applied: %q", got)
	}

	limited := app(t, map[string]string{"PURIFIER_MAX_LENGTH": "30"}, laravel.Options{}).Context()
	if got, _ := purifier.CleanWith(limited, strings.Repeat("x", 100), "text"); len(got) != 30 {
		t.Errorf("PURIFIER_MAX_LENGTH not applied: %d", len(got))
	}
}

func TestConfigureFunctionsRunAfterTheEnvironment(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"PURIFIER_PROFILE": "strict"}, laravel.Options{}, func(cfg *purifier.Config) {
		cfg.AddProfile("blog", purifier.RichText().AddTags("mark").Classes("code", "language-go"))
		cfg.Profile = "blog"
	})
	ctx := client.Context()

	got := purifier.Clean(ctx, `<mark>m</mark><code class="language-go evil">c</code>`)
	if want := `<mark>m</mark><code class="language-go">c</code>`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestProfilesFromCodeCanUseTheLinkRelOptions(t *testing.T) {
	t.Parallel()

	// The profile is core's type, so its rel builders are available as they
	// are: there is nothing to add to the adapter or to the environment.
	client := app(t, nil, laravel.Options{}, func(cfg *purifier.Config) {
		cfg.AddProfile("site", purifier.Standard().
			ExternalLinkRel("noopener").
			InternalHosts("example.com", "www.example.com").
			KeepRel("nofollow", "ugc", "sponsored"))
		cfg.Profile = "site"
	})
	ctx := client.Context()

	html := `<a href="https://other.test/" rel="UGC me" onclick="x()">a</a>` +
		`<a href="https://WWW.example.com/b" rel="sponsored">b</a><a href="/c">c</a><a href="javascript:x()" rel="ugc">d</a>`
	want := `<a href="https://other.test/" rel="noopener ugc">a</a>` +
		`<a href="https://WWW.example.com/b" rel="sponsored">b</a><a href="/c">c</a>d`

	if got := purifier.Clean(ctx, html); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// Presets and the other profiles are untouched.
	got, err := purifier.CleanWith(ctx, `<a href="https://a.test" rel="ugc">x</a>`, "default")
	if err != nil || got != `<a href="https://a.test" rel="noreferrer">x</a>` {
		t.Errorf("default = %q, %v", got, err)
	}
}

func TestConfigureCanReplaceAPreset(t *testing.T) {
	t.Parallel()

	client := app(t, nil, laravel.Options{}, func(cfg *purifier.Config) {
		cfg.Profiles = nil
		cfg.AddProfile("default", purifier.Text())
	})

	if got := purifier.Clean(client.Context(), "<b>x</b>"); got != "x" {
		t.Errorf("got %q", got)
	}
}

func TestRegisterFailsOnInvalidSettings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		vars map[string]string
		want string
		is   error
	}{
		{"unknown profile", map[string]string{"PURIFIER_PROFILE": "nope"}, "PURIFIER_PROFILE", purifier.ErrUnknownProfile},
		{"bad mode", map[string]string{"PURIFIER_MODE": "sideways"}, "PURIFIER_MODE", purifier.ErrInvalidConfig},
		{"negative length", map[string]string{"PURIFIER_MAX_LENGTH": "-3"}, "negative", purifier.ErrInvalidConfig},
		{"bad bool", map[string]string{"PURIFIER_NOFOLLOW": "maybe"}, "PURIFIER_NOFOLLOW", nil},
		{"bad int", map[string]string{"PURIFIER_MAX_LENGTH": "lots"}, "PURIFIER_MAX_LENGTH", nil},
	}
	for _, c := range cases {
		err := boot(purifier.New(), c.vars)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v", c.name, err)

			continue
		}
		if c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%s: error %v does not match %v", c.name, err, c.is)
		}
	}
}

func TestRegisterCanRunMoreThanOnce(t *testing.T) {
	t.Parallel()

	p := purifier.New()
	if err := boot(p, nil); err != nil {
		t.Fatal(err)
	}
	first := p.Purifier()
	if err := boot(p, map[string]string{"PURIFIER_PROFILE": "strict"}); err != nil {
		t.Fatal(err)
	}
	if first == nil || p.Purifier() == nil || p.Purifier().DefaultProfileName() != "strict" {
		t.Errorf("second Register did not rebuild: %v", p.Purifier())
	}
}

func TestPurifierIsNilBeforeRegister(t *testing.T) {
	t.Parallel()

	if purifier.New().Purifier() != nil {
		t.Error("Purifier before Register must be nil")
	}
}

func TestTypesAndPresetsAreReExported(t *testing.T) {
	t.Parallel()

	var (
		_ purifier.Profile    = purifier.Standard()
		_ *purifier.Purifier  = nil
		_ *purifier.Sanitizer = nil
	)
	for _, p := range []purifier.Profile{purifier.Strict(), purifier.Comment(), purifier.RichText(), purifier.Text(), purifier.Empty()} {
		if _, err := p.Build(); err != nil {
			t.Error(err)
		}
	}
	if m, err := purifier.ParseMode("escape"); err != nil || m != purifier.ModeEscape {
		t.Errorf("ParseMode: %v %v", m, err)
	}
	if p, err := purifier.ParseAllowed("p,a[href]"); err != nil || len(p.AllowedTags()) != 2 {
		t.Errorf("ParseAllowed: %v %v", p.AllowedTags(), err)
	}
	if tg, err := purifier.ParseTarget("blank"); err != nil || tg != purifier.TargetBlank {
		t.Errorf("ParseTarget: %v %v", tg, err)
	}
	if purifier.StructTag != "purify" || purifier.AnyTag != "*" || purifier.TargetKeep == purifier.TargetStrip || purifier.ModeStrip == purifier.ModeEscape {
		t.Error("constants")
	}
	if purifier.DefaultProfile != "default" || purifier.StrictProfile != "strict" || purifier.CommentProfile != "comment" ||
		purifier.RichTextProfile != "rich-text" || purifier.TextProfile != "text" {
		t.Error("profile names")
	}
	var pe *purifier.ProfileError
	var oe *purifier.OptionError
	_, _ = pe, oe
	if purifier.ErrInvalidTarget == nil || purifier.ErrUnsupportedField == nil || purifier.ErrInvalidConfig == nil {
		t.Error("sentinels")
	}
}

type post struct {
	Title string `purify:"text"`
	Body  string `purify:"rich-text"`
	Note  string
}

func TestCleanStructAndValues(t *testing.T) {
	t.Parallel()

	ctx := app(t, nil, laravel.Options{}).Context()

	p := post{Title: "<b>T</b>", Body: `<p onclick="x()">B</p><script>x()</script>`, Note: "<script>n</script>"}
	if err := purifier.CleanStruct(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if p.Title != "T" || p.Body != "<p>B</p>" || p.Note != "<script>n</script>" {
		t.Errorf("post = %+v", p)
	}
	if err := purifier.CleanStruct(ctx, p); !errors.Is(err, purifier.ErrInvalidTarget) {
		t.Errorf("CleanStruct(value): %v", err)
	}

	values := db.Values{"body": "<b>x</b><script>y()</script>", "summary": "<i>s</i><script></script>", "views": 3, "title": "<script>t</script>"}
	if err := purifier.CleanValues(ctx, values, "body", "summary", "views", "missing"); err != nil {
		t.Fatal(err)
	}
	if values["body"] != "<b>x</b>" || values["summary"] != "<i>s</i>" || values["views"] != 3 || values["title"] != "<script>t</script>" {
		t.Errorf("values = %v", values)
	}
	if _, present := values["missing"]; present {
		t.Error("CleanValues added a missing field")
	}

	plain := map[string]any{"a": "<b>x</b>"}
	if err := purifier.CleanValuesWith(ctx, plain, "text", "a"); err != nil || plain["a"] != "x" {
		t.Errorf("CleanValuesWith: %v %v", plain, err)
	}
	before := map[string]any{"a": "<b>x</b>"}
	if err := purifier.CleanValuesWith(ctx, before, "nope", "a"); !errors.Is(err, purifier.ErrUnknownProfile) || before["a"] != "<b>x</b>" {
		t.Errorf("unknown profile: %v %v", err, before)
	}
}

func viewApp(t *testing.T, vars map[string]string, views map[string]string, data any) *laraveltest.Client {
	t.Helper()

	files := fstest.MapFS{}
	for name, body := range views {
		files[name+".html"] = &fstest.MapFile{Data: []byte(body)}
	}

	return app(t, vars, laravel.Options{
		Views: files,
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/page/{view}", func(r *web.Request) *web.Response {
				return web.View(r.PathValue("view"), data)
			})
		}},
	})
}

func TestThePurifyTemplateFunction(t *testing.T) {
	t.Parallel()

	client := viewApp(t, nil, map[string]string{
		"default": `[{{purify .Body}}]`,
		"named":   `[{{purify .Body "comment"}}]`,
		"html":    `[{{purify .Safe}}]`,
		"bytes":   `[{{purify .Bytes "text"}}]`,
		"nilptr":  `[{{purify .Nil}}][{{purify .Number}}]`,
		"escaped": `[{{.Body}}]`,
		"unknown": `[{{purify .Body "nope"}}]`,
		"many":    `[{{purify .Body "text" "strict"}}]`,
	}, map[string]any{
		"Body":   `<p onclick="x()">Hi <a href="https://a.test">link</a></p><script>alert(1)</script>`,
		"Safe":   template.HTML(`<b>ok</b><script>alert(1)</script>`),
		"Bytes":  []byte("<b>bytes</b>"),
		"Nil":    (*string)(nil),
		"Number": 42,
	})

	client.Get("/page/default").AssertOK().
		AssertSee(`[<p>Hi <a href="https://a.test" rel="noreferrer">link</a></p>]`).AssertDontSee("script")
	client.Get("/page/named").AssertOK().AssertSee(`<a href="https://a.test" rel="nofollow noreferrer">link</a>`)
	client.Get("/page/html").AssertOK().AssertSee(`[<b>ok</b>]`)
	client.Get("/page/bytes").AssertOK().AssertSee(`[bytes]`)
	client.Get("/page/nilptr").AssertOK().AssertSee(`[][42]`)
	client.Get("/page/escaped").AssertOK().AssertDontSeeHTML("<p>")
	client.Get("/page/unknown").AssertStatus(500).AssertError(purifier.ErrUnknownProfile)
	client.Get("/page/many").AssertStatus(500)
}

func TestTheTemplateFunctionNeverLetsAVectorThrough(t *testing.T) {
	t.Parallel()

	for _, vector := range []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`<a href="javascript:alert(1)">x</a>`,
		`<svg><script>alert(1)</script></svg>`,
		`<iframe srcdoc="<script>alert(1)</script>"></iframe>`,
	} {
		client := viewApp(t, nil, map[string]string{"v": `{{purify .}}`}, vector)
		for _, name := range []string{"v"} {
			body := client.Get("/page/" + name).AssertOK().Body
			lowered := strings.ToLower(body)
			for _, bad := range []string{"<script", "onerror", "javascript:", "<svg", "<iframe", "srcdoc"} {
				if strings.Contains(lowered, bad) {
					t.Errorf("%q kept %q: %s", vector, bad, body)
				}
			}
		}
	}
}

func TestPurifyHonoursTheConfiguredDefaultProfile(t *testing.T) {
	t.Parallel()

	client := viewApp(t, map[string]string{"PURIFIER_PROFILE": "text"}, map[string]string{"v": `{{purify .}}`}, "<b>bold</b>")

	client.Get("/page/v").AssertOK().AssertSee("bold").AssertDontSee("<b>")
}

type commentForm struct {
	Body string `json:"body"`
	Name string `json:"name"`
}

func (f *commentForm) Rules() []validation.FieldRules {
	return []validation.FieldRules{
		rule.Field(&f.Name, rule.Required, purifier.NoHTML{}),
	}
}

func TestNoHTMLRule(t *testing.T) {
	t.Parallel()

	ctx := app(t, nil, laravel.Options{}).Context()

	for name, tc := range map[string]struct {
		input string
		ok    bool
	}{
		"plain":     {"Ada Lovelace", true},
		"ampersand": {"Tom & Jerry", true},
		"less than": {"1 < 2", true},
		"entity":    {"x &lt;b&gt;", true},
		"unicode":   {"Özkan Özcan 日本", true},
		"tag":       {"<b>Ada</b>", false},
		"script":    {"Ada<script>x()</script>", false},
		"comment":   {"a<!-- x -->b", false},
	} {
		f := commentForm{Name: tc.input}
		errs, err := validation.Validate(ctx, &f, f.Rules()...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.ok == (len(errs) > 0) {
			t.Errorf("%s: %q: ok=%v errors=%v", name, tc.input, tc.ok, errs)
		}
		if !tc.ok && !strings.Contains(strings.Join(errs[0].Messages, " "), "must not contain HTML") {
			t.Errorf("%s: message %q", name, errs[0].Messages)
		}
	}

	// Like Laravel's own optional rules, an empty value passes; Required handles it.
	empty := commentForm{}
	errs, _ := validation.Validate(ctx, &empty, rule.Field(&empty.Body, purifier.NoHTML{}))
	if len(errs) != 0 {
		t.Errorf("empty value failed: %v", errs)
	}
}

func inputApp(t *testing.T, mw web.Middleware) *laraveltest.Client {
	t.Helper()

	return app(t, nil, laravel.Options{
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			handler := func(r *web.Request) *web.Response {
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
				body["query_q"] = query.Q

				return web.JSON(body)
			}
			route.Post("/clean", handler).Middleware(mw)
		}},
	})
}

func TestCleanInputMiddleware(t *testing.T) {
	t.Parallel()

	client := inputApp(t, purifier.CleanInput{Fields: []string{"body", "comments.*.text", "q", "meta.bio"}})

	res := client.PostJSON("/clean?q=%3Cb%3Eq%3C/b%3E%3Cscript%3E1%3C/script%3E", map[string]any{
		"body":     `<b>hi</b><script>x()</script>`,
		"password": `<secret>&"pw"`,
		"count":    3,
		"comments": []any{map[string]any{"text": `<i>a</i><script>x()</script>`, "raw": "<script>r</script>"}, map[string]any{"text": "plain"}},
		"meta":     map[string]any{"bio": `<u onclick=x()>b</u>`, "other": "<script>o</script>"},
		"tags":     []any{"<script>t</script>"},
	}).AssertOK()

	var got map[string]any
	decode(t, res.Body, &got)

	if got["body"] != "<b>hi</b>" || got["query_q"] != "<b>q</b>" {
		t.Errorf("body or query not cleaned: %v", got)
	}
	if got["password"] != `<secret>&"pw"` || got["count"] != float64(3) {
		t.Errorf("fields that were not listed changed: %v", got)
	}
	comments := got["comments"].([]any)
	if comments[0].(map[string]any)["text"] != "<i>a</i>" || comments[0].(map[string]any)["raw"] != "<script>r</script>" || comments[1].(map[string]any)["text"] != "plain" {
		t.Errorf("wildcard path: %v", comments)
	}
	meta := got["meta"].(map[string]any)
	if meta["bio"] != "<u>b</u>" || meta["other"] != "<script>o</script>" {
		t.Errorf("nested path: %v", meta)
	}
	if got["tags"].([]any)[0] != "<script>t</script>" {
		t.Errorf("unlisted list changed: %v", got["tags"])
	}
}

func TestCleanInputWorksWithFormsAndProfiles(t *testing.T) {
	t.Parallel()

	client := inputApp(t, purifier.CleanInput{Fields: []string{"body"}, Profile: "text"})

	res := client.Post("/clean", url.Values{"body": {"<b>bold</b><script>x()</script>"}, "other": {"<b>keep</b>"}}).AssertOK()

	var got map[string]any
	decode(t, res.Body, &got)
	if got["body"] != "bold" || got["other"] != "<b>keep</b>" {
		t.Errorf("got %v", got)
	}
}

func TestCleanInputReportsMisconfiguration(t *testing.T) {
	t.Parallel()

	inputApp(t, purifier.CleanInput{}).PostJSON("/clean", map[string]any{"a": "b"}).
		AssertStatus(500).AssertError(purifier.ErrNoFields)
	inputApp(t, purifier.CleanInput{Fields: []string{"a"}, Profile: "nope"}).PostJSON("/clean", map[string]any{"a": "b"}).
		AssertStatus(500).AssertError(purifier.ErrUnknownProfile)
}

func TestCleanInputAsWebMiddlewareFunc(t *testing.T) {
	t.Parallel()

	var _ web.Middleware = purifier.CleanInput{}
	var _ context.Context = (*web.Request)(nil)
}

// Article shows the model hooks from the README. The hooks are called directly:
// the database is not what is under test.
type Article struct {
	Title string `json:"title" purify:"text"`
	Body  string `json:"body" purify:"rich-text"`
}

func (a *Article) Creating(ctx context.Context) error { return purifier.CleanStruct(ctx, a) }

func (a *Article) Updating(ctx context.Context, values db.Values) error {
	return purifier.CleanValues(ctx, values, "body")
}

func TestModelHooks(t *testing.T) {
	t.Parallel()

	ctx := app(t, nil, laravel.Options{}).Context()

	a := Article{Title: "<i>T</i>", Body: `<p onclick="x()">B</p><script>x()</script>`}
	if err := a.Creating(ctx); err != nil || a.Title != "T" || a.Body != "<p>B</p>" {
		t.Errorf("Creating: %+v %v", a, err)
	}

	values := db.Values{"body": "<b>x</b><script>y()</script>", "title": "<script>keep</script>"}
	if err := a.Updating(ctx, values); err != nil || values["body"] != "<b>x</b>" || values["title"] != "<script>keep</script>" {
		t.Errorf("Updating: %v %v", values, err)
	}
}
