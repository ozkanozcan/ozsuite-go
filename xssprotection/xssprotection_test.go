package xssprotection_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/purifier"
	"github.com/ozkanozcan/ozsuite-go/xssprotection"
)

const script = "test<script>script</script>"

func mustNew(t *testing.T, opts ...xssprotection.Option) *xssprotection.Protector {
	t.Helper()

	p, err := xssprotection.New(opts...)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestCleanString(t *testing.T) {
	t.Parallel()

	p := mustNew(t)
	tests := []struct {
		name, in, out string
		found         bool
	}{
		{"script removed", script, "test", true},
		{"script only", "<script>alert(1)</script>", "", true},
		{"plain text", "hello world", "hello world", false},
		{"empty", "", "", false},
		{"allowed markup stays", "<b>bold</b> and <p>para</p>", "<b>bold</b> and <p>para</p>", false},
		{"upper case tags", "<B>bold</B>", "<B>bold</B>", false},
		{"self closing", "a<br/>b", "a<br/>b", false},
		{"ampersand", "Tom & Jerry", "Tom & Jerry", false},
		{"less than", "1 < 2 and 3 > 2", "1 < 2 and 3 > 2", false},
		{"quotes", `it's "quoted"`, `it's "quoted"`, false},
		{"entities", "a &amp; b &lt;i&gt;", "a &amp; b &lt;i&gt;", false},
		{"unicode", "café ☃ über", "café ☃ über", false},
		{"event handler", `<img src="x" onerror="alert(1)">`, `<img src="x">`, true},
		{"event handler unquoted", `<p onclick=x()>hi</p>`, `<p>hi</p>`, true},
		{"javascript link", `<a href="javascript:alert(1)">x</a>`, "x", true},
		{"iframe", `<iframe src="//evil.test"></iframe>ok`, "ok", true},
		{"style element", "<style>x{}</style>hi", "hi", true},
		{"unknown tag", "<blink>x</blink>", "x", true},
		{"comment", "a<!-- c -->b", "ab", true},
		{"broken tag", "x<y", "x", true},
		{"nul byte", "hello\x00world", "helloworld", true},
		{"url encoded control", "a%0bb", "ab", true},
		{"rebuilt encoded control", "a%%0b0bb", "ab", true},
		{"tab and newline stay", "a\tb\nc\r\nd", "a\tb\nc\r\nd", false},
		{"blade echo", "{{ $name }}", "", true},
		{"blade raw echo", "{!! $name !!}", "", true},
		{"blade triple echo", "{{{ $name }}}", "", true},
		{"blade with text", "d{{ $test }}", "d", true},
		{"blade escaped", "@{{ $x }}", "", true},
		{"blade newline", "a{{ $x }}\nb", "ab", true},
		{"blade same echo twice", "{{ $x }}-{{ $x }}", "-", true},
		{"tag rebuilt by control removal", "<\x00script>alert(1)</script>", "", true},
		{"echo rebuilt by tag removal", "{{<script></script> x}}", "", true},
		{"tag rebuilt by echo removal", "<sc{{ x }}ript>alert(1)</script>", "", true},
		{"tag that never ends", `<img src=x onerror=alert(1)`, "", true},
		{"single braces", "{ not an echo }", "{ not an echo }", false},
		{"unclosed echo", "{{ never closed", "{{ never closed", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, found := p.CleanString(tt.in)
			if out != tt.out || found != tt.found {
				t.Errorf("CleanString(%q) = %q, %v; want %q, %v", tt.in, out, found, tt.out, tt.found)
			}
		})
	}
}

func TestPartialReplacementEscapesText(t *testing.T) {
	t.Parallel()

	out, found := mustNew(t).CleanString("a & b <script>x()</script>")
	if !found || out != "a &amp; b " {
		t.Errorf("got %q, %v", out, found)
	}
}

func TestValueCompletelyReplacesByDefault(t *testing.T) {
	t.Parallel()

	p := mustNew(t)
	if !p.CompletelyReplaces() {
		t.Error("default should replace completely")
	}
	if got, found := p.Value("key", script); got != nil || !found {
		t.Errorf("Value = %v, %v", got, found)
	}
	if got, found := p.Value("key", "fine"); got != "fine" || found {
		t.Errorf("clean value: %v, %v", got, found)
	}
}

func TestValuePartialReplacement(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithCompletelyReplace(false))
	if got, found := p.Value("key", script); got != "test" || !found {
		t.Errorf("Value = %v, %v", got, found)
	}
}

func TestValueLeavesOtherTypesAlone(t *testing.T) {
	t.Parallel()

	p := mustNew(t)
	for _, value := range []any{nil, true, false, 1, int64(2), 3.14, float64(7), []any{script}, map[string]any{"a": script}} {
		got, found := p.Value("k", value)
		if found || !reflect.DeepEqual(got, value) {
			t.Errorf("Value(%#v) = %#v, %v", value, got, found)
		}
	}
}

