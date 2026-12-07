package purifier_test

import (
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

func site() purifier.Profile {
	return purifier.Standard().
		ExternalLinkRel("noopener").
		InternalHosts("example.com", "www.example.com")
}

func clean(t *testing.T, p purifier.Profile, html string) string {
	t.Helper()

	s, err := p.Build()
	if err != nil {
		t.Fatal(err)
	}

	return s.Clean(html)
}

// rels returns the rel of every <a> in html, in order ("-" when it has none).
func rels(t *testing.T, html string) []string {
	t.Helper()

	var out []string
	for _, part := range strings.Split(html, "<a")[1:] {
		tag := part[:strings.IndexByte(part, '>')]
		rel := "-"
		if _, after, ok := strings.Cut(tag, `rel="`); ok {
			rel = after[:strings.IndexByte(after, '"')]
		}
		out = append(out, rel)
	}

	return out
}

func relOf(t *testing.T, p purifier.Profile, href string) string {
	t.Helper()

	got := rels(t, clean(t, p, `<a href="`+href+`">x</a>`))
	if len(got) != 1 {
		t.Fatalf("href %q: want one link, got %v", href, got)
	}

	return got[0]
}

func TestExternalLinkRelOnlyTouchesExternalLinks(t *testing.T) {
	html := `<p><a href="https://example.org/x">a</a> <a href="https://example.com/blog">b</a> <a href="https://www.example.com">c</a> ` +
		`<a href="/blog/">d</a> <a href="#top">e</a> <a href="?page=2">f</a> <a href="blog/post">g</a> <a href="../up">h</a> ` +
		`<a href="mailto:me@example.org">i</a> <a href="tel:+900000000">j</a></p>`
	want := `<p><a href="https://example.org/x" rel="noopener">a</a> <a href="https://example.com/blog">b</a> <a href="https://www.example.com">c</a> ` +
		`<a href="/blog/">d</a> <a href="#top">e</a> <a href="?page=2">f</a> <a href="blog/post">g</a> <a href="../up">h</a> ` +
		`<a href="mailto:me@example.org">i</a> <a href="tel:+900000000">j</a></p>`

	if got := clean(t, site(), html); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestInternalHostsAreComparedWithoutCasePortUserInfoOrTrailingDot(t *testing.T) {
	p := site().URLSchemes("http", "https", "ftp", "mailto", "tel")

	for _, href := range []string{
		"HTTPS://Example.COM/x",
		"http://www.example.com/x",
		"https://example.com:8443/x",
		"https://example.com./x",
		"https://user:pass@example.com/x",
		"//example.com/x",
		"//WWW.example.com",
		`\\example.com/x`,
		`/\example.com/x`,
		`https:\\example.com/x`,
		"https:///example.com/x",
		"  https://example.com/x  ",
		"ftp://example.com/file",
		"https://example.com",
	} {
		if got := relOf(t, p, href); got != "-" {
			t.Errorf("%q should be internal, rel=%q", href, got)
		}
	}
}

func TestLookalikeAndTrickyHostsAreExternal(t *testing.T) {
	p := site().URLSchemes("http", "https", "ftp", "data")

	for _, href := range []string{
		"https://example.com.evil.test/",
		"https://evil.test/example.com",
		"https://evil.test/?u=https://example.com",
		"https://evil.test#example.com",
		"https://example.com@evil.test/",
		"https://example.com:80@evil.test/",
		"https://sub.example.com/",
		"https://notexample.com/",
		"https://example.co/",
		"//evil.test/x",
		`https:\\evil.test/x`,
		"https://[::1]/x",
		"http://127.0.0.1/x",
		"https://example.com:99999/",
		"https://exämple.com/",
		"ftp://evil.test/file",
		"data:text/plain,hi",
		// The meaning of a scheme without two slashes depends on the page.
		"https:example.com",
		"https:/example.com",
	} {
		if got := relOf(t, p, href); got != "noopener" {
			t.Errorf("%q should be external, rel=%q", href, got)
		}
	}
}

func TestInternationalizedHostsAreComparedAsWritten(t *testing.T) {
	p := purifier.Standard().ExternalLinkRel("noopener").InternalHosts("Bücher.example", "xn--bcher-kva.example")

	for href, want := range map[string]string{
		"https://bücher.example/":         "-",
		"https://BÜCHER.example/":         "noopener",
		"https://bücher.EXAMPLE/":         "-",
		"https://xn--bcher-kva.example/":  "-",
		"https://books.example/":          "noopener",
		"https://b%C3%BCcher.example/":    "-",
		"https://b%FCcher.example/":       "noopener",
		"https://bücher.example.evil.te/": "noopener",
	} {
		if got := relOf(t, p, href); got != want {
			t.Errorf("%q: rel=%q, want %q", href, got, want)
		}
	}
}

func TestInternalHostsCanBeGivenAsURLsAndBadEntriesAreIgnored(t *testing.T) {
	p := purifier.Standard().ExternalLinkRel("noopener").
		InternalHosts("https://Example.com/path", "  ", "", "a.test:8080", "[::1]", "bad host", "x%zz.test")

	for href, want := range map[string]string{
		"https://example.com/x": "-",
		"https://a.test/":       "-",
		"https://b.test/":       "noopener",
	} {
		if got := relOf(t, p, href); got != want {
			t.Errorf("%q: rel=%q, want %q", href, got, want)
		}
	}
}

func TestWithoutInternalHostsEveryAbsoluteLinkIsExternal(t *testing.T) {
	p := purifier.Standard().ExternalLinkRel("noopener")

	if got := relOf(t, p, "https://example.com/"); got != "noopener" {
		t.Errorf("rel=%q", got)
	}
	if got := relOf(t, p, "/relative"); got != "-" {
		t.Errorf("rel=%q", got)
	}
	// The host list alone does nothing.
	if got := relOf(t, purifier.Standard().InternalHosts("example.com"), "https://other.test/"); got != "noreferrer" {
		t.Errorf("rel=%q", got)
	}
}

func TestMailtoAndTelAreInternalAndOtherHostlessSchemesAreNot(t *testing.T) {
	p := site().URLSchemes("http", "https", "mailto", "tel", "data")

	for href, want := range map[string]string{
		"mailto:me@example.org": "-",
		"MAILTO:me@example.org": "-",
		"tel:+900000000":        "-",
		"data:text/plain,hi":    "noopener",
		"mailto://evil.test/":   "noopener",
	} {
		if got := relOf(t, p, href); got != want {
			t.Errorf("%q: rel=%q, want %q", href, got, want)
		}
	}
}

func TestALinkWithoutAUsableHrefGetsNoExternalValue(t *testing.T) {
	html := `<a href="https://example.org">a</a><a name="x">b</a><a href="/c">c</a><a href="javascript:alert(1)">d</a><a href="https://example.org">e</a><a title="t">f</a>`
	got := clean(t, purifier.RichText().ExternalLinkRel("noopener"), html)
	want := `<a href="https://example.org" rel="noopener">a</a>b<a href="/c">c</a>d<a href="https://example.org" rel="noopener">e</a><a title="t">f</a>`

	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestExternalLinkRelReplacesTheLinkWideRel(t *testing.T) {
	html := `<a href="https://example.org">a</a><a href="/b">b</a>`

	for name, tc := range map[string]struct {
		profile purifier.Profile
		want    string
	}{
		"default noreferrer is not applied": {
			site(),
			`<a href="https://example.org" rel="noopener">a</a><a href="/b">b</a>`,
		},
		"explicit NoReferrer(true) is not applied": {
			site().NoReferrer(true),
			`<a href="https://example.org" rel="noopener">a</a><a href="/b">b</a>`,
		},
		"set before or after NoReferrer": {
			purifier.Standard().NoReferrer(true).ExternalLinkRel("noopener noreferrer").InternalHosts("example.com"),
			`<a href="https://example.org" rel="noopener noreferrer">a</a><a href="/b">b</a>`,
		},
		"NoFollow still reaches every link": {
			site().NoFollow(true),
			`<a href="https://example.org" rel="noopener nofollow">a</a><a href="/b" rel="nofollow">b</a>`,
		},
		"no duplicate when the value has nofollow": {
			purifier.Standard().ExternalLinkRel("nofollow noopener").NoFollow(true),
			`<a href="https://example.org" rel="nofollow noopener">a</a><a href="/b" rel="nofollow">b</a>`,
		},
		"value is trimmed, lowercased and deduplicated": {
			purifier.Standard().ExternalLinkRel("  NoOpener\tnoopener  UGC "),
			`<a href="https://example.org" rel="noopener ugc">a</a><a href="/b">b</a>`,
		},
		"empty value turns it off": {
			site().ExternalLinkRel(""),
			`<a href="https://example.org" rel="noreferrer">a</a><a href="/b" rel="noreferrer">b</a>`,
		},
		"blank value turns it off": {
			site().ExternalLinkRel("  \t"),
			`<a href="https://example.org" rel="noreferrer">a</a><a href="/b" rel="noreferrer">b</a>`,
		},
	} {
		if got := clean(t, tc.profile, html); got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tc.want)
		}
	}
}

func TestTargetBlankAlwaysGetsNoopener(t *testing.T) {
	html := `<a href="/in" target="_blank">a</a><a href="https://example.org" target="_blank">b</a><a href="/self" target="_self">c</a><a href="/other" target="x">d</a>`

	kept := clean(t, site().Target(purifier.TargetKeep), html)
	want := `<a href="/in" target="_blank" rel="noopener">a</a><a href="https://example.org" target="_blank" rel="noopener">b</a><a href="/self" target="_self">c</a><a href="/other">d</a>`
	if kept != want {
		t.Errorf("keep:\ngot  %s\nwant %s", kept, want)
	}

	// Only absolute links are sent to a new tab, so a relative one has no rel.
	forced := clean(t, site().Target(purifier.TargetBlank), `<a href="/in">a</a><a href="https://example.org">b</a>`)
	want = `<a href="/in">a</a><a href="https://example.org" target="_blank" rel="noopener">b</a>`
	if forced != want {
		t.Errorf("blank:\ngot  %s\nwant %s", forced, want)
	}

	// An external value without noopener still gets it next to a new tab.
	ugc := purifier.Standard().ExternalLinkRel("ugc").Target(purifier.TargetBlank)
	if got := clean(t, ugc, `<a href="https://example.org">a</a><a href="/in">b</a>`); got != `<a href="https://example.org" target="_blank" rel="ugc noopener">a</a><a href="/in">b</a>` {
		t.Errorf("ugc: %s", got)
	}

	// Also with kept tokens only, and with a hrefless or unusable link.
	keep := purifier.RichText().KeepRel("nofollow")
	if got := clean(t, keep, `<a href="/in" target="_blank" rel="nofollow">a</a>`); got != `<a href="/in" target="_blank" rel="noreferrer noopener nofollow">a</a>` {
		t.Errorf("keep: %s", got)
	}
	both := purifier.RichText().ExternalLinkRel("noopener").KeepRel("nofollow")
	if got := clean(t, both, `<a href="javascript:alert(1)" target="_blank">x</a><a target="_blank">y</a>`); got != `<a target="_blank" rel="noopener">x</a><a target="_blank" rel="noopener">y</a>` {
		t.Errorf("hrefless: %s", got)
	}
}

func TestTheRelOfTheInputIsStillRemovedByDefault(t *testing.T) {
	html := `<a href="https://example.org" rel="opener nofollow">a</a><a href="/b" rel="noopener">b</a>`

	if got := clean(t, purifier.Standard(), html); got != `<a href="https://example.org" rel="noreferrer">a</a><a href="/b" rel="noreferrer">b</a>` {
		t.Errorf("default: %s", got)
	}
	if got := clean(t, site(), html); got != `<a href="https://example.org" rel="noopener">a</a><a href="/b">b</a>` {
		t.Errorf("external only: %s", got)
	}
}

func TestKeepRelKeepsOnlyListedTokens(t *testing.T) {
	p := purifier.Standard().NoReferrer(false).KeepRel("noopener", "noreferrer", "nofollow", "ugc", "sponsored")

	for rel, want := range map[string]string{
		"nofollow":                "nofollow",
		"nofollow ugc sponsored":  "nofollow ugc sponsored",
		"me nofollow author":      "nofollow",
		"NOFOLLOW UgC":            "nofollow ugc",
		"nofollow nofollow":       "nofollow",
		"\tnofollow\n\r\fugc  ":   "nofollow ugc",
		"no&#x66;ollow":           "nofollow",
		"opener me":               "-",
		"":                        "-",
		"   ":                     "-",
		"nofollow,ugc":            "-",
		"nofollow;ugc":            "-",
		"nofollow/ugc":            "-",
		"nofollow\u00a0ugc":       "-",
		"nofollow\u2003ugc":       "-",
		"nofollow\u200b":          "-",
		"\uff4eofollow":           "-",
		"nofollowx":               "-",
		"xnofollow":               "-",
		"javascript:alert(1)":     "-",
		"onclick=alert(1) ugc":    "ugc",
		"nofollow&quot; onclick=": "-",
	} {
		got := rels(t, clean(t, p, `<a href="https://a.test" rel="`+rel+`">x</a>`))[0]
		if got != want {
			t.Errorf("rel=%q: got %q, want %q", rel, got, want)
		}
	}
}

func TestKeepRelFoldsOnlyASCIICase(t *testing.T) {
	// U+212A KELVIN SIGN lowercases to "k" in Unicode, but is not "k" in a rel.
	p := purifier.Standard().NoReferrer(false).KeepRel("bookmark")

	if got := rels(t, clean(t, p, "<a href=\"https://a.test\" rel=\"boo\u212Amark\">x</a>"))[0]; got != "-" {
		t.Errorf("rel=%q", got)
	}
	if got := rels(t, clean(t, p, `<a href="https://a.test" rel="BOOKMARK">x</a>`))[0]; got != "bookmark" {
		t.Errorf("rel=%q", got)
	}
}

func TestKeepRelIsOffByDefaultAndWhenEmpty(t *testing.T) {
	html := `<a href="https://a.test" rel="nofollow">x</a>`
	base := purifier.Standard().NoReferrer(false)
	want := `<a href="https://a.test">x</a>`

	for name, p := range map[string]purifier.Profile{
		"default":      base,
		"no tokens":    base.KeepRel(),
		"cleared":      base.KeepRel("nofollow").KeepRel(),
		"blank tokens": base.KeepRel("nofollow").KeepRel("", "  "),
	} {
		if got := clean(t, p, html); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestKeepRelComesAfterTheProfileValue(t *testing.T) {
	html := `<a href="https://a.test" rel="nofollow noopener">x</a><a href="https://b.test">y</a>`

	for name, tc := range map[string]struct {
		profile purifier.Profile
		html    string
		want    string
	}{
		"profile noreferrer first, no duplicates": {
			purifier.Standard().KeepRel("nofollow", "noopener"), html,
			`<a href="https://a.test" rel="noreferrer nofollow noopener">x</a><a href="https://b.test" rel="noreferrer">y</a>`,
		},
		"the profile value is never dropped": {
			purifier.Standard().KeepRel("noreferrer"), `<a href="https://a.test" rel="noreferrer">x</a><a href="https://b.test" rel="ugc">y</a>`,
			`<a href="https://a.test" rel="noreferrer">x</a><a href="https://b.test" rel="noreferrer">y</a>`,
		},
		"NoFollow comes with the profile value": {
			purifier.Comment().KeepRel("ugc", "nofollow"), `<a href="https://a.test" rel="ugc">x</a>`,
			`<a href="https://a.test" rel="nofollow noreferrer ugc">x</a>`,
		},
		"NoReferrer(false) leaves only kept tokens": {
			purifier.Standard().NoReferrer(false).KeepRel("ugc"), `<a href="https://a.test" rel="ugc">x</a><a href="/b">y</a>`,
			`<a href="https://a.test" rel="ugc">x</a><a href="/b">y</a>`,
		},
	} {
		if got := clean(t, tc.profile, tc.html); got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tc.want)
		}
	}
}

func TestKeepRelCombinesWithExternalLinkRel(t *testing.T) {
	p := site().KeepRel("nofollow", "ugc", "noopener").NoFollow(true)
	html := `<a href="https://example.org" rel="ugc nofollow">a</a><a href="/in" rel="ugc evil">b</a><a href="/in2">c</a>` +
		`<a href="https://example.org/2">d</a><a href="https://example.org/3" rel="noopener">e</a>`
	want := `<a href="https://example.org" rel="noopener nofollow ugc">a</a><a href="/in" rel="nofollow ugc">b</a><a href="/in2" rel="nofollow">c</a>` +
		`<a href="https://example.org/2" rel="noopener nofollow">d</a><a href="https://example.org/3" rel="noopener nofollow">e</a>`

	if got := clean(t, p, html); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// The example of the documentation.
	doc := purifier.Standard().ExternalLinkRel("noopener").InternalHosts("example.com").KeepRel("nofollow", "ugc", "sponsored")
	if got := rels(t, clean(t, doc, `<a href="https://a.test" rel="UGC nofollow me">x</a>`))[0]; got != "noopener ugc nofollow" {
		t.Errorf("rel=%q", got)
	}
}

func TestRelStaysWithItsOwnLink(t *testing.T) {
	p := purifier.Standard().NoReferrer(false).KeepRel("nofollow", "ugc")
	html := `<p><a href="https://a.test" rel="ugc">1</a> <a href="https://b.test">2</a> <a rel="nofollow" href="https://c.test">3</a> ` +
		`<b><a href="https://d.test">4</a></b> <a href="https://e.test" rel="ugc nofollow">5</a></p>`
	got := rels(t, clean(t, p, html))
	want := []string{"ugc", "-", "nofollow", "-", "ugc nofollow"}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBrokenAndNestedLinksKeepTheirOwnTokens(t *testing.T) {
	p := purifier.Standard().NoReferrer(false).KeepRel("nofollow", "ugc")
	html := `<a href="https://1.test" rel="ugc"><a href="https://2.test" rel="nofollow">n</a></a>` +
		`<script><a href="https://3.test" rel="ugc">s</a></script>` +
		`<svg><a href="https://4.test" rel="ugc">v</a></svg>` +
		`<a href="https://5.test" rel="nofollow">5</a>` +
		`<table><a href="https://6.test" rel="ugc">t</a><tr><td>x</td></tr></table>` +
		`<a href="https://7.test">7</a><a href="https://8.test" rel="ugc">8`
	out := clean(t, p, html)

	for host, want := range map[string]string{"1": "ugc", "2": "nofollow", "5": "nofollow", "6": "ugc", "7": "-", "8": "ugc"} {
		start := strings.Index(out, `href="https://`+host+`.test"`)
		if start < 0 {
			t.Fatalf("link %s missing in %s", host, out)
		}
		tag := out[strings.LastIndex(out[:start], "<a"):]
		tag = tag[:strings.IndexByte(tag, '>')]
		got := "-"
		if _, after, ok := strings.Cut(tag, `rel="`); ok {
			got = after[:strings.IndexByte(after, '"')]
		}
		if got != want {
			t.Errorf("link %s: rel=%q, want %q in %s", host, got, want, out)
		}
	}
	if strings.Contains(out, "3.test") || strings.Contains(out, "4.test") {
		t.Errorf("content of a removed container survived: %s", out)
	}
}

func TestKeptRelNeverKeepsALinkTheProfileWouldDrop(t *testing.T) {
	// The sanitizer drops a link without attributes; a kept rel must not
	// change that, and the matching end tag goes with it.
	for _, html := range []string{
		`<a rel="ugc">x</a>`,
		`<a rel="ugc">x<b>y</b></a>z`,
		`<a rel="ugc">x<a rel="ugc">y</a>w</a>`,
	} {
		plain := clean(t, purifier.Standard(), html)
		kept := clean(t, purifier.Standard().KeepRel("ugc"), html)
		if kept != plain {
			t.Errorf("%q: KeepRel changed %q into %q", html, plain, kept)
		}
		if strings.Contains(kept, "</a>") || strings.Contains(kept, "<a") {
			t.Errorf("%q: link survived: %q", html, kept)
		}
	}

	got := clean(t, purifier.Standard().KeepRel("ugc"), `<a rel="ugc">x</a><a href="/y" rel="ugc">y</a>`)
	if got != `x<a href="/y" rel="noreferrer ugc">y</a>` {
		t.Errorf("got %s", got)
	}
}

func TestRelIsNotKeptOnOtherElements(t *testing.T) {
	p := site().KeepRel("noopener", "nofollow")

	got := clean(t, p, `<p rel="nofollow">a</p><img src="https://a.test/i.png" rel="nofollow"><span rel="noopener">b</span>`)
	if got != `<p>a</p><img src="https://a.test/i.png"><span>b</span>` {
		t.Errorf("got %s", got)
	}
	// Not even when the profile lists rel for them.
	got = clean(t, p.AddAttributes(purifier.AnyTag, "rel").AddAttributes("p", "rel"), `<p rel="nofollow">a</p>`)
	if got != `<p>a</p>` {
		t.Errorf("listed: %s", got)
	}
}

func TestRelRulesKeepWorkingInEscapeModeAndWithALengthLimit(t *testing.T) {
	p := site().Mode(purifier.ModeEscape).KeepRel("ugc")

	got := clean(t, p, `<blink>x</blink><a href="https://example.org" rel="ugc">a</a><a href="/b">b</a>`)
	if got != `&lt;blink&gt;x&lt;/blink&gt;<a href="https://example.org" rel="noopener ugc">a</a><a href="/b">b</a>` {
		t.Errorf("escape: %s", got)
	}

	want := `<a href="https://example.org" rel="noopener ugc">abc</a><a href="/in" rel="ugc">def</a>`
	limited := site().KeepRel("ugc").MaxLength(len(want))
	got = clean(t, limited, `<a href="https://example.org" rel="ugc">abc</a><a href="/in" rel="ugc">def</a><a href="/third">ghi</a>`)
	if got != want {
		t.Errorf("limit: %s", got)
	}
}

func TestCleaningIsIdempotentWithTheRelOptions(t *testing.T) {
	html := `<a href="https://example.org" target="_blank" rel="ugc evil">a</a><a href="/in" rel="nofollow">b</a>` +
		`<a href="https://www.example.com">c</a><a rel="ugc">d</a><a href="https://example.org" rel="noopener sponsored">e</a>`

	for name, p := range map[string]purifier.Profile{
		"site+keep+nofollow+target": site().KeepRel("ugc", "nofollow", "sponsored").NoFollow(true).Target(purifier.TargetKeep),
		"keep only":                 purifier.Standard().KeepRel("ugc"),
		"keep only, no referrer":    purifier.Standard().NoReferrer(false).KeepRel("ugc").Target(purifier.TargetBlank),
		"site only":                 site().Target(purifier.TargetBlank),
		"site, limit":               site().KeepRel("ugc").MaxLength(300),
	} {
		once := clean(t, p, html)
		if twice := clean(t, p, once); twice != once {
			t.Errorf("%s:\nonce  %s\ntwice %s", name, once, twice)
		}
	}
}

func TestTextAndStrictProfilesHaveNoLinksSoNothingHappens(t *testing.T) {
	html := `<a href="https://a.test" rel="nofollow">x</a>`

	for _, base := range []purifier.Profile{purifier.Text(), purifier.Strict()} {
		if got := clean(t, base.ExternalLinkRel("noopener").KeepRel("nofollow"), html); got != "x" {
			t.Errorf("got %q", got)
		}
	}
}

func TestCommentProfileWithRelativeURLsDenied(t *testing.T) {
	p := purifier.Comment().ExternalLinkRel("noopener ugc").InternalHosts("a.test")
	got := clean(t, p, `<a href="https://a.test/x">i</a><a href="https://b.test">e</a><a href="/rel">r</a>`)

	if got != `<a href="https://a.test/x" rel="nofollow">i</a><a href="https://b.test" rel="noopener ugc nofollow">e</a>r` {
		t.Errorf("got %s", got)
	}
}

func TestTheRelBuildersDoNotChangeTheReceiver(t *testing.T) {
	base := purifier.Standard().ExternalLinkRel("noopener").InternalHosts("a.test").KeepRel("ugc")
	_ = base.ExternalLinkRel("").InternalHosts("b.test").KeepRel("nofollow")

	html := `<a href="https://a.test" rel="ugc nofollow">a</a><a href="https://b.test">b</a>`
	if got := clean(t, base, html); got != `<a href="https://a.test" rel="ugc">a</a><a href="https://b.test" rel="noopener">b</a>` {
		t.Errorf("got %s", got)
	}
}

func TestTheDefaultOutputDoesNotChange(t *testing.T) {
	html := `<a href="https://a.test" rel="nofollow">x</a><a href="/b" target="_blank">y</a><a name="z">w</a>`

	for name, tc := range map[string]struct {
		profile purifier.Profile
		want    string
	}{
		"standard": {purifier.Standard(), `<a href="https://a.test" rel="noreferrer">x</a><a href="/b" rel="noreferrer">y</a>w`},
		"comment":  {purifier.Comment(), `<a href="https://a.test" rel="nofollow noreferrer">x</a>yw`},
		"rich-text": {
			purifier.RichText(),
			`<a href="https://a.test" rel="noreferrer">x</a><a href="/b" target="_blank" rel="noreferrer noopener">y</a>w`,
		},
	} {
		if got := clean(t, tc.profile, html); got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tc.want)
		}
	}
}

