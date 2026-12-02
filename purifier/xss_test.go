package purifier_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

type namedProfile struct {
	name    string
	profile purifier.Profile
}

func profilesUnderTest() []namedProfile {
	return []namedProfile{
		{"standard", purifier.Standard()},
		{"strict", purifier.Strict()},
		{"comment", purifier.Comment()},
		{"rich-text", purifier.RichText()},
		{"text", purifier.Text()},
		{"standard+escape", purifier.Standard().Mode(purifier.ModeEscape)},
		{"rich-text+escape", purifier.RichText().Mode(purifier.ModeEscape)},
		{"rich-text+blank", purifier.RichText().Target(purifier.TargetBlank)},
		{"standard+prefix+classes", purifier.Standard().AddAttributes("*", "id", "class").Classes("p", "a").IDPrefix("u-")},
		// Everything a developer could try to allow, including attributes
		// that would be dangerous on their own.
		{"hostile-config", purifier.RichText().
			AddTags("script", "style", "svg", "iframe", "math", "object").
			AddAttributes("*", "onclick", "onerror", "onload", "srcdoc", "formaction", "rel").
			AddAttributes("a", "onfocus", "rel", "target").
			URLSchemes("http", "https", "javascript", "vbscript")},
	}
}

// withoutValues returns the markup with the content of quoted attribute values removed.
func withoutValues(markup string) string {
	var out strings.Builder
	var quote rune
	for _, r := range markup {
		switch {
		case quote == 0 && (r == '"' || r == '\''):
			quote = r
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0:
			out.WriteRune(r)
		}
	}

	return out.String()
}

// liveTags returns only what a browser would parse as a tag: the text between
// a literal "<" and ">". Escaped markup (&lt;iframe&gt;) is inert text and may
// mention anything.
func liveTags(markup string) string {
	var live strings.Builder
	inside := false
	for _, r := range markup {
		switch {
		case r == '<':
			inside = true
		case r == '>' && inside:
			inside = false
			live.WriteByte(' ')
		case inside:
			live.WriteRune(r)
		}
	}

	return live.String()
}

var handlers = []string{"onerror=", "onload=", "onclick=", "onmouseover=", "onfocus=", "onbegin=", "ontoggle="}

func assertClean(t *testing.T, name, vector, output string) {
	t.Helper()

	lowered := strings.ToLower(output)
	live := liveTags(lowered)
	attributes := withoutValues(live)

	for _, handler := range handlers {
		if strings.Contains(attributes, handler) {
			t.Fatalf("profile %q kept %q\ninput:  %q\noutput: %q", name, handler, vector, output)
		}
	}
	for _, needle := range forbidden() {
		haystack := live
		if strings.HasPrefix(needle, "<") {
			haystack = lowered
		}
		if strings.Contains(haystack, needle) {
			t.Fatalf("profile %q kept %q\ninput:  %q\noutput: %q", name, needle, vector, output)
		}
	}
}

func TestNoProfileLetsAVectorThrough(t *testing.T) {
	for _, np := range profilesUnderTest() {
		s, err := np.profile.Build()
		if err != nil {
			t.Fatal(err)
		}
		for _, vector := range vectors() {
			assertClean(t, np.name, vector, s.Clean(vector))
		}
	}
}

func TestCleaningIsIdempotent(t *testing.T) {
	for _, np := range profilesUnderTest() {
		s, err := np.profile.Build()
		if err != nil {
			t.Fatal(err)
		}
		for _, vector := range vectors() {
			once := s.Clean(vector)
			if twice := s.Clean(once); once != twice {
				t.Errorf("profile %q is not idempotent for %q\nonce:  %q\ntwice: %q", np.name, vector, once, twice)
			}
		}
	}
}

func TestOutputIsWellNested(t *testing.T) {
	// Every start tag in the output has its end tag, so a cleaned fragment
	// cannot leak formatting into the page around it.
	s, _ := purifier.RichText().Build()
	for _, input := range []string{"<b><i>x", "<p><b>x</p></b>", "</div></p>x", "<ul><li>a<li>b", "<table><tr><td>x"} {
		out := s.Clean(input)
		for _, tag := range []string{"b", "i", "p", "ul", "li", "table", "tr", "td"} {
			if strings.Count(out, "<"+tag+">") != strings.Count(out, "</"+tag+">") {
				t.Errorf("unbalanced <%s> for %q: %q", tag, input, out)
			}
		}
	}
}

