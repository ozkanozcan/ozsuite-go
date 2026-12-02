package redirects_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	redirects "github.com/ozkanozcan/ozsuite-go/redirects"
)

func TestParsePatternErrors(t *testing.T) {
	tests := []struct {
		from string
		want error
	}{
		{"/a/{id}", nil},
		{"/a/{id}/b/{slug}", nil},
		{"/a/{id?}", nil},
		{"/a/{rest*}", nil},
		{"/a/*/b*", nil},
		{"/a/{id", redirects.ErrInvalidPattern},
		{"/a/id}", redirects.ErrInvalidPattern},
		{"/a/{}", redirects.ErrInvalidPattern},
		{"/a/{1x}", redirects.ErrInvalidPattern},
		{"/a/{i-d}", redirects.ErrInvalidPattern},
		{"/a/x{id}", redirects.ErrInvalidPattern},
		{"/a/{id}y", redirects.ErrInvalidPattern},
		{"/a/{{id}}", redirects.ErrInvalidPattern},
		{"/a/{id?}/b", redirects.ErrInvalidPattern},
		{"/a/{rest*}/b", redirects.ErrInvalidPattern},
		{"/a/{id}/{id}", redirects.ErrDuplicateParam},
		{"/a/{id}/{id?}", redirects.ErrDuplicateParam},
		{"a/{id}", redirects.ErrInvalidPattern},
		{"/*/*/*/*", redirects.ErrInvalidPattern},
	}
	for _, tt := range tests {
		t.Run(tt.from, func(t *testing.T) {
			_, err := redirects.ParsePattern(tt.from)
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPatternMatch(t *testing.T) {
	tests := []struct {
		name, pattern, path string
		want                map[string]string // nil means no match
	}{
		{"one segment", "/old-blog/{url}", "/old-blog/hello", map[string]string{"url": "hello"}},
		{"one segment only", "/old-blog/{url}", "/old-blog/a/b", nil},
		{"segment not empty", "/old-blog/{url}", "/old-blog/", nil},
		{"segment missing", "/old-blog/{url}", "/old-blog", nil},
		{"two params", "/{year}/posts/{slug}", "/2024/posts/hi", map[string]string{"year": "2024", "slug": "hi"}},
		{"case sensitive literal", "/Old/{id}", "/old/1", nil},
		{"optional present", "/old/{id?}", "/old/5", map[string]string{"id": "5"}},
		{"optional absent", "/old/{id?}", "/old", map[string]string{"id": ""}},
		{"optional trailing slash", "/old/{id?}", "/old/", map[string]string{"id": ""}},
		{"optional too deep", "/old/{id?}", "/old/5/6", nil},
		{"optional other prefix", "/old/{id?}", "/older", nil},
		{"mixed required optional", "/a/{x}/{y?}", "/a/1", map[string]string{"x": "1", "y": ""}},
		{"catch all", "/docs/{path*}", "/docs/a/b/c", map[string]string{"path": "a/b/c"}},
		{"catch all one", "/docs/{path*}", "/docs/a", map[string]string{"path": "a"}},
		{"catch all empty", "/docs/{path*}", "/docs/", nil},
		{"star spans slashes", "/files/*", "/files/a/b.txt", map[string]string{}},
		{"star empty", "/files/*", "/files/", map[string]string{}},
		{"star in middle", "/a/*/z", "/a/x/y/z", map[string]string{}},
		{"star middle no match", "/a/*/z", "/a/x/y", nil},
		{"star suffix", "/img/*.png", "/img/x/y.png", map[string]string{}},
		{"star suffix case", "/img/*.png", "/img/x/y.PNG", nil},
		{"star and param", "/a/*/{id}", "/a/x/y/7", map[string]string{"id": "7"}},
		{"two stars", "/*/mid/*", "/p/q/mid/r", map[string]string{}},
		{"literal only", "/plain", "/plain", map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := redirects.ParsePattern(tt.pattern)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := p.Match(tt.path)
			if ok != (tt.want != nil) || (ok && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("Match = %v, %v; want %v", got, ok, tt.want)
			}
		})
	}
}

func TestPatternParamsAndIsPattern(t *testing.T) {
	p, _ := redirects.ParsePattern("/a/{x}/b/{y?}")
	if got := p.Params(); !reflect.DeepEqual(got, []string{"x", "y"}) || p.String() != "/a/{x}/b/{y?}" {
		t.Fatalf("params %v, string %q", got, p)
	}
	for from, want := range map[string]bool{"/a": false, "/a/{x}": true, "/a/*": true, "/a-b": false} {
		if redirects.IsPattern(from) != want {
			t.Errorf("IsPattern(%q) != %v", from, want)
		}
	}
}

func TestPatternMatchStaysFast(t *testing.T) {
	p, _ := redirects.ParsePattern("/*a*a*b")
	path := "/" + strings.Repeat("a", 4000)
	if _, ok := p.Match(path); ok {
		t.Fatal("must not match")
	}
}

func TestExpandTarget(t *testing.T) {
	tests := []struct {
		name, to string
		params   map[string]string
		want     string
		wantErr  error
	}{
		{"no braces", "/new", nil, "/new", nil},
		{"simple", "/new-blog/{url}", map[string]string{"url": "hello"}, "/new-blog/hello", nil},
		{"two", "/{a}/x/{b}", map[string]string{"a": "1", "b": "2"}, "/1/x/2", nil},
		{"escapes space", "/n/{u}", map[string]string{"u": "a b"}, "/n/a%20b", nil},
		{"escapes query chars", "/n/{u}", map[string]string{"u": "a?b#c"}, "/n/a%3Fb%23c", nil},
		{"escapes percent", "/n/{u}", map[string]string{"u": "100%"}, "/n/100%25", nil},
		{"escapes backslash", "/n/{u}", map[string]string{"u": `a\b`}, "/n/a%5Cb", nil},
		{"unicode", "/n/{u}", map[string]string{"u": "çay"}, "/n/%C3%A7ay", nil},
		{"catch all keeps slashes", "/n/{p}", map[string]string{"p": "a/b c"}, "/n/a/b%20c", nil},
		{"catch all drops empty segments", "/n/{p}", map[string]string{"p": "a//b/"}, "/n/a/b", nil},
		{"optional absent", "/n/{id}", map[string]string{"id": ""}, "/n/", nil},
		{"absolute url path", "https://shop.example.com/p/{id}", map[string]string{"id": "7"}, "https://shop.example.com/p/7", nil},
		{"query escape", "/s?q={q}", map[string]string{"q": "a b&c=d/e"}, "/s?q=a+b%26c%3Dd%2Fe", nil},
		{"dot dot refused", "/n/{p}", map[string]string{"p": "../../x"}, "", redirects.ErrUnsafeTarget},
		{"dot refused", "/n/{p}", map[string]string{"p": "./x"}, "", redirects.ErrUnsafeTarget},
		{"unknown value", "/n/{zz}", map[string]string{"a": "1"}, "", redirects.ErrUnknownParam},
		{"unclosed", "/n/{a", nil, "", redirects.ErrInvalidPattern},
		{"stray close", "/n/a}", nil, "", redirects.ErrInvalidPattern},
		{"optional marker in target", "/n/{a?}", map[string]string{"a": "1"}, "", redirects.ErrInvalidPattern},
		// Open redirect attempts.
		{"leading placeholder", "{h}/x", map[string]string{"h": "evil.com"}, "", redirects.ErrUnsafeTarget},
		{"placeholder in scheme", "{s}://example.com/", map[string]string{"s": "http"}, "", redirects.ErrUnsafeTarget},
		{"placeholder in host", "https://{h}.example.com/", map[string]string{"h": "evil"}, "", redirects.ErrUnsafeTarget},
		{"placeholder right after host", "https://example.com{p}", map[string]string{"p": "@evil.com"}, "", redirects.ErrUnsafeTarget},
		{"protocol relative host", "//{h}/x", map[string]string{"h": "evil.com"}, "", redirects.ErrUnsafeTarget},
		{"slash slash value", "/{p}", map[string]string{"p": "//evil.com"}, "/evil.com", nil},
		{"slash backslash value", "/{p}", map[string]string{"p": `/\evil.com`}, "/%5Cevil.com", nil},
		{"scheme value", "/x/{p}", map[string]string{"p": "https://evil.com"}, "/x/https:/evil.com", nil},
		{"encoded value", "/x/{p}", map[string]string{"p": "%2F%2Fevil.com"}, "/x/%252F%252Fevil.com", nil},
		{"newline value", "/x/{p}", map[string]string{"p": "a\r\nLocation: http://evil.com"}, "/x/a%0D%0ALocation:%20http:/evil.com", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := redirects.ExpandTarget(tt.to, tt.params)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}

				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestValidateRulePatterns(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		want     error
	}{
		{"ok param", "/old/{url}", "/new/{url}", nil},
		{"ok optional", "/old/{id?}", "/new/{id}", nil},
		{"ok catch all", "/old/{p*}", "/new/{p}", nil},
		{"ok glob", "/old/*", "/new", nil},
		{"ok subset of params", "/a/{x}/{y}", "/b/{y}", nil},
		{"unknown placeholder", "/old/{id}", "/new/{slug}", redirects.ErrUnknownParam},
		{"placeholder without params", "/old", "/new/{id}", redirects.ErrUnknownParam},
		{"glob has no params", "/old/*", "/new/{id}", redirects.ErrUnknownParam},
		{"duplicate", "/{a}/{a}", "/n", redirects.ErrDuplicateParam},
		{"malformed from", "/old/{id", "/n", redirects.ErrInvalidPattern},
		{"malformed to", "/old/{id}", "/n/{id", redirects.ErrInvalidPattern},
		{"to marker", "/old/{id}", "/n/{id?}", redirects.ErrInvalidPattern},
		{"placeholder host", "/old/{id}", "https://{id}.example.com/", redirects.ErrUnsafeTarget},
		{"placeholder first", "/old/{id}", "{id}/x", redirects.ErrUnsafeTarget},
		{"circular same pattern", "/a/{id}", "/a/{id}", redirects.ErrCircular},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := redirects.ValidateRule(tt.from, tt.to, 301)
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := redirects.NewMemorySource(redirects.Rule{From: "/a/{x}", To: "/b/{y}"}); !errors.Is(err, redirects.ErrUnknownParam) {
		t.Fatalf("NewMemorySource: %v", err)
	}
	if err := (redirects.Rule{From: "/gone/{x}", Code: redirects.CodeGone}).Validate(); err != nil {
		t.Fatalf("410 pattern without target: %v", err)
	}
}

func TestMemorySourcePrecedence(t *testing.T) {
	rules := []redirects.Rule{
		{From: "/blog/{slug}", To: "/p/{slug}"},
		{From: "/blog/*", To: "/star"},
		{From: "/blog/{y}/{m}", To: "/ym"},
		{From: "/blog/2024/{m}", To: "/y2024"},
		{From: "/blog/{rest*}", To: "/catch"},
		{From: "/blog/featured", To: "/exact"},
		{From: "/blog/{opt?}", To: "/opt"},
		{From: "/off/{x}", To: "/never", Disabled: true},
		{From: "/off/*", To: "/fallback"},
	}
	// Insert in two different orders: the outcome must not depend on it.
	reversed := make([]redirects.Rule, len(rules))
	for i, r := range rules {
		reversed[len(rules)-1-i] = r
	}
	tests := []struct{ path, want string }{
		{"/blog/featured", "/exact"},
		{"/blog/hello", "/p/{slug}"},
		{"/blog/2024/05", "/y2024"},
		{"/blog/2023/05", "/ym"},
		{"/blog/2023/05/06", "/catch"},
		{"/blog", "/opt"},
		{"/off/1", "/fallback"},
	}
	for _, set := range [][]redirects.Rule{rules, reversed} {
		src := mustSource(t, set...)
		for _, tt := range tests {
			got, ok, err := src.Find(context.Background(), tt.path)
			if err != nil || !ok || got.To != tt.want {
				t.Errorf("Find(%q) = %q, %v, %v; want %q", tt.path, got.To, ok, err, tt.want)
			}
		}
	}

	src := mustSource(t, rules...)
	src.Delete("/blog/featured")
	if got, _, _ := src.Find(context.Background(), "/blog/featured"); got.To != "/p/{slug}" {
		t.Errorf("after Delete: %q", got.To)
	}
	if _, ok, _ := src.Find(context.Background(), "/nothing"); ok {
		t.Error("unexpected match")
	}
}

func TestResolveSubstitutesParameters(t *testing.T) {
	src := mustSource(t,
		redirects.Rule{From: "/old-blog/{url}", To: "/new-blog/{url}"},
		redirects.Rule{From: "/old/{id?}", To: "/new/{id}", Code: 302},
		redirects.Rule{From: "/{y}/{m}/{slug}", To: "https://example.com/{slug}?m={m}&y={y}"},
		redirects.Rule{From: "/files/{p*}", To: "/dl/{p}", Code: 308},
		redirects.Rule{From: "/gone/{x}", Code: redirects.CodeGone},
		redirects.Rule{From: "/wild/*", To: "/landing"},
	)
	r, err := redirects.New(redirects.Config{}, src)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path     string
		wantOK   bool
		wantLoc  string
		wantCode int
	}{
		{"/old-blog/my post", true, "/new-blog/my%20post", 301},
		{"/old/9", true, "/new/9", 302},
		{"/old", true, "/new/", 302},
		{"/2024/05/hello", true, "https://example.com/hello?m=05&y=2024", 301},
		{"/files/a/b/c.txt", true, "/dl/a/b/c.txt", 308},
		{"/files/../../etc", false, "", 0},
		{"/gone/anything", true, "", 410},
		{"/wild/x/y", true, "/landing", 301},
		{"//old-blog//evil.com", false, "", 0},
		{"/old-blog/%2F%2Fevil.com", true, "/new-blog/%252F%252Fevil.com", 301},
	}
	for _, tt := range tests {
		got, ok := r.Resolve(context.Background(), redirects.Miss{Path: tt.path})
		if ok != tt.wantOK || got.Location != tt.wantLoc || got.Code != tt.wantCode {
			t.Errorf("Resolve(%q) = %+v, %v; want %q %d %v", tt.path, got, ok, tt.wantLoc, tt.wantCode, tt.wantOK)
		}
	}
	if src.Hits("/old-blog/{url}") != 2 {
		t.Errorf("hits = %d, want 2", src.Hits("/old-blog/{url}"))
	}
}

func TestResolveOpenRedirectAttempts(t *testing.T) {
	src := mustSource(t,
		redirects.Rule{From: "/go/{p*}", To: "/out/{p}"},
		redirects.Rule{From: "/to/{u}", To: "/{u}"},
	)
	r, _ := redirects.New(redirects.Config{}, src)
	paths := []string{
		"/go///evil.com", "/go/\\evil.com", "/go/https://evil.com", "/go/%2F%2Fevil.com",
		"/to/%2Fevil.com", "/to/@evil.com", "/to/https:", "/to/..", "/to/a%0d%0ab",
	}
	for _, p := range paths {
		got, ok := r.Resolve(context.Background(), redirects.Miss{Path: p})
		if !ok {
			continue // refused is fine
		}
		if strings.HasPrefix(got.Location, "//") || strings.HasPrefix(got.Location, `/\`) || strings.ContainsAny(got.Location, "\r\n\\") || !strings.HasPrefix(got.Location, "/") {
			t.Errorf("%q produced an unsafe location %q", p, got.Location)
		}
	}
	// A custom source that skips validation cannot smuggle a host placeholder in.
	bad := stubSource{"/x/evil.com": {From: "/x/{h}", To: "https://{h}/"}}
	br, _ := redirects.New(redirects.Config{}, bad)
	if _, ok := br.Resolve(context.Background(), redirects.Miss{Path: "/x/evil.com"}); ok {
		t.Error("host placeholder must be refused at resolve time")
	}
	// A source returning a rule that does not match the path is refused.
	mismatch := stubSource{"/other/1": {From: "/x/{h}", To: "/y/{h}"}}
	mr, _ := redirects.New(redirects.Config{}, mismatch)
	if _, ok := mr.Resolve(context.Background(), redirects.Miss{Path: "/other/1"}); ok {
		t.Error("non-matching rule must be refused")
	}
}

func TestFindLoopSkipsTemplates(t *testing.T) {
	src := mustSource(t, redirects.Rule{From: "/a/{x}", To: "/b/{x}"}, redirects.Rule{From: "/b/*", To: "/a/q"})
	if err := redirects.FindLoop(context.Background(), src, "/z", "/b/{x}"); err != nil {
		t.Fatalf("templates end the chain, got %v", err)
	}
}

func TestStatusCodes(t *testing.T) {
	tests := []struct {
		name   string
		cfg    redirects.Config
		status int
		want   bool
	}{
		{"default 404", redirects.Config{}, 404, true},
		{"default 410", redirects.Config{}, 410, false},
		{"default 500", redirects.Config{}, 500, false},
		{"default 200", redirects.Config{}, 200, false},
		{"list hit", redirects.Config{RedirectStatusCodes: []int{404, 410}}, 410, true},
		{"list miss 404", redirects.Config{RedirectStatusCodes: []int{410}}, 404, false},
		{"all 404", redirects.Config{RedirectAllErrors: true}, 404, true},
		{"all 503", redirects.Config{RedirectAllErrors: true}, 503, true},
		{"all 399", redirects.Config{RedirectAllErrors: true}, 399, false},
		{"all 200", redirects.Config{RedirectAllErrors: true}, 200, false},
		{"disabled", redirects.Config{Disabled: true, RedirectAllErrors: true}, 404, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := redirects.New(tt.cfg, mustSource(t))
			if err != nil {
				t.Fatal(err)
			}
			if r.ShouldRedirect(tt.status) != tt.want {
				t.Fatalf("ShouldRedirect(%d) != %v", tt.status, tt.want)
			}
		})
	}
	if got := mustRedirector(t, redirects.Config{}).Config().RedirectStatusCodes; !reflect.DeepEqual(got, []int{404}) {
		t.Errorf("default codes %v", got)
	}
	for _, bad := range []int{0, 200, 301, 399, 600} {
		_, err := redirects.New(redirects.Config{RedirectStatusCodes: []int{404, bad}}, mustSource(t))
		if !errors.Is(err, redirects.ErrInvalidConfig) {
			t.Errorf("code %d: %v", bad, err)
		}
	}
}

func mustRedirector(t *testing.T, cfg redirects.Config, rules ...redirects.Rule) *redirects.Redirector {
	t.Helper()
	r, err := redirects.New(cfg, mustSource(t, rules...))
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func TestMiddlewareStatusCodes(t *testing.T) {
	rules := []redirects.Rule{{From: "/page/{id}", To: "/new/{id}"}}
	tests := []struct {
		name     string
		cfg      redirects.Config
		status   int
		wantCode int
	}{
		{"404 default", redirects.Config{}, 404, 301},
		{"410 not by default", redirects.Config{}, 410, 410},
		{"403 not by default", redirects.Config{}, 403, 403},
		{"410 configured", redirects.Config{RedirectStatusCodes: []int{410}}, 410, 301},
		{"404 not configured", redirects.Config{RedirectStatusCodes: []int{410}}, 404, 404},
		{"500 all errors", redirects.Config{RedirectAllErrors: true}, 500, 301},
		{"200 all errors", redirects.Config{RedirectAllErrors: true}, 200, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mustRedirector(t, tt.cfg, rules...)
			h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tt.status) }))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/page/42", nil))
			if rec.Code != tt.wantCode {
				t.Fatalf("status %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantCode == 301 && rec.Header().Get("Location") != "/new/42" {
				t.Fatalf("location %q", rec.Header().Get("Location"))
			}
		})
	}
}
