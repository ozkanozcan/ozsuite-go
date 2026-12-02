package redirects_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/redirects"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/exists", func(*web.Request) *web.Response { return web.Text("ok") })
	route.Get("/old", func(*web.Request) *web.Response { return web.Abort(404) })
	route.Get("/boom", func(*web.Request) *web.Response { return web.Abort(500) })
	route.Get("/forbidden/{id}", func(*web.Request) *web.Response { return web.Abort(403) })
	route.Get("/boom/{id}", func(*web.Request) *web.Response { return web.Abort(500) })
	route.Post("/form", func(*web.Request) *web.Response { return web.Abort(404) })
}

func options(pkg *redirects.Package) laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes:   laravel.Routes{Web: routes},
	}
}

func app(t *testing.T, env map[string]string, configure ...func(*redirects.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, options(redirects.New(configure...)), laraveltest.Env(env)).WithoutRedirects()
}

func withRules(rules ...redirects.Rule) func(*redirects.Config) {
	return func(c *redirects.Config) { c.Rules = append(c.Rules, rules...) }
}

func TestRedirectsUnmatchedAndAbortedRoutes(t *testing.T) {
	c := app(t, nil, withRules(
		redirects.Rule{From: "/old", To: "/new"},
		redirects.Rule{From: "/missing-route", To: "https://example.com/x", Code: 302},
		redirects.Rule{From: "/gone", Code: redirects.CodeGone},
	))
	c.Get("/old?utm=1").AssertStatus(301).AssertHeader("Location", "/new")
	c.Get("/missing-route").AssertStatus(302).AssertHeader("Location", "https://example.com/x")
	c.Get("/gone").AssertStatus(410)
	c.Get("/exists").AssertStatus(200)
	c.Get("/boom").AssertStatus(500)
	c.Get("/nothing").AssertStatus(404)
	c.Post("/form", nil).AssertStatus(404)
}

func TestHitsAndService(t *testing.T) {
	pkg := redirects.New(withRules(redirects.Rule{From: "/old", To: "/new"}))
	c := laraveltest.New(t, options(pkg)).WithoutRedirects()
	c.Get("/old").AssertStatus(301)
	c.Get("/old").AssertStatus(301)

	if pkg.Redirector() == nil || redirects.From(c.Context()) != pkg.Redirector() {
		t.Fatal("From must return the registered Redirector")
	}
	src, ok := pkg.Source().(*redirects.MemorySource)
	if !ok || src.Hits("/old") != 2 {
		t.Errorf("source = %#v", pkg.Source())
	}
	if (&redirects.Package{}).Source() != nil || (&redirects.Package{}).Redirector() != nil {
		t.Error("an unregistered package has neither")
	}
}

func TestEnvironment(t *testing.T) {
	rules := withRules(redirects.Rule{From: "/old", To: "/new"}, redirects.Rule{From: "/a.css", To: "/b.css"}, redirects.Rule{From: "/p", To: "/q"})
	t.Run("defaults", func(t *testing.T) {
		pkg := redirects.New(rules)
		laraveltest.New(t, options(pkg))
		cfg := pkg.Redirector().Config()
		if cfg.Disabled || !cfg.LogMissing || cfg.LogChannel != "daily" || cfg.DefaultCode != 301 || !pkg.Redirector().IsIgnored("/x.css") {
			t.Errorf("config = %+v", cfg)
		}
	})
	t.Run("custom", func(t *testing.T) {
		c := app(t, map[string]string{
			"REDIRECT_404_DEFAULT_CODE":    "308",
			"REDIRECT_404_IGNORE_PATTERNS": "/p*, /x",
			"REDIRECT_404_LOG_MISSING":     "false",
			"REDIRECT_404_LOG_CHANNEL":     "stack",
		}, rules)
		c.Get("/old").AssertStatus(308).AssertHeader("Location", "/new")
		c.Get("/a.css").AssertStatus(308) // not ignored any more
		c.Get("/p").AssertStatus(404)     // ignored
		if cfg := redirects.From(c.Context()).Config(); cfg.LogMissing || cfg.LogChannel != "stack" {
			t.Errorf("config = %+v", cfg)
		}
	})
	t.Run("disabled", func(t *testing.T) {
		c := app(t, map[string]string{"REDIRECT_404_ENABLED": "false"}, rules)
		c.Get("/old").AssertStatus(404)
		if redirects.From(c.Context()) == nil {
			t.Error("the service is still registered")
		}
	})
}