func TestScriptContentIsRemovedNotShown(t *testing.T) {
	s, _ := purifier.Standard().Build()

	for _, input := range []string{
		"a<script>alert(1)</script>b",
		"a<style>body{color:red}</style>b",
		"a<svg><title>secret</title></svg>b",
		"a<iframe>fallback</iframe>b",
		"a<template>x</template>b",
		"a<math><mi>x</mi></math>b",
	} {
		if got := s.Clean(input); got != "ab" {
			t.Errorf("%q -> %q, want %q", input, got, "ab")
		}
	}
}

func TestEventHandlersAreRemovedButTheElementStays(t *testing.T) {
	s, _ := purifier.Standard().Build()

	if got := s.Clean(`<p onclick="x()" title="t">hi</p>`); got != `<p>hi</p>` {
		t.Errorf("got %q", got)
	}
	if got := s.Clean(`<img src="https://a.test/i.png" onerror="x()" alt="a">`); got != `<img src="https://a.test/i.png" alt="a">` {
		t.Errorf("got %q", got)
	}
}

func TestDangerousURLSchemesAreRemovedFromLinksAndImages(t *testing.T) {
	s, _ := purifier.Standard().Build()

	for _, input := range []string{
		`<a href="javascript:alert(1)">x</a>`,
		`<a href="JaVaScRiPt:alert(1)">x</a>`,
		`<a href="&#106;avascript:alert(1)">x</a>`,
		`<a href="jav&#x09;ascript:alert(1)">x</a>`,
		`<a href=" javascript:alert(1)">x</a>`,
		`<a href="vbscript:msgbox(1)">x</a>`,
		`<a href="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">x</a>`,
		`<img src="javascript:alert(1)">`,
		`<img src="data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=">`,
	} {
		out := strings.ToLower(s.Clean(input))
		for _, bad := range []string{"javascript", "vbscript", "data:", "href=", "src="} {
			if strings.Contains(out, bad) {
				t.Errorf("%q kept %q: %q", input, bad, out)
			}
		}
	}
}

func TestJavascriptStaysBlockedEvenWhenAProfileListsIt(t *testing.T) {
	s, _ := purifier.Standard().URLSchemes("http", "https", "javascript", "vbscript", "JavaScript").Build()

	for _, input := range []string{`<a href="javascript:alert(1)">x</a>`, `<a href="VBScript:x">x</a>`, `<img src="javascript:x">`} {
		if out := s.Clean(input); strings.Contains(strings.ToLower(out), "script:") {
			t.Errorf("%q -> %q", input, out)
		}
	}
	if out := s.Clean(`<a href="https://a.test">x</a>`); !strings.Contains(out, `href="https://a.test"`) {
		t.Errorf("https link lost: %q", out)
	}
}

func TestDataURLsNeedAnExplicitOptIn(t *testing.T) {
	input := `<img src="data:image/png;base64,AAAA"><a href="data:text/plain,hi">x</a>`
	standard, _ := purifier.Standard().Build()
	optIn, _ := purifier.Standard().URLSchemes("http", "https", "data").Build()

	if out := standard.Clean(input); strings.Contains(out, "data:") {
		t.Errorf("data: kept by default: %q", out)
	}
	if out := optIn.Clean(input); !strings.Contains(out, `src="data:image/png;base64,AAAA"`) {
		t.Errorf("data: not kept after opt-in: %q", out)
	}
}

func TestBlockedTagsStayBlockedEvenWhenAProfileAllowsThem(t *testing.T) {
	s, _ := purifier.Standard().
		AddTags("script", "style", "iframe", "object", "embed", "svg", "math", "template", "link", "meta", "base").
		Build()

	input := `<script>x()</script><style>p{}</style><iframe src="https://a.test"></iframe><object data="x"></object>` +
		`<embed src="x"><svg></svg><math></math><template>t</template><link href="x"><meta charset="x"><base href="x">ok`
	if got := s.Clean(input); got != "ok" {
		t.Errorf("got %q", got)
	}
}

