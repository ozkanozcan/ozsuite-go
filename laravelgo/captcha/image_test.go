package captcha_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	_ "image/jpeg"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	core "github.com/ozkanozcan/ozsuite-go/captcha"
	"github.com/ozkanozcan/ozsuite-go/laravelgo/captcha"
)

const imageAnswer = "x7k2"

type register struct {
	Email   string `json:"email" form:"email"`
	Captcha string `json:"captcha" form:"captcha"`
}

func (f *register) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required), rule.Field(&f.Captcha, captcha.ImageRule{}))
}

type apiRegister struct {
	Captcha string `json:"captcha"`
	Key     string `json:"captcha_key"`
}

func (f *apiRegister) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Captcha, captcha.ImageAPIRule{KeyField: "captcha_key"}))
}

func ok[T any](r *web.Request) *web.Response {
	if _, err := r.Validate[T](); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]bool{"ok": true})
}

func fixed(answer string, sensitive bool) core.ImageOptions {
	o := core.DefaultImageOptions()
	o.FixedAnswer, o.Sensitive = answer, sensitive

	return o
}

func imageApp(t *testing.T, vars map[string]string) *laraveltest.Client {
	t.Helper()
	pkg := captcha.NewImage().
		WithPreset("default", fixed(imageAnswer, false)).
		WithPreset("cs", fixed("AbC", true))

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Views:    fstest.MapFS{"form.html": {Data: []byte(`{{captchaImg "flat" .Attrs}}|{{captchaImg ""}}|{{captchaSrc "mini"}}|{{captchaSrc}}`)}},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Post("/register", ok[register])
				route.Get("/form", func(r *web.Request) *web.Response {
					return web.View("form", map[string]any{"Attrs": map[string]string{"class": "captcha", "alt": `a "b"`}})
				})
				route.Get("/check", func(r *web.Request) *web.Response {
					return web.JSON(captcha.CheckImage(r.Context(), r.URL.Query().Get("captcha")))
				})
				route.Get("/check-api", func(r *web.Request) *web.Response {
					good, err := captcha.CheckImageAPI(r.Context(), r.URL.Query().Get("captcha"), r.URL.Query().Get("key"))
					if err != nil {
						return web.Fail(err)
					}

					return web.JSON(good)
				})
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/register", ok[apiRegister])
				route.Post("/no-session", ok[register])
			},
		},
	}, laraveltest.Env(vars))
}

func form(captchaText string) map[string]string {
	return map[string]string{"email": "a@example.com", "captcha": captchaText}
}