// relProfiles are profiles that use the new options, including a hostile one
// that lists everything a developer could try to allow.
func relProfiles() []namedProfile {
	all := []string{"noopener", "noreferrer", "nofollow", "ugc", "sponsored", "onclick", "javascript:alert(1)"}

	return []namedProfile{
		{"external", site()},
		{"keep", purifier.Standard().KeepRel(all...)},
		{"keep, no referrer", purifier.Standard().NoReferrer(false).KeepRel(all...)},
		{"both", site().KeepRel(all...).NoFollow(true)},
		{"rich-text, both", purifier.RichText().Target(purifier.TargetKeep).ExternalLinkRel("noopener").KeepRel(all...)},
		{"rich-text blank, both", purifier.RichText().Target(purifier.TargetBlank).ExternalLinkRel("noopener").KeepRel(all...)},
		{"escape, both", purifier.RichText().Mode(purifier.ModeEscape).ExternalLinkRel("noopener").KeepRel(all...)},
		{"comment, both", purifier.Comment().ExternalLinkRel("noopener").InternalHosts("a.test").KeepRel(all...)},
		{"hostile", purifier.RichText().
			AddTags("script", "style", "svg", "iframe", "math", "object").
			AddAttributes("*", "onclick", "onerror", "srcdoc", "rel").
			AddAttributes("a", "onfocus", "rel", "target").
			URLSchemes("http", "https", "javascript", "vbscript").
			ExternalLinkRel("noopener").
			KeepRel(all...)},
	}
}