func TestEventAndURLAttributesStayBlockedEvenWhenAProfileAllowsThem(t *testing.T) {
	s, _ := purifier.Standard().
		AddTags("form", "button", "input", "video", "source", "object").
		AddAttributes("*", "onclick", "onfocus", "srcdoc", "rel", "formaction", "action", "poster", "srcset", "background", "ping").
		AddAttributes("form", "action", "target").
		AddAttributes("button", "formaction").
		AddAttributes("video", "poster", "src").
		AddAttributes("input", "src", "type").
		AddAttributes("p", "href", "src", "cite").
		URLSchemes("http", "https").
		Build()

	input := `<p onclick=x() onfocus=x() srcdoc=x rel=opener href="javascript:x" src="javascript:x" cite="javascript:x">a</p>` +
		`<form action="javascript:x" target="_top"><button formaction="javascript:x" ping="x">b</button></form>` +
		`<video poster="javascript:x" src="javascript:x" srcset="javascript:x"></video><input src="javascript:x" type="image" background="javascript:x">`
	out := strings.ToLower(s.Clean(input))

	for _, bad := range []string{"onclick", "onfocus", "srcdoc", "opener", "javascript", "formaction", "action=", "poster", "srcset", "ping", "background", "target", "href=", "cite="} {
		if strings.Contains(out, bad) {
			t.Errorf("kept %q: %s", bad, out)
		}
	}
}

func TestStyleAttributesAreFilteredByPropertyAndValue(t *testing.T) {
	s, _ := purifier.RichText().Build()

	cases := map[string]string{
		`<p style="text-align: center; color: #333">x</p>`:                           `<p style="text-align: center; color: #333">x</p>`,
		`<p style="color: red; position: fixed; width: 100%">x</p>`:                  `<p style="color: red; width: 100%">x</p>`,
		`<p style="background-color: url(javascript:alert(1))">x</p>`:                `<p>x</p>`,
		`<p style="width: expression(alert(1))">x</p>`:                               `<p>x</p>`,
		`<p style="color: red; behavior: url(x.htc)">x</p>`:                          `<p style="color: red">x</p>`,
		`<p style="-moz-binding: url(x)">x</p>`:                                      `<p>x</p>`,
		`<p style="font-family: 'Courier New'; color: red">x</p>`:                    `<p style="font-family: &#39;Courier New&#39;; color: red">x</p>`,
		`<p style="background-color: red\3b background: url(x)">x</p>`:               `<p>x</p>`,
		`<p style="width: 10px/* x */">x</p>`:                                        `<p>x</p>`,
		`<p style="color:red" onclick="x()">x</p>`:                                   `<p style="color: red">x</p>`,
		`<p style="background: url(https://a.test/i.png)">x</p>`:                     `<p>x</p>`,
		`<p style="color: red; background-color: blue">x</p>`:                        `<p style="color: red; background-color: blue">x</p>`,
		`<p style="margin: 0 auto 10px">x</p>`:                                       `<p style="margin: 0 auto 10px">x</p>`,
		`<p style="color: red; width: 1px; height: calc(1px + expression(1))">x</p>`: `<p style="color: red; width: 1px">x</p>`,
	}
	for input, want := range cases {
		if got := s.Clean(input); got != want {
			t.Errorf("%s\n got:  %s\n want: %s", input, got, want)
		}
	}

	// Without style properties the attribute never survives, even when listed.
	plain, _ := purifier.Standard().AddAttributes("*", "style").Build()
	if got := plain.Clean(`<p style="color: red">x</p>`); got != "<p>x</p>" {
		t.Errorf("style kept without properties: %q", got)
	}
}

