package purifier_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

func build(t *testing.T, p purifier.Profile) *purifier.Sanitizer {
	t.Helper()

	s, err := p.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	return s
}

const article = `<h2>Title</h2><p>Some <strong>bold</strong>, <em>italic</em> and <u>underlined</u> text with ` +
	`<a href="https://example.com/a?b=1&amp;c=2" title="Example">a link</a>.</p>` +
	`<ul><li>one</li><li>two</li></ul><blockquote>quote</blockquote><pre><code>x := 1</code></pre>` +
	`<img src="https://example.com/i.png" alt="pic" width="10" height="10">` +
	`<table><thead><tr><th scope="col">A</th></tr></thead><tbody><tr><td colspan="2">1</td></tr></tbody></table>`

func TestStandardKeepsOrdinaryMarkup(t *testing.T) {
	out := build(t, purifier.Standard()).Clean(article)

	for _, want := range []string{
		"<h2>Title</h2>",
		"<strong>bold</strong>",
		"<em>italic</em>",
		"<u>underlined</u>",
		`href="https://example.com/a?b=1&amp;c=2"`,
		`title="Example"`,
		"<ul><li>one</li><li>two</li></ul>",
		"<blockquote>quote</blockquote>",
		"<pre><code>x := 1</code></pre>",
		`src="https://example.com/i.png"`,
		`width="10"`,
		`<th scope="col">A</th>`,
		`<td colspan="2">1</td>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestStrictKeepsOnlyInlineFormatting(t *testing.T) {
	got := build(t, purifier.Strict()).Clean(
		`<h1>T</h1><p class="x">a <b>b</b><br><i>c</i> <a href="https://a.test">l</a><img src="https://a.test/i.png"></p>`)

	if want := `T<p>a <b>b</b><br><i>c</i> l</p>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTextRemovesAllMarkup(t *testing.T) {
	got := build(t, purifier.Text()).Clean(`<p>Hello <b>world</b></p><script>x()</script> &amp; more`)

	if want := "Hello world &amp; more"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCommentMarksLinksNofollow(t *testing.T) {
	got := build(t, purifier.Comment()).Clean(
		`<p>Hi <b>you</b> <a href="https://a.test" target="_blank" onclick="x()">link</a> <a href="/relative">rel</a><img src="https://a.test/i.png"></p>`)

	want := `<p>Hi <b>you</b> <a href="https://a.test" rel="nofollow noreferrer">link</a> rel</p>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestRichTextKeepsEditorOutput(t *testing.T) {
	got := build(t, purifier.RichText()).Clean(
		`<p class="lead" style="text-align: center; color: #333" lang="en">Intro</p>` +
			`<figure><img src="https://a.test/i.png" alt="x" loading="lazy"><figcaption>cap</figcaption></figure>` +
			`<details open><summary>s</summary>d</details>` +
			`<a href="https://a.test" target="_blank">out</a><a href="https://a.test" target="other">other</a>` +
			`<table border="1" width="100%"><tr><td align="center" valign="top">c</td></tr></table>` +
			`<p style="position:fixed" onclick="x()"><script>x()</script>`)

	for _, want := range []string{
		`<p class="lead" style="text-align: center; color: #333" lang="en">Intro</p>`,
		`<figure><img src="https://a.test/i.png" alt="x" loading="lazy"><figcaption>cap</figcaption></figure>`,
		`<details open="">`,
		`<a href="https://a.test" target="_blank" rel="noreferrer noopener">out</a>`,
		`<a href="https://a.test" rel="noreferrer">other</a>`,
		`border="1"`,
		`align="center"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "position") || strings.Contains(got, "script") || strings.Contains(got, "onclick") {
		t.Errorf("unsafe content kept: %s", got)
	}
}

func TestTagsAttributesAndClassesAreConfigurable(t *testing.T) {
	s := build(t, purifier.Empty().
		Tags("p", "span", "a").
		Attributes("a", "href").
		Attributes("*", "data-id", "class").
		Classes("span", "keep").
		URLSchemes("https"))

	cases := map[string]string{
		`<p data-id="1" class="any">x</p>`:      `<p data-id="1" class="any">x</p>`,
		`<span class="keep drop">x</span>`:      `<span class="keep">x</span>`,
		`<span class="drop">x</span>`:           `<span>x</span>`,
		`<span class="  keep   keep ">x</span>`: `<span class="keep keep">x</span>`,
		`<a href="http://a.test">x</a>`:         `x`,
		`<a href="https://a.test">x</a>`:        `<a href="https://a.test" rel="noreferrer">x</a>`,
		`<div>x</div>`:                          `x`,
	}
	for input, want := range cases {
		if got := s.Clean(input); got != want {
			t.Errorf("%s\n got  %s\n want %s", input, got, want)
		}
	}
}

func TestAClassListForEveryTagAppliesToEachAllowedTag(t *testing.T) {
	s := build(t, purifier.Empty().Tags("p", "b").Classes(purifier.AnyTag, "a").Classes("b", "b-only"))

	got := s.Clean(`<p class="a z">x</p><b class="a b-only">y</b><p class="z">n</p>`)
	if want := `<p class="a">x</p><b class="b-only">y</b><p>n</p>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestClassValuesAreEscapedAndNeverInjectable(t *testing.T) {
	s := build(t, purifier.Empty().Tags("p").Classes("p", `a"b`, "ok"))

	got := s.Clean(`<p class="ok a&quot;b zzz" onclick="x()">x</p>`)
	if strings.Contains(got, "onclick") || strings.Count(got, `"`) != 2 {
		t.Errorf("unsafe class output: %s", got)
	}
}

func TestAddAndRemoveTags(t *testing.T) {
	s := build(t, purifier.Strict().AddTags("S", " del ").RemoveTags("u"))

	if got, want := s.Clean(`<s>a</s><del>b</del><u>c</u>`), `<s>a</s><del>b</del>c`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestProfileMethodsDoNotChangeTheReceiver(t *testing.T) {
	base := purifier.Strict()
	_ = base.AddTags("div").AddAttributes("p", "title").Classes("p", "x").URLSchemes("ftp").StyleProperties("color")
	changed := base.AddTags("div")

	if got := strings.Join(base.AllowedTags(), ","); got != "b,br,em,i,p,strong,u" {
		t.Errorf("receiver changed: %s", got)
	}
	if len(changed.AllowedTags()) != len(base.AllowedTags())+1 {
		t.Errorf("copy did not change: %v", changed.AllowedTags())
	}
	if len(base.AllowedAttributes("p")) != 0 || len(base.AllowedURLSchemes()) != 0 {
		t.Error("receiver changed through shared maps or slices")
	}

	tags := base.AllowedTags()
	tags[0] = "hacked"
	if base.AllowedTags()[0] == "hacked" {
		t.Error("AllowedTags returns internal storage")
	}
}

func TestLinkRel(t *testing.T) {
	html := `<a href="https://a.test" rel="me">x</a>`
	cases := []struct {
		name string
		p    purifier.Profile
		want string
	}{
		{"default", purifier.Standard(), `<a href="https://a.test" rel="noreferrer">x</a>`},
		{"nofollow", purifier.Standard().NoFollow(true), `<a href="https://a.test" rel="nofollow noreferrer">x</a>`},
		{"no referrer", purifier.Standard().NoReferrer(false), `<a href="https://a.test">x</a>`},
		{"nofollow only", purifier.Standard().NoReferrer(false).NoFollow(true), `<a href="https://a.test" rel="nofollow">x</a>`},
	}
	for _, c := range cases {
		if got := build(t, c.p).Clean(html); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAuthorSuppliedRelCannotBeKeptByAllowingTheAttribute(t *testing.T) {
	s := build(t, purifier.Standard().AddAttributes("a", "rel").AddAttributes("*", "rel"))

	got := s.Clean(`<a href="https://a.test" rel="opener">x</a>`)
	if want := `<a href="https://a.test" rel="noreferrer">x</a>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTargetHandling(t *testing.T) {
	html := `<a href="https://a.test" target="_blank">a</a><a href="https://b.test" target="somewindow">b</a><a href="/c">c</a>`

	stripped := build(t, purifier.Standard()).Clean(html)
	if strings.Contains(stripped, "target") {
		t.Errorf("TargetStrip kept target: %s", stripped)
	}

	kept := build(t, purifier.Standard().Target(purifier.TargetKeep)).Clean(html)
	if strings.Count(kept, "target=") != 1 || strings.Contains(kept, "somewindow") {
		t.Errorf("TargetKeep: %s", kept)
	}
	if !strings.Contains(kept, `<a href="https://a.test" target="_blank" rel="noreferrer noopener">a</a>`) {
		t.Errorf("TargetKeep lost noopener: %s", kept)
	}

	forced := build(t, purifier.Standard().Target(purifier.TargetBlank)).Clean(html)
	if strings.Count(forced, `target="_blank"`) != 2 || strings.Count(forced, "noopener") != 2 {
		t.Errorf("TargetBlank: %s", forced)
	}
	if !strings.Contains(forced, `<a href="/c" rel="noreferrer">c</a>`) {
		t.Errorf("TargetBlank changed a relative link: %s", forced)
	}

	// A profile that opens new tabs never goes without noreferrer and noopener,
	// even when it asked for no referrer handling.
	bare := build(t, purifier.Standard().Target(purifier.TargetBlank).NoReferrer(false)).Clean(`<a href="https://a.test">a</a>`)
	if !strings.Contains(bare, "noopener") || !strings.Contains(bare, "noreferrer") {
		t.Errorf("target without noopener: %s", bare)
	}
}

func TestRelativeURLsCanBeDenied(t *testing.T) {
	html := `<a href="/docs">d</a><img src="a.png"><a href="https://a.test/x">e</a>`

	if got, want := build(t, purifier.Standard()).Clean(html),
		`<a href="/docs" rel="noreferrer">d</a><img src="a.png"><a href="https://a.test/x" rel="noreferrer">e</a>`; got != want {
		t.Errorf("allowed: got %s, want %s", got, want)
	}
	if got, want := build(t, purifier.Standard().AllowRelativeURLs(false)).Clean(html),
		`d<a href="https://a.test/x" rel="noreferrer">e</a>`; got != want {
		t.Errorf("denied: got %s, want %s", got, want)
	}
}

func TestCommentsCanBeKept(t *testing.T) {
	if got := build(t, purifier.Standard().KeepComments(true)).Clean("a<!-- note -->b"); got != "a<!-- note -->b" {
		t.Errorf("got %q", got)
	}
}

func TestIDsCanBePrefixed(t *testing.T) {
	s := build(t, purifier.Standard().AddAttributes("*", "id").IDPrefix("user-"))

	cases := map[string]string{
		`<p id="intro">x</p>`:              `<p id="user-intro">x</p>`,
		`<p id="user-intro">x</p>`:         `<p id="user-intro">x</p>`,
		`<p id="a&quot;b" title="t">x</p>`: `<p id="user-a&#34;b">x</p>`,
		`<a href="#intro" id="x">x</a>`:    `<a href="#intro" id="user-x" rel="noreferrer">x</a>`,
	}
	for input, want := range cases {
		if got := s.Clean(input); got != want {
			t.Errorf("%s\n got  %s\n want %s", input, got, want)
		}
	}

	// Without id in the allowed attributes the prefix has nothing to do.
	if got := build(t, purifier.Standard().IDPrefix("user-")).Clean(`<p id="x">y</p>`); got != "<p>y</p>" {
		t.Errorf("got %s", got)
	}
}

func TestMaxLengthCutsMarkupAndNeverExceedsTheLimit(t *testing.T) {
	html := `<p>The quick <b>brown fox</b> jumps over the lazy dog</p>`

	for limit := 1; limit <= len(html)+5; limit++ {
		out := build(t, purifier.Standard().MaxLength(limit)).Clean(html)

		if n := len([]rune(out)); n > limit {
			t.Errorf("limit %d: %d characters: %s", limit, n, out)
		}
		if strings.Count(out, "<b>") != strings.Count(out, "</b>") || strings.Count(out, "<p>") != strings.Count(out, "</p>") {
			t.Errorf("limit %d: unclosed tag: %s", limit, out)
		}
	}

	if got := build(t, purifier.Standard().MaxLength(1000)).Clean(html); got != html {
		t.Errorf("under the limit changed: %s", got)
	}
	if got := build(t, purifier.Standard().MaxLength(0)).Clean(html); got != html {
		t.Errorf("zero limit must mean no limit: %s", got)
	}
	if got := build(t, purifier.Text().MaxLength(9)).Clean(`<p>Hello there, world</p>`); got != "Hello the" {
		t.Errorf("got %q", got)
	}
}

func TestMaxLengthCountsCharactersAndDoesNotCutEntities(t *testing.T) {
	cases := []struct {
		limit int
		in    string
		want  string
	}{
		{4, "ağış üç", "ağış"},
		{7, "a &amp; b", "a &amp;"},
		{6, "a &amp; b", "a "},
		{9, "a &amp; b", "a &amp; b"},
		{3, "日本語のテキスト", "日本語"},
	}
	for _, c := range cases {
		if got := build(t, purifier.Text().MaxLength(c.limit)).Clean(c.in); got != c.want {
			t.Errorf("limit %d: %q -> %q, want %q", c.limit, c.in, got, c.want)
		}
	}
}

func TestMaxLengthAppliesInEscapeMode(t *testing.T) {
	out := build(t, purifier.Standard().Mode(purifier.ModeEscape).MaxLength(12)).Clean("<blink>a long text</blink>")

	if len([]rune(out)) > 12 || strings.Contains(out, "<") {
		t.Errorf("got %q", out)
	}
}

func TestBuildRejectsInvalidSettings(t *testing.T) {
	for name, p := range map[string]purifier.Profile{
		"negative length": purifier.Standard().MaxLength(-1),
		"unknown mode":    purifier.Standard().Mode(purifier.Mode(9)),
		"unknown target":  purifier.Standard().Target(purifier.Target(9)),
	} {
		if _, err := p.Build(); !errors.Is(err, purifier.ErrInvalidConfig) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestTheZeroProfileAllowsNothing(t *testing.T) {
	var p purifier.Profile

	if got := build(t, p).Clean(`<p onclick="x()">a<b>b</b><script>x()</script></p>`); got != "ab" {
		t.Errorf("got %q", got)
	}
}

func TestEmptyAndPlainInput(t *testing.T) {
	s := build(t, purifier.Standard())

	for input, want := range map[string]string{"": "", "plain": "plain", "a & b < c": "a &amp; b &lt; c", "ağış üç": "ağış üç"} {
		if got := s.Clean(input); got != want {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
	}
	if got := string(s.CleanBytes([]byte("<b>x</b><script>y</script>"))); got != "<b>x</b>" {
		t.Errorf("CleanBytes: %q", got)
	}
	if got := s.CleanBytes(nil); len(got) != 0 {
		t.Errorf("CleanBytes(nil): %q", got)
	}
}

func TestOptionsParseFromText(t *testing.T) {
	if m, err := purifier.ParseMode(" Escape "); err != nil || m != purifier.ModeEscape || m.String() != "escape" {
		t.Errorf("ParseMode: %v %v", m, err)
	}
	if m, err := purifier.ParseMode("strip"); err != nil || m != purifier.ModeStrip || m.String() != "strip" {
		t.Errorf("ParseMode: %v %v", m, err)
	}
	for text, want := range map[string]purifier.Target{"strip": purifier.TargetStrip, "KEEP": purifier.TargetKeep, "blank": purifier.TargetBlank} {
		got, err := purifier.ParseTarget(text)
		if err != nil || got != want || got.String() != strings.ToLower(text) {
			t.Errorf("ParseTarget(%q) = %v %v", text, got, err)
		}
	}

	_, err := purifier.ParseMode("sideways")
	var optionErr *purifier.OptionError
	if !errors.As(err, &optionErr) || optionErr.Kind != "mode" || optionErr.Value != "sideways" || !errors.Is(err, purifier.ErrInvalidConfig) {
		t.Errorf("ParseMode error: %v", err)
	}
	if _, err := purifier.ParseTarget("x"); !errors.Is(err, purifier.ErrInvalidConfig) {
		t.Errorf("ParseTarget error: %v", err)
	}
}

func TestParseAllowedReadsTheHTMLPurifierSyntax(t *testing.T) {
	p, err := purifier.ParseAllowed(" P , b,i, A[href|Title] ,img[src|alt|width|height],*[class],span[style] ,")
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(p.AllowedTags(), ","); got != "a,b,i,img,p,span" {
		t.Errorf("tags = %s", got)
	}
	if got := strings.Join(p.AllowedAttributes("a"), ","); got != "href,title" {
		t.Errorf("a attributes = %s", got)
	}

	out := build(t, p).Clean(
		`<p class="x" id="i" onclick="y()">hi <b>b</b><a href="https://a.test" title="t" target="_blank">l</a>` +
			`<img src="/a.png" alt="a" width="1"><div>d</div><span style="color:red">s</span></p><script>x()</script>`)
	want := `<p class="x">hi <b>b</b><a href="https://a.test" title="t" rel="noreferrer">l</a><img src="/a.png" alt="a" width="1">d<span>s</span></p>`
	if out != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}

	// style works once the CSS properties are listed, as with CSS.AllowedProperties.
	styled := build(t, p.StyleProperties("color")).Clean(`<span style="color:red;position:fixed">s</span>`)
	if styled != `<span style="color: red">s</span>` {
		t.Errorf("styled = %s", styled)
	}
}

func TestParseAllowedRejectsMalformedItems(t *testing.T) {
	for _, spec := range []string{"a[href", "a]href[", "a[-style]", "p.class", "a[hr ef", "a[]x", "a[href|]", "<p>", "a[hr!ef]"} {
		if _, err := purifier.ParseAllowed(spec); !errors.Is(err, purifier.ErrInvalidConfig) {
			t.Errorf("%q: %v", spec, err)
		}
	}
	if p, err := purifier.ParseAllowed(""); err != nil || len(p.AllowedTags()) != 0 {
		t.Errorf("empty spec: %v %v", p.AllowedTags(), err)
	}
}