func TestRegisterErrors(t *testing.T) {
	for name, tt := range map[string]struct {
		env       map[string]string
		configure func(*redirects.Config)
		want      error
	}{
		"bad rule":      {nil, withRules(redirects.Rule{From: "old", To: "/x"}), redirects.ErrInvalidSource},
		"unsafe rule":   {nil, withRules(redirects.Rule{From: "/old", To: "javascript:1"}), redirects.ErrUnsafeTarget},
		"bad default":   {map[string]string{"REDIRECT_404_DEFAULT_CODE": "200"}, nil, redirects.ErrInvalidConfig},
		"bad pattern":   {nil, withRules(redirects.Rule{From: "/a/{id", To: "/x"}), redirects.ErrInvalidPattern},
		"unknown param": {nil, withRules(redirects.Rule{From: "/a/{id}", To: "/x/{slug}"}), redirects.ErrUnknownParam},
		"dup param":     {nil, withRules(redirects.Rule{From: "/a/{id}/{id}", To: "/x"}), redirects.ErrDuplicateParam},
		"host param":    {nil, withRules(redirects.Rule{From: "/a/{id}", To: "https://{id}.example.com/"}), redirects.ErrUnsafeTarget},
		"bad status":    {map[string]string{"REDIRECT_404_STATUS_CODES": "404,200"}, nil, redirects.ErrInvalidConfig},
		"junk status":   {map[string]string{"REDIRECT_404_STATUS_CODES": "404,abc"}, nil, redirects.ErrInvalidConfig},
		"both sources": {nil, func(c *redirects.Config) {
			c.Source = emptySource{}
			c.Rules = []redirects.Rule{{From: "/a", To: "/b"}}
		}, redirects.ErrInvalidConfig},
	} {
		t.Run(name, func(t *testing.T) {
			pkg := redirects.New(func(c *redirects.Config) {
				if tt.configure != nil {
					tt.configure(c)
				}
			})
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{pkg}, Env: config.NewEnv(tt.env)})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

type emptySource struct{}

func (emptySource) Find(context.Context, string) (redirects.Rule, bool, error) {
	return redirects.Rule{}, false, nil
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.String()
}

func TestCustomSourceRecorderAndLogger(t *testing.T) {
	var buf syncBuffer
	rec := redirects.NewMemoryRecorder(10)
	c := app(t, nil, func(cfg *redirects.Config) {
		cfg.Source = stubSource{"/legacy": {From: "/legacy", To: "/modern", Code: 307}}
		cfg.Recorder = rec
		cfg.Logger = slog.New(slog.NewTextHandler(&buf, nil))
	})
	c.Get("/legacy").AssertStatus(307).AssertHeader("Location", "/modern")
	c.Get("/lost").AssertStatus(404)

	if l := rec.List(); len(l) != 1 || l[0].Path != "/lost" || l[0].HitCount != 1 {
		t.Errorf("recorded %+v", l)
	}
	if !strings.Contains(buf.String(), "url=/lost") || !strings.Contains(buf.String(), "channel=daily") {
		t.Errorf("log = %q", buf.String())
	}
}

type stubSource map[string]redirects.Rule

func (s stubSource) Find(_ context.Context, p string) (redirects.Rule, bool, error) {
	r, ok := s[p]

	return r, ok, nil
}

func TestApplicationCanRemoveTheMiddleware(t *testing.T) {
	opts := options(redirects.New(withRules(redirects.Rule{From: "/old", To: "/new"})))
	opts.Middleware = func(m *laravel.Middleware, _ *config.Config) { m.Remove(redirects.Middleware{}) }
	laraveltest.New(t, opts).WithoutRedirects().Get("/old").AssertStatus(404)
}

func TestHelpers(t *testing.T) {
	if err := redirects.ValidateRule("/a", "/a", 301); !errors.Is(err, redirects.ErrCircular) {
		t.Errorf("ValidateRule: %v", err)
	}
	src, _ := redirects.NewMemorySource(redirects.Rule{From: "/a", To: "/b"})
	var loop *redirects.LoopError
	err := redirects.FindLoop(context.Background(), src, "/b", "/a")
	if !errors.Is(err, redirects.ErrLoop) || !errors.As(err, &loop) {
		t.Errorf("FindLoop: %v", err)
	}
}

func TestParameterRules(t *testing.T) {
	c := app(t, nil, withRules(
		redirects.Rule{From: "/blog/{slug}", To: "/articles/{slug}"},
		redirects.Rule{From: "/shop/{id?}", To: "/store/{id}", Code: 302},
		redirects.Rule{From: "/files/{p*}", To: "/dl/{p}", Code: 308},
		redirects.Rule{From: "/blog/featured", To: "/articles/top"},
	))
	for _, tt := range []struct {
		path, loc string
		code      int
	}{
		{"/blog/hello", "/articles/hello", 301},
		{"/blog/featured", "/articles/top", 301},
		{"/blog/a%20b", "/articles/a%20b", 301},
		{"/shop", "/store/", 302},
		{"/shop/7", "/store/7", 302},
		{"/files/a/b/c.txt", "/dl/a/b/c.txt", 308},
	} {
		c.Get(tt.path).AssertStatus(tt.code).AssertHeader("Location", tt.loc)
	}
	c.Get("/blog/a/b").AssertStatus(404)
	c.Get("/files/%2e%2e/x").AssertStatus(404)
}

func TestTriggerStatusCodes(t *testing.T) {
	rules := withRules(redirects.Rule{From: "/forbidden/{id}", To: "/login/{id}"}, redirects.Rule{From: "/boom/{id}", To: "/oops/{id}"})
	tests := []struct {
		name string
		env  map[string]string
		path string
		want int
	}{
		{"default ignores 403", nil, "/forbidden/1", 403},
		{"default ignores 500", nil, "/boom/1", 500},
		{"list with spaces", map[string]string{"REDIRECT_404_STATUS_CODES": "404, 403"}, "/forbidden/1", 301},
		{"list leaves 500", map[string]string{"REDIRECT_404_STATUS_CODES": "404, 403"}, "/boom/1", 500},
		{"404 dropped from list", map[string]string{"REDIRECT_404_STATUS_CODES": "403"}, "/forbidden/1", 301},
		{"all errors 500", map[string]string{"REDIRECT_404_ALL_ERRORS": "true"}, "/boom/1", 301},
		{"all errors 403", map[string]string{"REDIRECT_404_ALL_ERRORS": "true"}, "/forbidden/1", 301},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app(t, tt.env, rules).Get(tt.path).AssertStatus(tt.want)
		})
	}
	c := app(t, map[string]string{"REDIRECT_404_STATUS_CODES": "403"}, rules)
	c.Get("/nothing").AssertStatus(404) // 404 is no longer a trigger
	c.Get("/forbidden/9").AssertStatus(301).AssertHeader("Location", "/login/9")
}

func TestPatternHelpers(t *testing.T) {
	p, err := redirects.ParsePattern("/a/{x}")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := p.Match("/a/1"); !ok || got["x"] != "1" {
		t.Errorf("Match = %v, %v", got, ok)
	}
	if got, err := redirects.ExpandTarget("/b/{x}", map[string]string{"x": "a b"}); err != nil || got != "/b/a%20b" {
		t.Errorf("ExpandTarget = %q, %v", got, err)
	}
	if _, err := redirects.ParsePattern("/a/{x"); !errors.Is(err, redirects.ErrInvalidPattern) {
		t.Errorf("ParsePattern: %v", err)
	}
}