func decodeURI(t *testing.T, uri string) image.Image {
	t.Helper()
	raw, ok := strings.CutPrefix(uri, "data:image/jpeg;base64,")
	if !ok {
		t.Fatalf("not a jpeg data uri: %.40s", uri)
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func apiKey(t *testing.T, c *laraveltest.Client, preset string) captcha.APIBody {
	t.Helper()
	var body captcha.APIBody
	res := c.Get("/captcha/api/" + preset)
	if res.Status != 200 {
		t.Fatalf("api status %d: %s", res.Status, res.Body)
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatal(err)
	}

	return body
}

func TestImageRouteSendsAJPEGAndStartsTheSession(t *testing.T) {
	c := imageApp(t, nil)
	res := c.Get("/captcha/default")

	if res.Status != 200 || res.Header.Get("Content-Type") != "image/jpeg" ||
		res.Header.Get("Content-Disposition") != `inline; filename="image.jpg"` ||
		!strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("status %d headers %v", res.Status, res.Header)
	}
	if img, _, err := image.Decode(strings.NewReader(res.Body)); err != nil || img.Bounds().Dx() != 120 {
		t.Errorf("decode: %v", err)
	}
	if c.Get("/captcha").Status != 200 {
		t.Error("the route without a preset failed")
	}
	if c.Get("/captcha/nope").Status != 404 || c.Get("/captcha/api/nope").Status != 404 {
		t.Error("an unknown preset must be 404")
	}
}

func TestPageFlowAcceptsTheRightAnswerOnce(t *testing.T) {
	c := imageApp(t, nil)
	c.Get("/captcha/default")
	c.PostJSON("/register", form("X7K2")).AssertOK()

	c.PostJSON("/register", form(imageAnswer)).AssertUnprocessable().AssertInvalid("captcha")
}

func TestWrongAnswerIsAFieldErrorAndBurnsTheImage(t *testing.T) {
	c := imageApp(t, nil)
	c.Get("/captcha/default")
	c.PostJSON("/register", form("wrong")).AssertUnprocessable().AssertInvalidMessage("captcha", captcha.ImageMessage)
	c.PostJSON("/register", form(imageAnswer)).AssertUnprocessable().AssertInvalid("captcha")
}

func TestMissingImageOrAnswerFails(t *testing.T) {
	c := imageApp(t, nil)
	c.PostJSON("/register", form(imageAnswer)).AssertUnprocessable().AssertInvalid("captcha")
	c.Get("/captcha/default")
	c.PostJSON("/register", form("")).AssertUnprocessable().AssertInvalid("captcha")
}

func TestCaseSensitivePresetsKeepTheCase(t *testing.T) {
	c := imageApp(t, nil)
	c.Get("/captcha/cs")
	c.PostJSON("/register", form("abc")).AssertUnprocessable()
	c.Get("/captcha/cs")
	c.PostJSON("/register", form("AbC")).AssertOK()
}

func TestAnotherVisitorsSessionDoesNotPass(t *testing.T) {
	mine, theirs := imageApp(t, nil), imageApp(t, nil)
	mine.Get("/captcha/default")
	theirs.NewBrowser().PostJSON("/register", form(imageAnswer)).AssertUnprocessable()
	mine.PostJSON("/register", form(imageAnswer)).AssertOK()
}

func TestAnswerExpires(t *testing.T) {
	c := imageApp(t, nil)
	c.Get("/captcha/default")
	c.Travel(61 * time.Second)
	c.PostJSON("/register", form(imageAnswer)).AssertUnprocessable().AssertInvalid("captcha")
}

func TestCheckImageInAHandler(t *testing.T) {
	c := imageApp(t, nil)
	c.Get("/captcha/default")
	if c.Get("/check?captcha=nope").Body != "false" {
		t.Error("a wrong answer passed")
	}
	c.Get("/captcha/default")
	if c.Get("/check?captcha=x7k2").Body != "true" {
		t.Error("the right answer failed")
	}
	if c.Get("/check?captcha=x7k2").Body != "false" {
		t.Error("an answer worked twice")
	}
}

func TestAPIRouteReturnsKeyAndDataURI(t *testing.T) {
	c := imageApp(t, nil)
	cs := apiKey(t, c, "cs")
	if !cs.Sensitive || len(cs.Key) != 40 {
		t.Errorf("body = %+v", cs)
	}
	if decodeURI(t, cs.Img).Bounds().Dx() != 120 {
		t.Error("unexpected size")
	}
	if def := apiKey(t, c, "default"); def.Sensitive || decodeURI(t, def.Img).Bounds().Dx() != 120 {
		t.Errorf("default = %+v", def.Sensitive)
	}
	if c.Get("/captcha/api").Status != 200 {
		t.Error("the API route without a preset failed")
	}
}

func TestAPIRuleAcceptsTheKeyOnce(t *testing.T) {
	c := imageApp(t, nil)
	key := apiKey(t, c, "default").Key
	c.PostJSON("/api/register", map[string]string{"captcha": "X7K2", "captcha_key": key}).AssertOK()
	c.PostJSON("/api/register", map[string]string{"captcha": imageAnswer, "captcha_key": key}).AssertUnprocessable().AssertInvalid("captcha")
}

func TestAPIRuleRejectsWrongAnswersAndKeys(t *testing.T) {
	c := imageApp(t, nil)
	key := apiKey(t, c, "default").Key
	post := func(answer, k string) {
		t.Helper()
		c.PostJSON("/api/register", map[string]string{"captcha": answer, "captcha_key": k}).AssertUnprocessable().AssertInvalid("captcha")
	}
	c.PostJSON("/api/register", map[string]string{"captcha": "wrong", "captcha_key": key}).
		AssertUnprocessable().AssertInvalidMessage("captcha", captcha.ImageMessage)
	post(imageAnswer, key) // burned by the wrong attempt
	post(imageAnswer, "made-up")
	post(imageAnswer, "")
	post("", apiKey(t, c, "default").Key)
}

func TestAPIAnswerExpires(t *testing.T) {
	c := imageApp(t, nil)
	key := apiKey(t, c, "default").Key
	c.Travel(61 * time.Second)
	c.PostJSON("/api/register", map[string]string{"captcha": imageAnswer, "captcha_key": key}).AssertUnprocessable()
}

func TestCheckImageAPIInAHandler(t *testing.T) {
	c := imageApp(t, nil)
	key := apiKey(t, c, "default").Key
	if c.Get("/check-api?captcha=x7k2&key="+key).Body != "true" || c.Get("/check-api?captcha=x7k2&key="+key).Body != "false" {
		t.Error("the key must work exactly once")
	}
}

func TestSessionRuleWithoutASessionIsAServerError(t *testing.T) {
	c := imageApp(t, nil)
	c.PostJSON("/api/no-session", map[string]string{"email": "a@example.com", "captcha": imageAnswer}).AssertStatus(500)
}

func TestTemplatesGetTheSrcAndImgFunctions(t *testing.T) {
	body := imageApp(t, nil).Get("/form").Body
	for _, want := range []string{`<img src="http://`, `/captcha/flat?`, `alt="a &#34;b&#34;"`, `class="captcha"`, `/captcha/default?`, `|http://`, `/captcha/mini?`} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing from %s", want, body)
		}
	}
}

