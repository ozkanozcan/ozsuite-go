package captcha

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/captcha"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Types of the core module's image captcha, re-exported so applications import one package.
type (
	// ImageCaptcha generates image captchas from named presets.
	ImageCaptcha = core.ImageCaptcha
	// ImageOptions is one captcha preset.
	ImageOptions = core.ImageOptions
	// ImageFormat is the encoding of a generated image.
	ImageFormat = core.ImageFormat
	// Answer is the stored, hashed form of an expected answer.
	Answer = core.Answer
)

// ImageMessage is the validation message of a wrong image captcha answer.
// Replace it on a field with rule.Message.
const ImageMessage = "The captcha is incorrect."

const (
	sessionKey  = "captcha"
	cachePrefix = "captcha_api_"
)

// ImageConfig is the image captcha's settings, read from the environment by
// ImagePackage.Register (the top level of config/captcha.php of mews/captcha).
type ImageConfig struct {
	// Disable removes the routes and lets the rules pass (CAPTCHA_IMAGE_DISABLE).
	Disable bool
	// Route is the URI prefix of the image routes (CAPTCHA_IMAGE_ROUTE, default "captcha").
	Route string
	// Characters replaces the character set of every preset (CAPTCHA_IMAGE_CHARACTERS).
	Characters string
	// FontsDirectory holds .ttf or .otf fonts used instead of the builtin ones (CAPTCHA_IMAGE_FONTS_DIRECTORY).
	FontsDirectory string
	// BackgroundsDirectory holds .png or .jpg pictures drawn behind the text (CAPTCHA_IMAGE_BACKGROUNDS_DIRECTORY).
	BackgroundsDirectory string
	// Format is "jpeg" (default) or "png" (CAPTCHA_IMAGE_FORMAT).
	Format string
	// Expire is how long an image stays valid; zero keeps each preset's own, 60 seconds (CAPTCHA_IMAGE_EXPIRE, seconds).
	Expire time.Duration
}

// ImagePackage installs the image captcha in a Laravel Go application: the
// routes, the session and cache storage of the expected answer, the rules and
// the view functions. It is independent of [Package], which verifies
// reCAPTCHA, Turnstile and hCaptcha tokens, so an application can install
// either or both. Create it with [NewImage].
type ImagePackage struct {
	configure []func(*ImageConfig)
	presets   map[string]ImageOptions
	cfg       atomic.Pointer[ImageConfig]
	captcha   atomic.Pointer[core.ImageCaptcha]
}

// NewImage returns the package. Each configure function changes the settings
// that Register read from the environment, before the generator is built.
func NewImage(configure ...func(*ImageConfig)) *ImagePackage {
	return &ImagePackage{configure: configure, presets: map[string]ImageOptions{}}
}

// WithPreset adds or replaces a preset, available at /captcha/{name}. Call it
// before the application starts. It returns p for chaining.
func (p *ImagePackage) WithPreset(name string, o ImageOptions) *ImagePackage {
	p.presets[name] = o

	return p
}

// Register reads the CAPTCHA_IMAGE_* settings, builds the generator and
// registers the package service, the routes GET /captcha/{config} (answer in
// the session) and GET /captcha/api/{config} (answer in the cache), the
// middleware that gives the rules the session and the captchaSrc and
// captchaImg view functions. With CAPTCHA_IMAGE_DISABLE it registers only the
// service. It returns an error, which stops the application from starting, when
// a setting is invalid.
func (p *ImagePackage) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := ImageConfig{
		Disable:              env.Bool("CAPTCHA_IMAGE_DISABLE", false),
		Route:                env.String("CAPTCHA_IMAGE_ROUTE", "captcha"),
		Characters:           env.String("CAPTCHA_IMAGE_CHARACTERS", ""),
		FontsDirectory:       env.String("CAPTCHA_IMAGE_FONTS_DIRECTORY", ""),
		BackgroundsDirectory: env.String("CAPTCHA_IMAGE_BACKGROUNDS_DIRECTORY", ""),
		Format:               env.String("CAPTCHA_IMAGE_FORMAT", "jpeg"),
		Expire:               time.Duration(env.Int("CAPTCHA_IMAGE_EXPIRE", 0)) * time.Second,
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	generator, err := buildImageCaptcha(cfg, p.presets)
	if err != nil {
		return err
	}
	p.cfg.Store(&cfg)
	p.captcha.Store(generator)

	app.Services(p)

	prefix := strings.Trim(cfg.Route, "/")
	app.ViewFuncs(func(ctx context.Context) template.FuncMap {
		return template.FuncMap{
			"captchaSrc": func(preset ...string) string { return src(ctx, prefix, preset) },
			"captchaImg": func(preset string, attrs ...map[string]string) template.HTML {
				var a map[string]string
				if len(attrs) > 0 {
					a = attrs[0]
				}

				return template.HTML(core.ImgTag(src(ctx, prefix, []string{preset}), a)) //nolint:gosec // attribute values are escaped by ImgTag
			},
		}
	})

	if cfg.Disable {
		return nil
	}

	app.Middleware(func(m *laravel.Middleware) {
		m.Web.Append(web.MiddlewareFunc(rememberSession))
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get("/"+prefix, p.show)
		route.Get("/"+prefix+"/api", p.api)
		route.Get("/"+prefix+"/api/{config}", p.api)
		route.Get("/"+prefix+"/{config}", p.show)
	})
	return nil
}