func TestMalformedNestingIsRepairedWithoutLosingSafety(t *testing.T) {
	s, _ := purifier.Standard().Build()

	cases := map[string]string{
		"<b><i>x</b></i>":                       "<b><i>x</i></b>",
		"<p>unclosed":                           "<p>unclosed</p>",
		"stray</p></b>end":                      "strayend",
		"<div><p>a</div>b":                      "<div><p>a</p></div>b",
		`<p title="">a</p><script>x()</script>`: "<p>a</p>",
		"<<script>script>x()<</script>/script>": "&lt;/script&gt;",
	}
	for input, want := range cases {
		got := s.Clean(input)
		if got != want {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
		if strings.Contains(strings.ToLower(liveTags(got)), "script") {
			t.Errorf("%q kept a live script tag: %q", input, got)
		}
	}
}

func TestCommentsAreRemoved(t *testing.T) {
	s, _ := purifier.Standard().Build()

	for _, input := range []string{
		"a<!-- note -->b",
		"<!--[if gte IE 4]><script>alert(1)</script><![endif]-->",
		"<!-- --><script>alert(1)</script><!-- -->",
	} {
		if out := s.Clean(input); strings.Contains(out, "<!--") || strings.Contains(out, "script") {
			t.Errorf("%q -> %q", input, out)
		}
	}
}

func TestEscapeModeShowsDisallowedMarkupAsText(t *testing.T) {
	s, _ := purifier.Standard().Mode(purifier.ModeEscape).Build()

	cases := map[string]string{
		"<blink>hi</blink>":                             "&lt;blink&gt;hi&lt;/blink&gt;",
		"<b>ok</b><blink>x</blink>":                     "<b>ok</b>&lt;blink&gt;x&lt;/blink&gt;",
		`<a href="https://a.test" title="a>b">l</a><u>`: `<a href="https://a.test" title="a&gt;b" rel="noreferrer">l</a><u></u>`,
		"<script>alert(1)</script>":                     "&lt;script&gt;alert(1)&lt;/script&gt;",
		"1 < 2 and <3":                                  "1 &lt; 2 and &lt;3",
	}
	for input, want := range cases {
		if got := s.Clean(input); got != want {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
	}
}

func TestStripModeIsTheDefaultAndKeepsTheText(t *testing.T) {
	s, _ := purifier.Standard().Build()

	if got := s.Clean("<blink>hi</blink>"); got != "hi" {
		t.Errorf("got %q", got)
	}
}

func TestHugeAndDeeplyNestedInputDoesNotOverflow(t *testing.T) {
	s, _ := purifier.Standard().Build()

	deep := strings.Repeat("<div>", 50_000) + "x" + strings.Repeat("</div>", 50_000)
	if out := s.Clean(deep); strings.Count(out, "<div>") != 50_000 || strings.Count(out, "</div>") != 50_000 {
		t.Errorf("deep nesting lost: %d/%d", strings.Count(out, "<div>"), strings.Count(out, "</div>"))
	}
	if out := s.Clean(strings.Repeat("<div>", 50_000)); strings.Count(out, "</div>") != 50_000 {
		t.Error("unclosed deep nesting was not closed")
	}
	if out := s.Clean(strings.Repeat("</b>", 200_000)); out != "" {
		t.Errorf("stray end tags kept: %d bytes", len(out))
	}
	if out := s.Clean(strings.Repeat("<", 100_000)); strings.Contains(out, "<") {
		t.Errorf("raw < kept")
	}
	if out := s.Clean(strings.Repeat("&amp;", 100_000)); len(out) != 500_000 {
		t.Errorf("entities changed: %d", len(out))
	}
}

func TestEveryVectorIsCleanedUnderEveryPresetThroughAPurifier(t *testing.T) {
	p := purifier.MustNew()
	for _, name := range p.Profiles() {
		for _, vector := range vectors() {
			out, err := p.CleanWith(vector, name)
			if err != nil {
				t.Fatal(err)
			}
			assertClean(t, fmt.Sprint("purifier/", name), vector, out)
		}
	}
}

func FuzzClean(f *testing.F) {
	for _, vector := range vectors() {
		f.Add(vector)
	}
	f.Add("<p class=\"a\" id=\"b\">x</p>")

	s, err := purifier.RichText().Classes("p", "a").AddAttributes("*", "id").IDPrefix("u-").Build()
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, input string) {
		out := s.Clean(input)
		lowered := strings.ToLower(out)
		attributes := withoutValues(liveTags(lowered))
		for _, handler := range handlers {
			if strings.Contains(attributes, handler) {
				t.Fatalf("kept %q\ninput:  %q\noutput: %q", handler, input, out)
			}
		}
		for _, needle := range forbidden() {
			if strings.HasPrefix(needle, "<") && strings.Contains(lowered, needle) {
				t.Fatalf("kept %q\ninput:  %q\noutput: %q", needle, input, out)
			}
		}
		if again := s.Clean(out); again != out {
			t.Fatalf("not idempotent\ninput: %q\nonce:  %q\ntwice: %q", input, out, again)
		}
	})
}
