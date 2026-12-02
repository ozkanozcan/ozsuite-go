package breadcrumbs_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/breadcrumbs"
)

type ctxKey struct{}

func newRegistry(t *testing.T) *breadcrumbs.Registry {
	t.Helper()

	reg := breadcrumbs.NewRegistry()
	define(t, reg, "home", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Push("Home", "/") })
	define(t, reg, "blog", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.Parent("home")
		b.Push("Blog", "/blog")
	})
	define(t, reg, "post", func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
		id, _ := p.Int("post")
		title, ok := p.String("title")
		if !ok {
			title = fmt.Sprintf("Post %d", id)
		}
		b.Parent("blog")
		b.Push(title, fmt.Sprintf("/posts/%d", id))
		b.Data("id", id)
	})

	return reg
}

func define(t *testing.T, reg *breadcrumbs.Registry, name string, def breadcrumbs.Definition) {
	t.Helper()

	if err := reg.Define(name, def); err != nil {
		t.Fatalf("Define(%q): %v", name, err)
	}
}

func titles(trail breadcrumbs.Trail) []string {
	out := make([]string, 0, len(trail))
	for _, c := range trail {
		out = append(out, c.Title)
	}

	return out
}

func TestTrailRunsFromTheRootThroughTheParents(t *testing.T) {
	trail, err := newRegistry(t).Generate(context.Background(), "post", breadcrumbs.Params{"post": 7})
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(titles(trail), ">"); got != "Home>Blog>Post 7" {
		t.Errorf("titles = %q", got)
	}
	if trail[2].URL != "/posts/7" {
		t.Errorf("url = %q", trail[2].URL)
	}
	if trail[2].Data["id"] != int64(7) {
		t.Errorf("data = %v", trail[2].Data)
	}
	if cur, ok := trail.Current(); !ok || cur.Title != "Post 7" {
		t.Errorf("Current = %v, %v", cur, ok)
	}
}

func TestRouteStyleStringParametersConvert(t *testing.T) {
	trail, err := newRegistry(t).Generate(context.Background(), "post", breadcrumbs.Params{"post": "42"})
	if err != nil {
		t.Fatal(err)
	}
	if trail[2].URL != "/posts/42" {
		t.Errorf("url = %q", trail[2].URL)
	}
}

func TestParamsAreNilSafeAndNotMutatedByWith(t *testing.T) {
	var nilParams breadcrumbs.Params
	if nilParams.Has("x") {
		t.Error("nil Params has x")
	}

	base := breadcrumbs.Params{"a": 1}
	next := base.With("b", 2)
	if base.Has("b") || !next.Has("a") || !next.Has("b") {
		t.Errorf("With mutated or lost values: %v %v", base, next)
	}
	if got := nilParams.With("k", "v"); !got.Has("k") {
		t.Error("With on nil failed")
	}
}

type stringer struct{}

func (stringer) String() string { return "stringer" }

func TestParamsConvertValues(t *testing.T) {
	p := breadcrumbs.Params{
		"s": "text", "i": 5, "u": uint64(9), "big": uint64(1 << 63), "f": 3.0, "frac": 2.5, "num": " 12 ",
		"bad": "x1", "b": true, "bs": "true", "st": stringer{}, "slice": []int{1},
	}

	strs := map[string]string{"s": "text", "i": "5", "u": "9", "f": "3", "b": "true", "st": "stringer"}
	for k, want := range strs {
		if got, ok := p.String(k); !ok || got != want {
			t.Errorf("String(%q) = %q, %v, want %q", k, got, ok, want)
		}
	}
	if _, ok := p.String("slice"); ok {
		t.Error("String(slice) should fail")
	}
	if _, ok := p.String("missing"); ok {
		t.Error("String(missing) should fail")
	}

	ints := map[string]int64{"i": 5, "u": 9, "f": 3, "num": 12}
	for k, want := range ints {
		if got, ok := p.Int(k); !ok || got != want {
			t.Errorf("Int(%q) = %d, %v, want %d", k, got, ok, want)
		}
	}
	for _, k := range []string{"big", "frac", "bad", "b", "missing"} {
		if _, ok := p.Int(k); ok {
			t.Errorf("Int(%q) should fail", k)
		}
	}

	if v, ok := p.Bool("bs"); !ok || !v {
		t.Errorf("Bool(bs) = %v, %v", v, ok)
	}
	if v, ok := p.Bool("b"); !ok || !v {
		t.Errorf("Bool(b) = %v, %v", v, ok)
	}
	if _, ok := p.Bool("s"); ok {
		t.Error("Bool(s) should fail")
	}
	if v, ok := p.Get("s"); !ok || v != "text" {
		t.Errorf("Get = %v, %v", v, ok)
	}
}