func relVectors() []string {
	return []string{
		`<a href="https://a.test" rel="noopener" onclick="alert(1)">x</a>`,
		`<a rel="noopener" onclick="alert(1)" href="https://a.test">x</a>`,
		`<a href="https://a.test" rel="nofollow" onfocus=alert(1) autofocus>x</a>`,
		`<a href="https://a.test" rel="nofollow" onmouseover=alert(1)>x</a>`,
		`<a href="https://a.test" rel="noopener&quot; onclick=&quot;alert(1)">x</a>`,
		`<a href="https://a.test" rel='noopener" onclick="alert(1)'>x</a>`,
		`<a href="https://a.test" rel="noopener><script>alert(1)</script>">x</a>`,
		`<a href="https://a.test" rel="nofollow"><script>alert(1)</script></a>`,
		`<a href="javascript:alert(1)" rel="noopener">x</a>`,
		`<a rel="noopener" href="JaVaScRiPt:alert(1)">x</a>`,
		`<a rel="noopener" href=" jav&#x09;ascript:alert(1)">x</a>`,
		`<a rel="noopener" href="&#106;avascript:alert(1)">x</a>`,
		`<a href="vbscript:msgbox(1)" rel="ugc">x</a>`,
		`<a href="data:text/html,<script>alert(1)</script>" rel="ugc">x</a>`,
		`<a href="//example.com/" rel="noopener" onclick=alert(1)>x</a>`,
		`<a href="https://example.com/" rel="nofollow" srcdoc="<script>alert(1)</script>">x</a>`,
		`<a href="https://a.test" rel="nofollow" style="x:expression(alert(1))">x</a>`,
		`<a href="https://a.test" REL="NOFOLLOW" ONCLICK="alert(1)">x</a>`,
		`<a href="https://a.test" rel=nofollow onclick=alert(1)>x</a>`,
		`<a href="https://a.test" rel="nofollow" rel="opener" onclick=alert(1)>x</a>`,
		`<a href="https://a.test" rel="nofollow"/onclick=alert(1)>x</a>`,
		"<a href=\"https://a.test\" rel=\"\x00nofollow\" onclick=alert(1)>x</a>",
		"<a href=\"https://a.test\" rel=\"nofollow\u00a0onclick=alert(1)\">x</a>",
		"<a href=\"https://a.test\" rel=\"NOFOLLOW\u00a0UGC\u2003ONCLICK\">x</a>",
		"<a href=\"https://a.test\" rel=\"nofollow\x0bugc\" onclick=alert(1)>x</a>",
		`<a href="https://a.test" rel="nofollow" target="_blank" onclick=alert(1)>x</a>`,
		`<a href="https://a.test" rel="nofollow" target="_BLANK" onclick=alert(1)>x</a>`,
		`<svg><a href="https://a.test" rel="noopener" onclick=alert(1)><text>x</text></a></svg>`,
		`<math><a href="https://a.test" rel="noopener" onclick=alert(1)>x</a></math>`,
		`<iframe src="https://a.test" rel="noopener" onload=alert(1)></iframe>`,
		`<area href="https://a.test" rel="noopener" onclick=alert(1)>`,
		`<form action="https://a.test" rel="noopener" onsubmit=alert(1)></form>`,
		`<link rel="noopener" href="javascript:alert(1)">`,
		`<img src=x rel="noopener" onerror=alert(1)>`,
		`<a href="https://a.test" rel="nofollow"><a href="javascript:alert(1)" rel="ugc" onclick=alert(1)>y</a></a>`,
		`<a rel="ugc"><a rel="ugc" onclick=alert(1)>y</a></a><script>alert(1)</script>`,
		`<a href="https://a.test" rel="ugc"><b><a href="https://b.test" rel="ugc" onclick=alert(1)></b>y</a>`,
		`<a href="https://a.test" rel="ugc"</a><img src=x onerror=alert(1)>`,
		`<a href="https://a.test" rel="ugc"><img src=x onerror=alert(1)`,
		`<a href=https://a.test rel=ugc/><script>alert(1)</script>`,
		`<table><a href="https://a.test" rel="ugc" onclick=alert(1)>x</a><tr><td>y</td></tr></table>`,
		`<a href="https:\\evil.test" rel="ugc" onclick=alert(1)>x</a>`,
		`<a href="https://example.com@evil.test" rel="noopener" onclick=alert(1)>x</a>`,
	}
}