func TestSkipKeys(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithSkipKeys("allow", "nested.allowed", "rows.*.html", " "))
	for key, wantFound := range map[string]bool{
		"key":            true,
		"allow":          false,
		"nested.key":     true,
		"nested.allowed": false,
		"rows.0.html":    false,
		"rows.7.html":    false,
		"rows.0.text":    true,
		"rows.0.html.x":  true,
		"allowed":        true,
	} {
		if _, found := p.Value(key, script); found != wantFound {
			t.Errorf("key %q: found = %v, want %v", key, found, wantFound)
		}
	}
}

func TestSkipKeyFunc(t *testing.T) {
	t.Parallel()

	var seen []any
	p := mustNew(t, xssprotection.WithSkipKeyFunc(func(key string, value any) bool {
		seen = append(seen, value)

		return key == "allow" || key == "nested.allowed"
	}), nil, xssprotection.WithSkipKeyFunc(nil))
	for key, wantFound := range map[string]bool{"key": true, "allow": false, "nested.allowed": false, "nested.key": true} {
		if _, found := p.Value(key, script); found != wantFound {
			t.Errorf("key %q: found = %v, want %v", key, found, wantFound)
		}
	}
	for _, value := range seen {
		if value != script {
			t.Errorf("the function saw %v", value)
		}
	}
}

func TestKeyMatches(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		pattern, key string
		want         bool
	}{
		{"a", "a", true}, {"a", "b", false}, {"a.b", "a.b", true}, {"a.*", "a.0", true},
		{"a.*", "a", false}, {"*", "a", true}, {"*", "a.b", false}, {"a.*.c", "a.1.c", true}, {"a.*.c", "a.1.d", false},
	} {
		if got := xssprotection.KeyMatches(tt.pattern, tt.key); got != tt.want {
			t.Errorf("KeyMatches(%q, %q) = %v", tt.pattern, tt.key, got)
		}
	}
}

func TestSkipsReportsWithoutCleaning(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithSkipKeys("a"))
	if !p.Skips("a", "x") || p.Skips("b", "x") {
		t.Error("Skips")
	}
}

func TestBladeEchoesAllowed(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithBladeEchoes(true))
	if !p.AllowsBladeEchoes() {
		t.Error("AllowsBladeEchoes")
	}
	if out, found := p.CleanString("{{ $x }} {!! $y !!}"); found || out != "{{ $x }} {!! $y !!}" {
		t.Errorf("got %q, %v", out, found)
	}
	if _, found := p.CleanString(script); !found {
		t.Error("scripts must still be found")
	}
}

func TestCustomBladeEchoTags(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithBladeEchoTags([2]string{"<%", "%>"}, [2]string{"[[", "]]"}))
	if out, found := p.CleanString("a[[ x ]]b"); !found || out != "ab" {
		t.Errorf("got %q, %v", out, found)
	}
	if out, found := p.CleanString("{{ x }}"); found || out != "{{ x }}" {
		t.Errorf("default tags should be gone: %q, %v", out, found)
	}
}

func TestProfile(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithProfile("text"))
	if p.Profile() != "text" {
		t.Errorf("Profile = %q", p.Profile())
	}
	if out, found := p.CleanString("<b>bold</b>"); !found || out != "bold" {
		t.Errorf("text profile: %q, %v", out, found)
	}
	if mustNew(t).Profile() != "default" {
		t.Error("default profile")
	}
}

func TestWithPurifier(t *testing.T) {
	t.Parallel()

	pur := purifier.MustNew(purifier.WithProfile("blog", purifier.Standard().AddTags("section")))
	p := mustNew(t, xssprotection.WithPurifier(pur), xssprotection.WithProfile("blog"))
	if out, found := p.CleanString("<section>x</section>"); found || out != "<section>x</section>" {
		t.Errorf("got %q, %v", out, found)
	}
	if _, found := mustNew(t).CleanString("<section>x</section>"); !found {
		t.Error("section is not allowed by the default profile")
	}
}

func TestEvilTagsAndAttributes(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithEvilTags("video", "b"), xssprotection.WithEvilAttributes("href", "Class"))
	for in, want := range map[string]string{
		"<b>x</b>":                       "x",
		`<a href="https://a.test">x</a>`: "x",
		`<p class="c">x</p>`:             "<p>x</p>",
		"<i>x</i>":                       "<i>x</i>",
	} {
		out, found := p.CleanString(in)
		if in == "<i>x</i>" {
			if found || out != want {
				t.Errorf("%q: %q, %v", in, out, found)
			}
			continue
		}
		if !found {
			t.Errorf("%q should be found, got %q", in, out)
		}
		if strings.Contains(in, "href") {
			// The link may stay as a bare anchor or vanish: no href survives.
			if strings.Contains(out, "href") {
				t.Errorf("%q kept href: %q", in, out)
			}
			continue
		}
		if out != want {
			t.Errorf("%q = %q, want %q", in, out, want)
		}
	}
}

