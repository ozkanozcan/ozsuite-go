package redirects_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	redirects "github.com/ozkanozcan/ozsuite-go/redirects"
)

func TestValidateRule(t *testing.T) {
	long := "/" + strings.Repeat("a", 255)
	tests := []struct {
		name     string
		from, to string
		code     int
		want     error
	}{
		{"path", "/old", "/new", 301, nil},
		{"relative target", "/old", "new-page", 302, nil},
		{"external", "/old", "https://example.com/new?a=1#top", 308, nil},
		{"protocol relative", "/old", "//cdn.example.com/x", 301, nil},
		{"gone without target", "/old", "", 410, nil},
		{"javascript", "/old", "javascript:alert(1)", 301, redirects.ErrUnsafeTarget},
		{"mixed case scheme", "/old", "JaVaScRiPt:alert(1)", 301, redirects.ErrUnsafeTarget},
		{"data", "/old", "data:text/html,hi", 301, redirects.ErrUnsafeTarget},
		{"ftp", "/old", "ftp://example.com", 301, redirects.ErrUnsafeTarget},
		{"leading space", "/old", " javascript:alert(1)", 301, redirects.ErrUnsafeTarget},
		{"tab in scheme", "/old", "java\tscript:alert(1)", 301, redirects.ErrUnsafeTarget},
		{"header injection", "/old", "/ok\r\nSet-Cookie: a=b", 301, redirects.ErrUnsafeTarget},
		{"backslash", "/old", "/\\evil", 301, redirects.ErrUnsafeTarget},
		{"colon after path", "/old", "/a:b", 301, nil},
		{"colon in query", "/old", "/page?next=javascript:1", 301, nil},
		{"self", "/a", "/a", 301, redirects.ErrCircular},
		{"self with query", "/a", "/a?x=1", 301, redirects.ErrCircular},
		{"self relative", "/a", "a#top", 301, redirects.ErrCircular},
		{"same path other host", "/a", "https://example.com/a", 301, nil},
		{"code 200", "/a", "/b", 200, redirects.ErrInvalidCode},
		{"code negative", "/a", "/b", -1, redirects.ErrInvalidCode},
		{"code 404", "/a", "/b", 404, redirects.ErrInvalidCode},
		{"source without slash", "old", "/b", 301, redirects.ErrInvalidSource},
		{"source query", "/old?x=1", "/b", 301, redirects.ErrInvalidSource},
		{"source fragment", "/old#x", "/b", 301, redirects.ErrInvalidSource},
		{"source control", "/o\nld", "/b", 301, redirects.ErrInvalidSource},
		{"empty source", "", "/b", 301, redirects.ErrMissingField},
		{"empty target", "/a", "", 301, redirects.ErrMissingField},
		{"long source", long, "/b", 301, redirects.ErrTooLong},
		{"long target", "/a", long, 301, redirects.ErrTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := redirects.ValidateRule(tt.from, tt.to, tt.code)
			if tt.want == nil && err != nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
	for _, code := range []int{301, 302, 303, 307, 308, 410} {
		if !redirects.IsValidCode(code) {
			t.Errorf("%d should be valid", code)
		}
	}
}

func TestRuleValidate(t *testing.T) {
	if err := (redirects.Rule{From: "/a", To: "/b"}).Validate(); err != nil {
		t.Errorf("zero code: %v", err)
	}
	if err := (redirects.Rule{From: "/a", To: "/b", Note: strings.Repeat("x", 256)}).Validate(); !errors.Is(err, redirects.ErrTooLong) {
		t.Errorf("note: %v", err)
	}
}

func TestPathHelpers(t *testing.T) {
	for in, want := range map[string]string{"/a": "/a", "//a": "/a", "///a/b": "/a/b", "": "/", "a": "/a", "/a/": "/a/", "//": "/"} {
		if got := redirects.NormalizePath(in); got != want {
			t.Errorf("NormalizePath(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"/a/": "/a", "a": "/a", "//a//": "/a", "/a?x=1": "/a", "/a#x": "/a", "/": "/"} {
		if got := redirects.NormalizeRulePath(in); got != want {
			t.Errorf("NormalizeRulePath(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"/new": "/new", "new": "/new", "https://e.com/x": "https://e.com/x", "//cdn.e.com/x": "//cdn.e.com/x"} {
		if got := redirects.Location(in); got != want {
			t.Errorf("Location(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := redirects.TargetPath("https://e.com/a"); ok {
		t.Error("absolute URL has no local path")
	}
}

func TestGlobMatch(t *testing.T) {
	tests := []struct {
		pattern, text string
		want          bool
	}{
		{"*.css", "/assets/app.css", true},
		{"*.css", "/STYLE.CSS", true},
		{"*.css", "/app.css.map", false},
		{"/.well-known/*", "/.well-known/acme/token", true},
		{"/favicon*", "/favicon.ico", true},
		{"/sitemap*", "/sitemap", true},
		{"/a?c", "/abc", true},
		{"/a?c", "/ac", false},
		{"/[a-c]x", "/bx", true},
		{"/[a-c]x", "/dx", false},
		{"/[!a-c]x", "/dx", true},
		{"/[^a-c]x", "/dx", true},
		{"/[!a-c]x", "/ax", false},
		{`/a\*b`, "/a*b", true},
		{`/a\*b`, "/axb", false},
		{"/[ab", "/a", false},
		{"/[ab", "/[ab", false},
		{"/robots.txt", "/robots.txt2", false},
		{"", "", true},
		{"", "/", false},
		{"*", "", true},
		{"/a*b*c", "/a-b-b-c", true},
	}
	for _, tt := range tests {
		if got := redirects.GlobMatch(tt.pattern, tt.text); got != tt.want {
			t.Errorf("GlobMatch(%q, %q) = %v, want %v", tt.pattern, tt.text, got, tt.want)
		}
	}
}

func TestMemorySource(t *testing.T) {
	ctx := context.Background()
	if _, err := redirects.NewMemorySource(redirects.Rule{From: "bad", To: "/x"}); !errors.Is(err, redirects.ErrInvalidSource) {
		t.Fatalf("err = %v", err)
	}
	var zero redirects.MemorySource
	if err := zero.Set(redirects.Rule{From: "/b", To: "/x"}); err != nil {
		t.Fatal(err)
	}
	src, err := redirects.NewMemorySource(
		redirects.Rule{From: "/old", To: "/new"},
		redirects.Rule{From: "/off", To: "/new", Disabled: true},
		redirects.Rule{From: "/a", To: "/x"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok, _ := src.Find(ctx, "/old"); !ok || r.To != "/new" {
		t.Errorf("find = %+v %v", r, ok)
	}
	if _, ok, _ := src.Find(ctx, "/off"); ok {
		t.Error("disabled rule found")
	}
	if _, ok, _ := src.Find(ctx, "/OLD"); ok {
		t.Error("matching is case sensitive")
	}
	_ = src.Hit(ctx, redirects.Rule{From: "/old"})
	_ = src.Set(redirects.Rule{From: "/old", To: "/newer"})
	if src.Hits("/old") != 1 {
		t.Error("hits are kept when a rule is replaced")
	}
	if got := src.Rules(); len(got) != 3 || got[0].From != "/a" || got[2].To != "/newer" {
		t.Errorf("rules = %+v", got)
	}
	src.Delete("/old")
	if src.Hits("/old") != 0 || len(src.Rules()) != 2 {
		t.Error("delete")
	}
}

func TestFindLoop(t *testing.T) {
	ctx := context.Background()
	src, _ := redirects.NewMemorySource(
		redirects.Rule{From: "/a", To: "/b"},
		redirects.Rule{From: "/b", To: "/c"},
		redirects.Rule{From: "/c", To: "https://example.com/"},
	)
	if err := redirects.FindLoop(ctx, src, "/z", "/a"); err != nil {
		t.Errorf("no loop: %v", err)
	}
	err := redirects.FindLoop(ctx, src, "/c", "/a")
	var loop *redirects.LoopError
	if !errors.Is(err, redirects.ErrLoop) || !errors.As(err, &loop) || strings.Join(loop.Chain, ",") != "/c,/a,/b,/c" {
		t.Errorf("loop: %v", err)
	}
	if err := redirects.FindLoop(ctx, src, "/q", "/q"); !errors.Is(err, redirects.ErrCircular) {
		t.Errorf("circular: %v", err)
	}

	// a chain longer than MaxChain is a loop even without a repeat
	long, _ := redirects.NewMemorySource()
	for i := 0; i < 15; i++ {
		_ = long.Set(redirects.Rule{From: "/p" + string(rune('a'+i)), To: "/p" + string(rune('a'+i+1))})
	}
	if err := redirects.FindLoop(ctx, long, "/start", "/pa"); !errors.Is(err, redirects.ErrLoop) {
		t.Errorf("long chain: %v", err)
	}
}

type failingSource struct{}

func (failingSource) Find(context.Context, string) (redirects.Rule, bool, error) {
	return redirects.Rule{}, false, errors.New("boom")
}

func TestFindLoopSourceError(t *testing.T) {
	if err := redirects.FindLoop(context.Background(), failingSource{}, "/a", "/b"); err == nil || err.Error() != "boom" {
		t.Errorf("err = %v", err)
	}
}

func TestMemoryRecorder(t *testing.T) {
	ctx := context.Background()
	rec := redirects.NewMemoryRecorder(2)
	_ = rec.Record(ctx, redirects.Miss{Path: "//x", Referer: "r1", UserAgent: "ua", IP: "1.1.1.1"})
	_ = rec.Record(ctx, redirects.Miss{Path: "/x"}) // keeps stored values
	_ = rec.Record(ctx, redirects.Miss{Path: "/y"})
	_ = rec.Record(ctx, redirects.Miss{Path: "/z"}) // over the limit
	_ = rec.Record(ctx, redirects.Miss{Path: "/y"}) // known, still counted
	_ = rec.Record(ctx, redirects.Miss{Path: "/" + strings.Repeat("a", 255)})
	list := rec.List()
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Path != "/x" || list[0].HitCount != 2 || list[0].Referer != "r1" || list[0].UserAgent != "ua" || list[0].IP != "1.1.1.1" {
		t.Errorf("x = %+v", list[0])
	}
	if list[1].Path != "/y" || list[1].HitCount != 2 {
		t.Errorf("y = %+v", list[1])
	}
	if n := rec.Prune(time.Now().Add(time.Hour)); n != 2 || len(rec.List()) != 0 {
		t.Errorf("prune removed %d", n)
	}
}

func TestNewValidatesConfig(t *testing.T) {
	src, _ := redirects.NewMemorySource()
	for name, tt := range map[string]struct {
		cfg redirects.Config
		src redirects.Source
	}{
		"nil source":    {redirects.Config{}, nil},
		"bad code":      {redirects.Config{DefaultCode: 200}, src},
		"empty pattern": {redirects.Config{IgnorePatterns: []string{""}}, src},
	} {
		if _, err := redirects.New(tt.cfg, tt.src); !errors.Is(err, redirects.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	r, err := redirects.New(redirects.Config{}, src)
	if err != nil || r.Config().DefaultCode != 301 || len(r.Config().IgnorePatterns) != len(redirects.DefaultIgnorePatterns()) {
		t.Errorf("defaults: %+v %v", r.Config(), err)
	}
	r, _ = redirects.New(redirects.Config{IgnorePatterns: []string{}}, src)
	if r.IsIgnored("/a.css") {
		t.Error("an empty pattern list ignores nothing")
	}
}

type recordingSource struct {
	*redirects.MemorySource
	hitErr error
}

func (s recordingSource) Hit(ctx context.Context, r redirects.Rule) error {
	_ = s.MemorySource.Hit(ctx, r)

	return s.hitErr
}

type failingRecorder struct{}

func (failingRecorder) Record(context.Context, redirects.Miss) error { return errors.New("disk full") }

func TestResolve(t *testing.T) {
	ctx := context.Background()
	src, _ := redirects.NewMemorySource(
		redirects.Rule{From: "/old", To: "/new"},
		redirects.Rule{From: "/temp", To: "https://example.com/x", Code: 302},
		redirects.Rule{From: "/gone", Code: 410},
		redirects.Rule{From: "/rel", To: "page"},
		redirects.Rule{From: "/style.css", To: "/new.css"},
	)
	r, err := redirects.New(redirects.Config{DefaultCode: 308}, src)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		miss redirects.Miss
		want redirects.Redirect
		ok   bool
	}{
		{"default code", redirects.Miss{Path: "/old"}, redirects.Redirect{Location: "/new", Code: 308}, true},
		{"leading slashes collapse", redirects.Miss{Path: "///old"}, redirects.Redirect{Location: "/new", Code: 308}, true},
		{"external", redirects.Miss{Path: "/temp", Method: "GET"}, redirects.Redirect{Location: "https://example.com/x", Code: 302}, true},
		{"gone", redirects.Miss{Path: "/gone", Method: "HEAD"}, redirects.Redirect{Code: 410}, true},
		{"rooted", redirects.Miss{Path: "/rel"}, redirects.Redirect{Location: "/page", Code: 308}, true},
		{"post is ignored", redirects.Miss{Path: "/old", Method: "POST"}, redirects.Redirect{}, false},
		{"ignored pattern", redirects.Miss{Path: "/style.css"}, redirects.Redirect{}, false},
		{"no rule", redirects.Miss{Path: "/nothing"}, redirects.Redirect{}, false},
		{"query-less match only", redirects.Miss{Path: "/old/"}, redirects.Redirect{}, false},
	}
	for _, tt := range tests {
		got, ok := r.Resolve(ctx, tt.miss)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: got %+v %v, want %+v %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
	if src.Hits("/old") != 2 {
		t.Errorf("hits = %d", src.Hits("/old"))
	}
}

func TestResolveDisabledAndUnsafeRules(t *testing.T) {
	ctx := context.Background()
	// A custom source can hold rules that were never validated.
	bad := stubSource{"/js": {From: "/js", To: "javascript:alert(1)"}, "/code": {From: "/code", To: "/x", Code: 200}, "/gone": {From: "/gone", To: "javascript:x", Code: 410}}
	r, _ := redirects.New(redirects.Config{}, bad, redirects.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	for _, p := range []string{"/js", "/code", "/gone"} {
		if _, ok := r.Resolve(ctx, redirects.Miss{Path: p}); ok {
			t.Errorf("%s must be refused", p)
		}
	}
	off, _ := redirects.New(redirects.Config{Disabled: true}, bad)
	if _, ok := off.Resolve(ctx, redirects.Miss{Path: "/x"}); ok {
		t.Error("disabled")
	}
}

type stubSource map[string]redirects.Rule

func (s stubSource) Find(_ context.Context, p string) (redirects.Rule, bool, error) {
	r, ok := s[p]

	return r, ok, nil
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

func TestResolveRecordsAndLogsMisses(t *testing.T) {
	ctx := context.Background()
	src, _ := redirects.NewMemorySource()
	rec := redirects.NewMemoryRecorder(0)
	var buf syncBuffer
	r, _ := redirects.New(redirects.Config{LogMissing: true, LogChannel: "daily"}, src,
		redirects.WithRecorder(rec), redirects.WithLogger(slog.New(slog.NewTextHandler(&buf, nil))))
	r.Resolve(ctx, redirects.Miss{Path: "/nope", Referer: "https://ref"})
	r.Resolve(ctx, redirects.Miss{Path: "/nope.css"}) // ignored: not recorded
	r.Resolve(ctx, redirects.Miss{Path: "/nope", Method: "POST"})
	if l := rec.List(); len(l) != 1 || l[0].Path != "/nope" || l[0].HitCount != 1 {
		t.Errorf("recorded %+v", l)
	}
	if out := buf.String(); !strings.Contains(out, "channel=daily") || !strings.Contains(out, "url=/nope") {
		t.Errorf("log = %q", out)
	}

	// failing collaborators never change the outcome
	var errBuf syncBuffer
	logger := slog.New(slog.NewTextHandler(&errBuf, nil))
	hits := recordingSource{MemorySource: mustSource(t, redirects.Rule{From: "/old", To: "/new"}), hitErr: errors.New("hit failed")}
	r2, _ := redirects.New(redirects.Config{}, hits, redirects.WithRecorder(failingRecorder{}), redirects.WithLogger(logger))
	if got, ok := r2.Resolve(ctx, redirects.Miss{Path: "/old"}); !ok || got.Location != "/new" {
		t.Errorf("hit failure: %+v %v", got, ok)
	}
	if _, ok := r2.Resolve(ctx, redirects.Miss{Path: "/missing"}); ok {
		t.Error("miss")
	}
	r3, _ := redirects.New(redirects.Config{}, failingSource{}, redirects.WithLogger(logger))
	if _, ok := r3.Resolve(ctx, redirects.Miss{Path: "/x"}); ok {
		t.Error("source error")
	}
	for _, want := range []string{"hit failed", "disk full", "boom"} {
		if !strings.Contains(errBuf.String(), want) {
			t.Errorf("log lacks %q: %s", want, errBuf.String())
		}
	}
}

func mustSource(t *testing.T, rules ...redirects.Rule) *redirects.MemorySource {
	t.Helper()
	s, err := redirects.NewMemorySource(rules...)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestMiddleware(t *testing.T) {
	src := mustSource(t,
		redirects.Rule{From: "/old", To: "/new"},
		redirects.Rule{From: "/ext", To: "https://example.com/x", Code: 302},
		redirects.Rule{From: "/gone", Code: 410},
		redirects.Rule{From: "/exists", To: "/other"},
	)
	rec := redirects.NewMemoryRecorder(0)
	r, _ := redirects.New(redirects.Config{}, src, redirects.WithRecorder(rec))
	mux := http.NewServeMux()
	mux.HandleFunc("/exists", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("/error", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad", 500) })
	mux.HandleFunc("/old", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "custom 404 page")
	})
	mux.HandleFunc("/gone", func(w http.ResponseWriter, req *http.Request) { http.NotFound(w, req) })
	mux.HandleFunc("/ext", func(w http.ResponseWriter, req *http.Request) { http.NotFound(w, req) })
	h := r.Middleware(mux)

	do := func(method, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, target, nil)
		req.Header.Set("Referer", "https://ref.example")
		h.ServeHTTP(w, req)

		return w
	}

	tests := []struct {
		name, method, target string
		status               int
		location             string
		body                 string
	}{
		{"redirect", "GET", "/old?utm=1", 301, "/new", "custom 404 page"},
		{"external 302", "GET", "/ext", 302, "https://example.com/x", ""},
		{"head", "HEAD", "/old", 301, "/new", ""},
		{"gone", "GET", "/gone", 410, "", "Gone"},
		{"not a 404", "GET", "/exists", 200, "", "ok"},
		{"other error", "GET", "/error", 500, "", "bad"},
		{"post stays 404", "POST", "/old", 404, "", "custom 404 page"},
		{"unmatched route", "GET", "/missing", 404, "", "404 page not found"},
		{"ignored asset", "GET", "/missing.css", 404, "", "404 page not found"},
	}
	for _, tt := range tests {
		w := do(tt.method, tt.target)
		if w.Code != tt.status || w.Header().Get("Location") != tt.location {
			t.Errorf("%s: %d %q, want %d %q", tt.name, w.Code, w.Header().Get("Location"), tt.status, tt.location)
		}
		if tt.status == 301 || tt.status == 302 {
			if strings.Contains(w.Body.String(), "custom 404") || w.Header().Get("Content-Type") == "" && tt.method == "GET" {
				t.Errorf("%s: the 404 body must be replaced: %q", tt.name, w.Body.String())
			}
		} else if !strings.Contains(w.Body.String(), tt.body) {
			t.Errorf("%s: body %q lacks %q", tt.name, w.Body.String(), tt.body)
		}
	}
	if l := rec.List(); len(l) != 1 || l[0].Path != "/missing" || l[0].Referer != "https://ref.example" || l[0].IP != "192.0.2.1" {
		t.Errorf("recorded %+v", l)
	}
	if src.Hits("/old") != 2 {
		t.Errorf("hits = %d", src.Hits("/old"))
	}
}

func TestMiddlewareDisabledAndImplicitStatus(t *testing.T) {
	src := mustSource(t, redirects.Rule{From: "/old", To: "/new"})
	next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/old" {
			http.NotFound(w, req)

			return
		}
		_, _ = io.WriteString(w, "implicit 200")
		w.(http.Flusher).Flush()
	})
	off, _ := redirects.New(redirects.Config{Disabled: true}, src)
	w := httptest.NewRecorder()
	off.Middleware(next).ServeHTTP(w, httptest.NewRequest("GET", "/old", nil))
	if w.Code != 404 {
		t.Errorf("disabled: %d", w.Code)
	}
	on, _ := redirects.New(redirects.Config{}, src)
	w = httptest.NewRecorder()
	on.Middleware(next).ServeHTTP(w, httptest.NewRequest("GET", "/ok", nil))
	if w.Code != 200 || w.Body.String() != "implicit 200" || !w.Flushed {
		t.Errorf("implicit: %d %q flushed=%v", w.Code, w.Body.String(), w.Flushed)
	}
}

func TestMiddlewareOverRealServer(t *testing.T) {
	src := mustSource(t, redirects.Rule{From: "/old", To: "/new"})
	r, _ := redirects.New(redirects.Config{}, src)
	srv := httptest.NewServer(r.Middleware(http.NotFoundHandler()))
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/old")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 301 || resp.Header.Get("Location") != "/new" {
		t.Errorf("%d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestResolveHonorsContextValue(t *testing.T) {
	// The context reaches the source, so deadlines and cancellation propagate.
	type key struct{}
	var seen any
	src := ctxSource(func(ctx context.Context) { seen = ctx.Value(key{}) })
	r, _ := redirects.New(redirects.Config{}, src)
	r.Resolve(context.WithValue(context.Background(), key{}, "v"), redirects.Miss{Path: "/x"})
	if seen != "v" {
		t.Error("context not passed to the source")
	}
}

type ctxSource func(context.Context)

func (f ctxSource) Find(ctx context.Context, _ string) (redirects.Rule, bool, error) {
	f(ctx)

	return redirects.Rule{}, false, nil
}