func TestTheRelOptionsNeverLetAVectorThrough(t *testing.T) {
	for _, np := range relProfiles() {
		s, err := np.profile.Build()
		if err != nil {
			t.Fatal(err)
		}
		for _, vector := range append(vectors(), relVectors()...) {
			out := s.Clean(vector)
			assertClean(t, np.name, vector, out)

			// Every rel is on a link and holds only listed tokens.
			for _, part := range strings.Split(out, ` rel="`)[1:] {
				value := part[:strings.IndexByte(part, '"')]
				for _, token := range strings.Fields(value) {
					switch token {
					case "noopener", "noreferrer", "nofollow", "ugc", "sponsored", "onclick", "javascript:alert(1)":
					default:
						t.Fatalf("profile %q: unexpected rel token %q\ninput:  %q\noutput: %q", np.name, token, vector, out)
					}
				}
			}
		}
	}
}

func TestTheRelOptionsKeepCleaningIdempotent(t *testing.T) {
	for _, np := range relProfiles() {
		s, _ := np.profile.Build()
		for _, vector := range append(vectors(), relVectors()...) {
			once := s.Clean(vector)
			if twice := s.Clean(once); once != twice {
				t.Errorf("profile %q is not idempotent for %q\nonce:  %q\ntwice: %q", np.name, vector, once, twice)
			}
		}
	}
}