func TestImageConfigReadsTheEnvironment(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{captcha.NewImage()}},
		laraveltest.Env(map[string]string{
			"CAPTCHA_IMAGE_CHARACTERS": "abc", "CAPTCHA_IMAGE_FORMAT": "png", "CAPTCHA_IMAGE_EXPIRE": "30",
		}))
	g, err := captcha.ImagesFrom(c.Context()).Generate("default")
	if err != nil {
		t.Fatal(err)
	}
	if g.MIME() != "image/png" || g.ExpiresIn != 30*time.Second || strings.Trim(g.Solution(), "abc") != "" {
		t.Errorf("generated = %v %v %q", g.MIME(), g.ExpiresIn, g.Solution())
	}
}

func TestImageRegisterRejectsABadFormat(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{captcha.NewImage()},
		Env:      config.NewEnv(map[string]string{"CAPTCHA_IMAGE_FORMAT": "gif"}),
	})
	if err == nil || !strings.Contains(err.Error(), "CAPTCHA_IMAGE_FORMAT") {
		t.Errorf("err = %v", err)
	}
}

func TestImageRouteIsConfigurable(t *testing.T) {
	c := imageApp(t, map[string]string{"CAPTCHA_IMAGE_ROUTE": "/verify/"})
	if c.Get("/verify/cs").Status != 200 || c.Get("/verify/api/cs").Status != 200 || c.Get("/captcha/cs").Status != 404 {
		t.Error("the route prefix was not applied")
	}
}

func TestDisablingTheImageCaptchaRemovesRoutesAndPassesRules(t *testing.T) {
	c := imageApp(t, map[string]string{"CAPTCHA_IMAGE_DISABLE": "true"})
	if c.Get("/captcha/default").Status != 404 || c.Get("/captcha/api/default").Status != 404 {
		t.Error("the routes exist")
	}
	c.PostJSON("/register", form("anything")).AssertOK()
	c.PostJSON("/api/register", map[string]string{"captcha": "x", "captcha_key": "y"}).AssertOK()
	if c.Get("/check?captcha=x").Body != "true" {
		t.Error("CheckImage must pass when disabled")
	}
	if !captcha.CheckImage(c.Context(), "") {
		t.Error("CheckImage must pass when disabled, from a bare context too")
	}
}

func TestImageHelpersWorkWithoutThePackage(t *testing.T) {
	if captcha.CheckImage(context.Background(), "x") {
		t.Error("no session must fail")
	}
	if ok, err := captcha.CheckImageAPI(context.Background(), "", "k"); ok || err != nil {
		t.Errorf("empty value: %v %v", ok, err)
	}
}