func TestNewErrors(t *testing.T) {
	t.Parallel()

	for name, opts := range map[string][]xssprotection.Option{
		"unknown profile":    {xssprotection.WithProfile("nope")},
		"empty blade tag":    {xssprotection.WithBladeEchoTags([2]string{"", "}}"})},
		"evil with purifier": {xssprotection.WithPurifier(purifier.MustNew()), xssprotection.WithEvilTags("b")},
	} {
		if _, err := xssprotection.New(opts...); !errors.Is(err, xssprotection.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := xssprotection.New(xssprotection.WithProfile("nope")); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("unknown profile should wrap the purifier error: %v", err)
	}
}

func TestMustNewPanicsOnInvalidConfig(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Error("MustNew should panic")
		}
	}()
	xssprotection.MustNew(xssprotection.WithProfile("nope"))
}

func TestCleanMap(t *testing.T) {
	t.Parallel()

	p := mustNew(t, xssprotection.WithSkipKeys("nested.allowed"))
	input := map[string]any{
		"key":   script,
		"clean": "fine",
		"yes":   true,
		"pi":    3.14,
		"null":  nil,
		"nested": map[string]any{
			"key":     script,
			"allowed": script,
		},
		"list":    []any{"ok", script, map[string]any{"deep": script}},
		"strings": []string{"ok", script},
		"labels":  map[string]string{"a": script, "b": "ok"},
	}
	out, res := p.CleanMap(input)

	wantKeys := []string{"key", "labels.a", "list.1", "list.2.deep", "nested.key", "strings.1"}
	if !reflect.DeepEqual(res.Keys, wantKeys) || !res.Found() {
		t.Errorf("keys = %v, want %v", res.Keys, wantKeys)
	}
	if res.Original["key"] != script || res.Original["list.1"] != script || res.Original["labels.a"] != script {
		t.Errorf("originals = %v", res.Original)
	}
	if out["key"] != nil || out["clean"] != "fine" || out["yes"] != true || out["pi"] != 3.14 || out["null"] != nil {
		t.Errorf("scalars: %v", out)
	}
	nested := out["nested"].(map[string]any)
	if nested["key"] != nil || nested["allowed"] != script {
		t.Errorf("nested: %v", nested)
	}
	list := out["list"].([]any)
	if list[0] != "ok" || list[1] != nil || list[2].(map[string]any)["deep"] != nil {
		t.Errorf("list: %v", list)
	}
	if got := out["strings"].([]string); got[0] != "ok" || got[1] != "" {
		t.Errorf("strings: %v", got)
	}
	if got := out["labels"].(map[string]string); got["a"] != "" || got["b"] != "ok" {
		t.Errorf("labels: %v", got)
	}

	// The input is not modified.
	if input["key"] != script || input["nested"].(map[string]any)["key"] != script {
		t.Error("CleanMap changed its input")
	}
}

func TestCleanMapPartialReplacement(t *testing.T) {
	t.Parallel()

	out, res := mustNew(t, xssprotection.WithCompletelyReplace(false)).CleanMap(map[string]any{
		"a": script, "l": []string{script},
	})
	if out["a"] != "test" || out["l"].([]string)[0] != "test" || len(res.Keys) != 2 {
		t.Errorf("out = %v, res = %v", out, res)
	}
}

func TestCleanMapNothingFound(t *testing.T) {
	t.Parallel()

	out, res := mustNew(t).CleanMap(map[string]any{"a": "b", "n": 1})
	if res.Found() || len(res.Keys) != 0 || out["a"] != "b" {
		t.Errorf("out = %v, res = %v", out, res)
	}
	if out, _ := mustNew(t).CleanMap(nil); out != nil {
		t.Errorf("nil map: %v", out)
	}
}

func TestListIndexesPastNine(t *testing.T) {
	t.Parallel()

	list := make([]any, 12)
	for i := range list {
		list[i] = "ok"
	}
	list[11] = script
	_, res := mustNew(t).CleanMap(map[string]any{"l": list})
	if !reflect.DeepEqual(res.Keys, []string{"l.11"}) {
		t.Errorf("keys = %v", res.Keys)
	}
}

func FuzzCleanString(f *testing.F) {
	for _, seed := range []string{"", script, "<img src=x onerror=1>", "{{ a }}", "%0b", "a<b", "<<>>", "&#x3C;script&#x3E;"} {
		f.Add(seed)
	}
	p := xssprotection.MustNew()
	f.Fuzz(func(t *testing.T, in string) {
		out, found := p.CleanString(in)
		if !found && out != in {
			t.Fatalf("unchanged input changed: %q -> %q", in, out)
		}
		// Cleaning is idempotent: clean output is clean.
		again, foundAgain := p.CleanString(out)
		if foundAgain || again != out {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, out, again)
		}
	})
}