func TestIntegerKinds(t *testing.T) {
	p := breadcrumbs.Params{
		"i8": int8(1), "i16": int16(2), "i32": int32(3), "i64": int64(4), "u": uint(5),
		"u8": uint8(6), "u16": uint16(7), "u32": uint32(8), "f32": float32(9),
	}
	for i, k := range []string{"i8", "i16", "i32", "i64", "u", "u8", "u16", "u32", "f32"} {
		if got, ok := p.Int(k); !ok || got != int64(i+1) {
			t.Errorf("Int(%q) = %d, %v", k, got, ok)
		}
	}
}

func TestUnknownNamesAndParentsFail(t *testing.T) {
	reg := newRegistry(t)
	define(t, reg, "orphan", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.Parent("nowhere")
		b.Push("Orphan", "/orphan")
	})

	for _, name := range []string{"missing", "orphan"} {
		_, err := reg.Generate(context.Background(), name, nil)
		if !errors.Is(err, breadcrumbs.ErrNotDefined) {
			t.Errorf("Generate(%q) error = %v, want ErrNotDefined", name, err)
		}
	}
	if _, err := reg.Generate(context.Background(), "orphan", nil); !strings.Contains(err.Error(), `"nowhere"`) {
		t.Errorf("error should name the missing parent: %v", err)
	}
}

func TestParentLoopIsAnErrorNotAStackOverflow(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "a", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Parent("b").Push("A", "/a") })
	define(t, reg, "b", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Parent("a").Push("B", "/b") })
	define(t, reg, "self", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Parent("self") })

	for _, name := range []string{"a", "self"} {
		if _, err := reg.Generate(context.Background(), name, nil); !errors.Is(err, breadcrumbs.ErrTooDeep) {
			t.Errorf("Generate(%q) error = %v, want ErrTooDeep", name, err)
		}
	}
}

func TestDefinitionFailuresAreReported(t *testing.T) {
	cause := errors.New("no such route")
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "viaURL", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.PushURL("Home", "", cause)
		b.Push("ignored", "/x")
	})
	define(t, reg, "viaFail", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.Fail(nil) // ignored
		b.Fail(cause)
		b.Fail(errors.New("second"))
	})
	define(t, reg, "child", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Parent("viaFail").Push("Child", "/c") })

	for _, name := range []string{"viaURL", "viaFail", "child"} {
		_, err := reg.Generate(context.Background(), name, nil)
		if !errors.Is(err, breadcrumbs.ErrDefinition) || !errors.Is(err, cause) {
			t.Errorf("Generate(%q) error = %v, want ErrDefinition wrapping cause", name, err)
		}
		if err != nil && strings.Contains(err.Error(), "second") {
			t.Errorf("first failure should win: %v", err)
		}
	}
}

func TestPushURLWithoutErrorPushesALink(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "x", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.PushURL("X", "/x", nil) })

	trail, err := reg.Generate(context.Background(), "x", nil)
	if err != nil || trail[0].URL != "/x" {
		t.Errorf("trail = %v, %v", trail, err)
	}
}

func TestParentWithPassesParameters(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "category", func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
		name, _ := p.String("name")
		b.Push(name, "/c/"+name)
	})
	define(t, reg, "product", func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
		cat, _ := p.String("category")
		b.ParentWith("category", breadcrumbs.Params{"name": cat})
		b.PushTitle("Product")
	})

	trail, err := reg.Generate(context.Background(), "product", breadcrumbs.Params{"category": "books"})
	if err != nil || len(trail) != 2 || trail[0].URL != "/c/books" || trail[1].URL != "" {
		t.Errorf("trail = %+v, %v", trail, err)
	}
}

func TestDataIsIgnoredOnAnEmptyTrail(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "x", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Data("k", "v") })

	trail, err := reg.Generate(context.Background(), "x", nil)
	if err != nil || trail == nil || len(trail) != 0 {
		t.Errorf("trail = %#v, %v", trail, err)
	}
	if _, ok := trail.Current(); ok {
		t.Error("empty trail has no current crumb")
	}
}