func TestAnEventHandlerNextToRelIsRemovedButTheLinkStays(t *testing.T) {
	p := site().KeepRel("nofollow")

	for html, want := range map[string]string{
		`<a href="https://a.test" rel="nofollow" onclick="alert(1)">x</a>`: `<a href="https://a.test" rel="noopener nofollow">x</a>`,
		`<a rel="nofollow" onclick="alert(1)" href="/in">x</a>`:            `<a href="/in" rel="nofollow">x</a>`,
		`<a href="javascript:alert(1)" rel="nofollow" onclick="x()">x</a>`: `x`,
		`<a href="https://a.test" rel="NOFOLLOW" ONCLICK="alert(1)">x</a>`: `<a href="https://a.test" rel="noopener nofollow">x</a>`,
	} {
		if got := clean(t, p, html); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", html, got, want)
		}
	}
}

func TestManyLinksStayInOrder(t *testing.T) {
	p := site().KeepRel("ugc")

	var in strings.Builder
	for i := range 1000 {
		if i%2 == 0 {
			in.WriteString(`<a href="https://e.test/` + string(rune('a'+i%26)) + `" rel="ugc">e</a>`)
		} else {
			in.WriteString(`<a href="/i" rel="ugc">i</a>`)
		}
	}

	got := rels(t, clean(t, p, in.String()))
	if len(got) != 1000 {
		t.Fatalf("got %d links", len(got))
	}
	for i, rel := range got {
		want := "ugc"
		if i%2 == 0 {
			want = "noopener ugc"
		}
		if rel != want {
			t.Fatalf("link %d: rel=%q, want %q", i, rel, want)
		}
	}
}