func buildImageCaptcha(cfg ImageConfig, presets map[string]ImageOptions) (*core.ImageCaptcha, error) {
	var format core.ImageFormat
	switch strings.ToLower(strings.TrimSpace(cfg.Format)) {
	case "", "jpeg", "jpg":
		format = core.FormatJPEG
	case "png":
		format = core.FormatPNG
	default:
		return nil, fmt.Errorf("captcha: CAPTCHA_IMAGE_FORMAT %q is not jpeg or png", cfg.Format)
	}

	opts := []core.ImageOption{core.WithAllPresets(func(o *core.ImageOptions) {
		o.Format = format
		if cfg.Expire > 0 {
			o.Expire = cfg.Expire
		}
	})}
	if s := strings.TrimSpace(cfg.Characters); s != "" {
		opts = append(opts, core.WithCharacters(s))
	}
	if s := strings.TrimSpace(cfg.FontsDirectory); s != "" {
		opts = append(opts, core.WithFontsDir(s))
	}
	if s := strings.TrimSpace(cfg.BackgroundsDirectory); s != "" {
		opts = append(opts, core.WithBackgroundsDir(s))
	}
	for name, o := range presets {
		opts = append(opts, core.WithPreset(name, o))
	}

	return core.NewImageCaptcha(opts...)
}

// Images returns the generator built by Register, or nil before that.
func (p *ImagePackage) Images() *ImageCaptcha { return p.captcha.Load() }

// ImagesFrom returns the generator of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func ImagesFrom(ctx context.Context) *ImageCaptcha {
	return laravel.ServicesOf[*ImagePackage](ctx).Images()
}

func (p *ImagePackage) disabled() bool {
	cfg := p.cfg.Load()

	return cfg != nil && cfg.Disable
}

func (p *ImagePackage) generate(r *web.Request) (*core.Generated, *web.Response) {
	preset := r.PathValue("config")
	if preset == "" {
		preset = "default"
	}
	g, err := p.Images().Generate(preset)
	switch {
	case errors.Is(err, core.ErrUnknownPreset):
		return nil, web.Fail(&web.Error{Status: http.StatusNotFound, Message: "Unknown captcha preset.", Err: err})
	case err != nil:
		return nil, web.Fail(&web.Error{Status: http.StatusInternalServerError, Err: err})
	}

	return g, nil
}

// show is GET /captcha/{config}: the image, the answer goes to the session.
func (p *ImagePackage) show(r *web.Request) *web.Response {
	g, fail := p.generate(r)
	if fail != nil {
		return fail
	}
	r.Session().Put(sessionKey, stored{Answer: g.Answer, ExpiresAt: date.Now(r.Context()).Add(g.ExpiresIn).Unix()})

	return &web.Response{Status: http.StatusOK, Body: g.Image, Header: http.Header{
		"Content-Type":        {g.MIME()},
		"Content-Disposition": {`inline; filename="image.` + g.Format.Extension() + `"`},
		"Cache-Control":       {"no-store"},
	}}
}

// APIBody is the JSON of the API route, the fields of mews/captcha's API response.
type APIBody struct {
	// Sensitive reports whether the answer is compared case sensitively.
	Sensitive bool `json:"sensitive"`
	// Key is sent back with the answer.
	Key string `json:"key"`
	// Img is the image as a data: URI.
	Img string `json:"img"`
}

// api is GET /captcha/api/{config}: key and image, the answer goes to the cache.
func (p *ImagePackage) api(r *web.Request) *web.Response {
	g, fail := p.generate(r)
	if fail != nil {
		return fail
	}
	key := core.RandomString(40)
	if err := cache.Put(r.Context(), cachePrefix+key, stored{Answer: g.Answer, ExpiresAt: date.Now(r.Context()).Add(g.ExpiresIn).Unix()}, g.ExpiresIn); err != nil {
		return web.Fail(&web.Error{Status: http.StatusInternalServerError, Err: err})
	}
	res := web.JSON(APIBody{Sensitive: g.Answer.Sensitive, Key: key, Img: g.DataURI()})
	res.Header.Set("Cache-Control", "no-store")

	return res
}