func TestContextReachesDefinitions(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	define(t, reg, "home", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.Push("Home", "/")
	})
	define(t, reg, "ctx", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
		b.Parent("home")
		name, _ := b.Context().Value(ctxKey{}).(string)
		b.PushTitle(name)
	})

	ctx := context.WithValue(context.Background(), ctxKey{}, "from ctx")
	trail, err := reg.Generate(ctx, "ctx", nil)
	if err != nil || trail[1].Title != "from ctx" {
		t.Errorf("trail = %v, %v", trail, err)
	}

	//nolint:staticcheck // a nil context must not panic
	if _, err := reg.Generate(nil, "home", nil); err != nil {
		t.Errorf("nil context: %v", err)
	}
}

func TestDefineValidatesAndReplaces(t *testing.T) {
	reg := breadcrumbs.NewRegistry()

	if err := reg.Define("", func(*breadcrumbs.Builder, breadcrumbs.Params) {}); !errors.Is(err, breadcrumbs.ErrInvalidDefinition) {
		t.Errorf("empty name: %v", err)
	}
	if err := reg.Define("x", nil); !errors.Is(err, breadcrumbs.ErrInvalidDefinition) {
		t.Errorf("nil func: %v", err)
	}

	define(t, reg, "b", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Push("first", "/") })
	define(t, reg, "a", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Push("x", "/") })
	define(t, reg, "b", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Push("second", "/") })

	trail, _ := reg.Generate(context.Background(), "b", nil)
	if trail[0].Title != "second" {
		t.Errorf("redefinition did not replace: %v", trail)
	}
	if got := strings.Join(reg.Names(), ","); got != "a,b" {
		t.Errorf("Names = %q", got)
	}
	if !reg.Exists("a") || reg.Exists("zzz") {
		t.Error("Exists is wrong")
	}
}

func TestBindings(t *testing.T) {
	reg := breadcrumbs.NewRegistry()
	reg.Bind("posts.show", "post")
	reg.Bind("posts.show", "article")

	if name, ok := reg.NameFor("posts.show"); !ok || name != "article" {
		t.Errorf("NameFor = %q, %v", name, ok)
	}
	if _, ok := reg.NameFor("other"); ok {
		t.Error("unbound key resolved")
	}
}

func TestRegistryIsSafeForConcurrentUse(t *testing.T) {
	reg := newRegistry(t)

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			define(t, reg, fmt.Sprintf("c%d", i), func(b *breadcrumbs.Builder, _ breadcrumbs.Params) { b.Parent("blog") })
			reg.Bind(fmt.Sprintf("k%d", i), "blog")
			if _, err := reg.Generate(context.Background(), "post", breadcrumbs.Params{"post": i}); err != nil {
				t.Error(err)
			}
			_ = reg.Names()
		}()
	}
	wg.Wait()
}

func TestBootstrapHTMLMarksTheCurrentPage(t *testing.T) {
	trail, _ := newRegistry(t).Generate(context.Background(), "post", breadcrumbs.Params{"post": 7})
	got := trail.HTML(breadcrumbs.HTMLOptions{})

	want := `<nav aria-label="breadcrumb"><ol class="breadcrumb">` +
		`<li class="breadcrumb-item"><a href="/">Home</a></li>` +
		`<li class="breadcrumb-item"><a href="/blog">Blog</a></li>` +
		`<li class="breadcrumb-item active" aria-current="page">Post 7</li></ol></nav>`
	if got != want {
		t.Errorf("html =\n%s\nwant\n%s", got, want)
	}
}

func TestTheLastCrumbCanBeLinkedAndTheLabelChanged(t *testing.T) {
	trail, _ := newRegistry(t).Generate(context.Background(), "blog", nil)
	got := trail.HTML(breadcrumbs.HTMLOptions{LinkCurrent: true, AriaLabel: `You "are" here`})

	if !strings.Contains(got, `<a href="/blog">Blog</a>`) || strings.Contains(got, "active") {
		t.Errorf("last crumb not linked: %s", got)
	}
	if !strings.Contains(got, `aria-label="You &quot;are&quot; here"`) {
		t.Errorf("label not escaped: %s", got)
	}
}

func TestIntermediateCrumbWithoutURLIsPlainText(t *testing.T) {
	trail := breadcrumbs.Trail{{Title: "A"}, {Title: "B", URL: "/b"}}
	got := trail.HTML(breadcrumbs.HTMLOptions{})

	if !strings.Contains(got, `<li class="breadcrumb-item">A</li>`) {
		t.Errorf("html = %s", got)
	}
}

func TestTailwindHTMLHasSeparatorsAndAriaCurrent(t *testing.T) {
	trail, _ := newRegistry(t).Generate(context.Background(), "blog", nil)
	got := trail.HTML(breadcrumbs.HTMLOptions{Style: breadcrumbs.StyleTailwind})

	for _, want := range []string{
		`<nav class="flex" aria-label="breadcrumb">`,
		`<li class="inline-flex items-center"><a href="/" class="text-sm`,
		`<svg class="rtl:rotate-180`,
		`<li aria-current="page"><div class="flex items-center">`,
		`<span class="text-sm font-medium text-gray-500`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("tailwind html lacks %q:\n%s", want, got)
		}
	}

	linked := trail.HTML(breadcrumbs.HTMLOptions{Style: breadcrumbs.StyleTailwind, LinkCurrent: true})
	if !strings.Contains(linked, `<a href="/blog" class=`) {
		t.Errorf("current page not linked: %s", linked)
	}

	single := breadcrumbs.Trail{{Title: "Only"}}.HTML(breadcrumbs.HTMLOptions{Style: breadcrumbs.StyleTailwind})
	if !strings.Contains(single, `<li class="inline-flex items-center" aria-current="page">`) {
		t.Errorf("single crumb = %s", single)
	}
}

func TestEmptyTrailRendersNothing(t *testing.T) {
	var trail breadcrumbs.Trail
	if got := trail.HTML(breadcrumbs.HTMLOptions{}); got != "" {
		t.Errorf("html = %q", got)
	}
}

func TestTitlesAndURLsAreEscapedAndScriptURLsAreNotLinked(t *testing.T) {
	tests := []struct {
		name   string
		url    string
		linked bool
	}{
		{"relative", "/a", true},
		{"query only", "?a=b", true},
		{"fragment", "#top", true},
		{"https", "https://example.com/x", true},
		{"mailto", "mailto:a@b.c", true},
		{"tel", "tel:+90", true},
		{"colon after slash", "/a:b", true},
		{"javascript", "javascript:alert(1)", false},
		{"upper javascript", "JaVaScRiPt:alert(1)", false},
		{"tabbed javascript", "java\tscript:alert(1)", false},
		{"leading space", "  javascript:alert(1)", false},
		{"leading control", "\x01javascript:alert(1)", false},
		{"data", "data:text/html,x", false},
		{"vbscript", "vbscript:x", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trail := breadcrumbs.Trail{{Title: "T", URL: tt.url}, {Title: "Last"}}
			got := trail.HTML(breadcrumbs.HTMLOptions{})
			if has := strings.Contains(got, "<a href="); has != tt.linked {
				t.Errorf("linked = %v, want %v: %s", has, tt.linked, got)
			}
		})
	}

	trail := breadcrumbs.Trail{{Title: `<b>&"'`, URL: `/x?a=1&b="2"`}, {Title: "Last"}}
	got := trail.HTML(breadcrumbs.HTMLOptions{})
	if !strings.Contains(got, `&lt;b&gt;&amp;&quot;&#39;`) || !strings.Contains(got, `/x?a=1&amp;b=&quot;2&quot;`) {
		t.Errorf("not escaped: %s", got)
	}
}

func TestStyleNamesParse(t *testing.T) {
	for in, want := range map[string]breadcrumbs.Style{
		"": breadcrumbs.StyleBootstrap5, "bootstrap5": breadcrumbs.StyleBootstrap5, " Bootstrap ": breadcrumbs.StyleBootstrap5,
		"bootstrap-5": breadcrumbs.StyleBootstrap5, "tailwind": breadcrumbs.StyleTailwind, "TailwindCSS": breadcrumbs.StyleTailwind,
	} {
		if got, err := breadcrumbs.ParseStyle(in); err != nil || got != want {
			t.Errorf("ParseStyle(%q) = %q, %v, want %q", in, got, err, want)
		}
	}

	if _, err := breadcrumbs.ParseStyle("foundation"); !errors.Is(err, breadcrumbs.ErrUnknownStyle) {
		t.Errorf("unknown style error = %v", err)
	}

	if err := (breadcrumbs.HTMLOptions{Style: "nope"}).Validate(); !errors.Is(err, breadcrumbs.ErrUnknownStyle) {
		t.Errorf("Validate = %v", err)
	}
	for _, s := range []breadcrumbs.Style{"", breadcrumbs.StyleBootstrap5, breadcrumbs.StyleTailwind} {
		if err := (breadcrumbs.HTMLOptions{Style: s}).Validate(); err != nil {
			t.Errorf("Validate(%q) = %v", s, err)
		}
	}

	// An unknown style renders as Bootstrap 5.
	if got := (breadcrumbs.Trail{{Title: "A"}}).HTML(breadcrumbs.HTMLOptions{Style: "nope"}); !strings.Contains(got, "ol class=\"breadcrumb\"") {
		t.Errorf("fallback html = %s", got)
	}
}