// stored is an answer and the second it stops being valid.
type stored struct {
	Answer    core.Answer `json:"answer"`
	ExpiresAt int64       `json:"expires_at"`
}

func (s stored) accepts(ctx context.Context, input string) bool {
	return s.ExpiresAt >= date.Now(ctx).Unix() && s.Answer.Verify(input)
}

type sessionCtxKey struct{}

func rememberSession(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() {
		return next(r)
	}

	return next(r.WithContext(context.WithValue(r.Context(), sessionCtxKey{}, r.Session())))
}

func sessionFrom(ctx context.Context) *session.Session {
	s, _ := ctx.Value(sessionCtxKey{}).(*session.Session)

	return s
}

// CheckImage checks the visitor's answer against the session carried by ctx,
// mews/captcha's captcha_check(). The answer is consumed, so every image can be
// tried once. It returns false without a session, for an expired image and for
// an empty answer, and true when the image captcha is disabled.
func CheckImage(ctx context.Context, value string) bool {
	if p, ok := imagePackage(ctx); ok && p.disabled() {
		return true
	}
	s := sessionFrom(ctx)
	if s == nil || value == "" {
		return false
	}
	st, ok := s.Pull[stored](sessionKey)

	return ok && st.accepts(ctx, value)
}

// CheckImageAPI checks an API answer against the cache, mews/captcha's
// captcha_api_check(). The key works once, right or wrong.
func CheckImageAPI(ctx context.Context, value, key string) (bool, error) {
	if p, ok := imagePackage(ctx); ok && p.disabled() {
		return true, nil
	}
	if key == "" || len(key) > 128 || value == "" {
		return false, nil
	}
	st, found, err := cache.Pull[stored](ctx, cachePrefix+key)
	if err != nil {
		return false, err
	}

	return found && st.accepts(ctx, value), nil
}

func imagePackage(ctx context.Context) (p *ImagePackage, ok bool) {
	defer func() {
		if recover() != nil {
			p, ok = nil, false
		}
	}()

	return laravel.ServicesOf[*ImagePackage](ctx), true
}

// ImageSrc returns the URL of the image route of a preset ("default" when
// empty) with a random query string against caching, mews/captcha's
// captcha_src().
func ImageSrc(ctx context.Context, preset string) string {
	prefix := "captcha"
	if p, ok := imagePackage(ctx); ok {
		if cfg := p.cfg.Load(); cfg != nil {
			prefix = strings.Trim(cfg.Route, "/")
		}
	}

	return src(ctx, prefix, []string{preset})
}

func src(ctx context.Context, prefix string, preset []string) string {
	name := "default"
	if len(preset) > 0 && preset[0] != "" {
		name = preset[0]
	}

	return core.WithCacheBuster(urls.To(ctx, "/"+prefix+"/"+name))
}

// ImageRule is the validation rule for the page flow, mews/captcha's captcha
// rule: the field holds the text the visitor read from the image, checked
// against the answer in the session.
//
//	rule.Field(&f.Captcha, captcha.ImageRule{})
//
// The route must be in the web group, where the session lives. The answer
// works once, so a wrong attempt needs a new image. With CAPTCHA_IMAGE_DISABLE
// the rule passes. It runs on a missing or blank field too.
type ImageRule struct{}

// Implicit makes the rule run on a missing, blank or null field too.
func (ImageRule) Implicit() bool { return true }

// Validate implements validation.Rule.
func (ImageRule) Validate(ctx context.Context, field validation.Field) error {
	if p, ok := imagePackage(ctx); ok && p.disabled() {
		return nil
	}
	if sessionFrom(ctx) == nil {
		return &web.Error{Status: http.StatusInternalServerError, Message: "The captcha rule needs a session: use it on a route in the web group."}
	}
	if CheckImage(ctx, field.String()) {
		return nil
	}

	return field.Fail(ImageMessage)
}

// ImageAPIRule is the validation rule for the API flow, mews/captcha's
// captcha_api rule: the field holds the answer and the field named KeyField
// holds the key from the API route. It needs no session.
//
//	rule.Field(&f.Captcha, captcha.ImageAPIRule{KeyField: "captcha_key"})
type ImageAPIRule struct {
	// KeyField is the name of the sibling field that carries the key.
	KeyField string
}

// Implicit makes the rule run on a missing, blank or null field too.
func (ImageAPIRule) Implicit() bool { return true }

// Validate implements validation.Rule.
func (r ImageAPIRule) Validate(ctx context.Context, field validation.Field) error {
	ok, err := CheckImageAPI(ctx, field.String(), field.Other(r.KeyField).String())
	switch {
	case err != nil:
		return &web.Error{Status: http.StatusInternalServerError, Err: err}
	case ok:
		return nil
	default:
		return field.Fail(ImageMessage)
	}
}