func TestJSONLDIsABreadcrumbListWithAbsoluteURLs(t *testing.T) {
	trail := breadcrumbs.Trail{
		{Title: "Home", URL: "/"},
		{Title: "Blog", URL: "/blog"},
		{Title: "External", URL: "https://other.test/x"},
		{Title: "Proto relative", URL: "//cdn.test/x"},
		{Title: "Current"},
	}

	data, err := json.Marshal(trail.JSONLD("https://example.com/"))
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["@context"] != "https://schema.org" || got["@type"] != "BreadcrumbList" {
		t.Errorf("document = %v", got)
	}

	items := got["itemListElement"].([]any)
	wantItems := []map[string]any{
		{"@type": "ListItem", "position": 1.0, "name": "Home", "item": "https://example.com/"},
		{"@type": "ListItem", "position": 2.0, "name": "Blog", "item": "https://example.com/blog"},
		{"@type": "ListItem", "position": 3.0, "name": "External", "item": "https://other.test/x"},
		{"@type": "ListItem", "position": 4.0, "name": "Proto relative", "item": "//cdn.test/x"},
		{"@type": "ListItem", "position": 5.0, "name": "Current"},
	}
	if len(items) != len(wantItems) {
		t.Fatalf("items = %v", items)
	}
	for i, want := range wantItems {
		if fmt.Sprint(items[i]) != fmt.Sprint(want) {
			t.Errorf("item %d = %v, want %v", i, items[i], want)
		}
	}
}

func TestJSONLDWithoutABaseKeepsRelativeURLs(t *testing.T) {
	list := breadcrumbs.Trail{{Title: "Home", URL: "/"}}.JSONLD("")
	if list.Items[0].Item != "/" {
		t.Errorf("item = %q", list.Items[0].Item)
	}

	empty := breadcrumbs.Trail(nil).JSONLD("")
	data, _ := json.Marshal(empty)
	if !strings.Contains(string(data), `"itemListElement":[]`) {
		t.Errorf("empty list = %s", data)
	}
}

func TestTheScriptElementCannotBeClosedEarly(t *testing.T) {
	trail := breadcrumbs.Trail{{Title: "</script><script>alert(1)</script> & \u2028", URL: "/x"}}
	got := trail.JSONLDScript("https://example.com")

	if !strings.HasPrefix(got, `<script type="application/ld+json">`) || !strings.HasSuffix(got, `</script>`) {
		t.Fatalf("script = %s", got)
	}
	body := strings.TrimSuffix(strings.TrimPrefix(got, `<script type="application/ld+json">`), `</script>`)
	for _, bad := range []string{"<", ">", "&", "\u2028"} {
		if strings.Contains(body, bad) {
			t.Errorf("body contains %q: %s", bad, body)
		}
	}

	var list breadcrumbs.BreadcrumbList
	if err := json.Unmarshal([]byte(body), &list); err != nil || !strings.HasPrefix(list.Items[0].Name, "</script>") {
		t.Errorf("round trip failed: %v %v", list, err)
	}
}

func TestTrailMarshalsForJSONAPIs(t *testing.T) {
	trail, _ := newRegistry(t).Generate(context.Background(), "post", breadcrumbs.Params{"post": 7})

	data, err := json.Marshal(trail)
	if err != nil {
		t.Fatal(err)
	}

	want := `[{"title":"Home","url":"/"},{"title":"Blog","url":"/blog"},{"title":"Post 7","url":"/posts/7","data":{"id":7}}]`
	if string(data) != want {
		t.Errorf("json = %s", data)
	}

	var back breadcrumbs.Trail
	if err := json.Unmarshal(data, &back); err != nil || len(back) != 3 {
		t.Errorf("unmarshal = %v, %v", back, err)
	}
}
