package purifier_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

func newPurifier(t *testing.T, opts ...purifier.Option) *purifier.Purifier {
	t.Helper()

	p, err := purifier.New(opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return p
}

func TestNewRegistersThePresets(t *testing.T) {
	p := newPurifier(t)

	if got, want := p.Profiles(), []string{"comment", "default", "rich-text", "strict", "text"}; !reflect.DeepEqual(got, want) {
		t.Errorf("profiles = %v, want %v", got, want)
	}
	if p.DefaultProfileName() != "default" || !p.Has("strict") || p.Has("nope") {
		t.Error("default name or Has wrong")
	}
	if got := p.Clean(`<p onclick="x()">Hi</p><script>x()</script>`); got != "<p>Hi</p>" {
		t.Errorf("Clean = %q", got)
	}
}

func TestPicksProfilesByName(t *testing.T) {
	p := newPurifier(t,
		purifier.WithProfile("headline", purifier.Empty().Tags("em").MaxLength(10)),
		purifier.WithDefaultProfile("headline"),
	)

	if p.DefaultProfileName() != "headline" {
		t.Errorf("default = %q", p.DefaultProfileName())
	}
	if got := p.Clean(`<em>big</em> <b>news</b> today`); got != "<em>b</em>" {
		t.Errorf("Clean = %q", got)
	}
	if got, err := p.CleanWith(`<b>x</b>`, "strict"); err != nil || got != "<b>x</b>" {
		t.Errorf("CleanWith = %q, %v", got, err)
	}
	if got, err := p.CleanWith(`<b>x</b><i>y</i>`, ""); err != nil || got != "xy" {
		t.Errorf("empty name must mean the default profile: %q, %v", got, err)
	}
	if want := []string{"comment", "default", "headline", "rich-text", "strict", "text"}; !reflect.DeepEqual(p.Profiles(), want) {
		t.Errorf("profiles = %v", p.Profiles())
	}
}

func TestWithProfileReplacesAPreset(t *testing.T) {
	p := newPurifier(t, purifier.WithProfile("default", purifier.Text()))

	if got := p.Clean("<b>x</b>"); got != "x" {
		t.Errorf("got %q", got)
	}
}

func TestProfileTransformAppliesToEveryProfile(t *testing.T) {
	p := newPurifier(t,
		purifier.WithProfile("custom", purifier.Empty().Tags("a").Attributes("a", "href").URLSchemes("https")),
		purifier.WithProfileTransform(func(profile purifier.Profile) purifier.Profile { return profile.NoFollow(true).MaxLength(200) }),
		purifier.WithProfileTransform(func(profile purifier.Profile) purifier.Profile { return profile.Mode(purifier.ModeEscape) }),
	)

	html := `<a href="https://a.test">x</a> <blink>y</blink>`
	for _, name := range []string{"default", "comment", "custom"} {
		out, err := p.CleanWith(html, name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "nofollow") || !strings.Contains(out, "&lt;blink&gt;") {
			t.Errorf("%s: transforms not applied: %s", name, out)
		}
	}
	if out, _ := p.CleanWith(strings.Repeat("x", 500), "text"); len(out) != 200 {
		t.Errorf("limit not applied: %d", len(out))
	}
}

func TestUnknownProfilesAreAnErrorNotABypass(t *testing.T) {
	p := newPurifier(t)

	out, err := p.CleanWith(`<script>x()</script>`, "nope")
	var profileErr *purifier.ProfileError
	if !errors.Is(err, purifier.ErrUnknownProfile) || !errors.As(err, &profileErr) || profileErr.Name != "nope" {
		t.Fatalf("err = %v", err)
	}
	if out != "" {
		t.Errorf("an unknown profile returned content: %q", out)
	}
	if !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("message = %q", err)
	}
	if _, err := p.CleanBytesWith(nil, "nope"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("CleanBytesWith: %v", err)
	}
	if _, err := p.CleanSliceWith(nil, "nope"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("CleanSliceWith: %v", err)
	}
	if _, err := p.CleanMapWith(nil, "nope"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("CleanMapWith: %v", err)
	}
	if _, err := p.CleanAnyWith("x", "nope"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("CleanAnyWith: %v", err)
	}
	if _, err := p.Sanitizer("nope"); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("Sanitizer: %v", err)
	}
}

func TestNewReportsInvalidConfiguration(t *testing.T) {
	if _, err := purifier.New(purifier.WithDefaultProfile("nope")); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("unknown default: %v", err)
	}
	for name, opt := range map[string]purifier.Option{
		"empty name":      purifier.WithProfile(" ", purifier.Standard()),
		"negative length": purifier.WithProfile("x", purifier.Standard().MaxLength(-5)),
	} {
		if _, err := purifier.New(opt); !errors.Is(err, purifier.ErrInvalidConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := purifier.New(nil, purifier.WithProfileTransform(nil)); err != nil {
		t.Errorf("nil options must be ignored: %v", err)
	}
}

func TestMustNewPanicsOnError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustNew did not panic")
		}
	}()
	purifier.MustNew(purifier.WithDefaultProfile("nope"))
}

func TestCleanBytesAndInPlace(t *testing.T) {
	p := newPurifier(t)

	in := []byte("<b>x</b><script>y()</script>")
	if got := string(p.CleanBytes(in)); got != "<b>x</b>" || string(in) != "<b>x</b><script>y()</script>" {
		t.Errorf("CleanBytes = %q (input %q)", got, in)
	}
	if got, err := p.CleanBytesWith([]byte("<b>x</b>"), "text"); err != nil || string(got) != "x" {
		t.Errorf("CleanBytesWith = %q, %v", got, err)
	}

	value := "<b>x</b><script>y()</script>"
	p.CleanInPlace(&value)
	if value != "<b>x</b>" {
		t.Errorf("CleanInPlace = %q", value)
	}
	p.CleanInPlace(nil)
}

func TestCleanSliceAndMap(t *testing.T) {
	p := newPurifier(t)

	if got, want := p.CleanSlice([]string{"<b>a</b><script></script>", "<i onclick=x()>b</i>"}), []string{"<b>a</b>", "<i>b</i>"}; !reflect.DeepEqual(got, want) {
		t.Errorf("CleanSlice = %v", got)
	}
	if p.CleanSlice(nil) != nil || p.CleanMap(nil) != nil {
		t.Error("nil must stay nil")
	}
	if got := p.CleanSlice([]string{}); got == nil || len(got) != 0 {
		t.Errorf("empty slice = %#v", got)
	}

	in := map[string]string{"a": "<b>1</b><script>x</script>", "<script>": "k"}
	got := p.CleanMap(in)
	if got["a"] != "<b>1</b>" || got["<script>"] != "k" || in["a"] != "<b>1</b><script>x</script>" {
		t.Errorf("CleanMap = %v (input %v)", got, in)
	}
	if got, err := p.CleanSliceWith([]string{"<b>a</b>"}, "text"); err != nil || got[0] != "a" {
		t.Errorf("CleanSliceWith = %v, %v", got, err)
	}
	if got, err := p.CleanMapWith(map[string]string{"k": "<b>a</b>"}, "text"); err != nil || got["k"] != "a" {
		t.Errorf("CleanMapWith = %v, %v", got, err)
	}
}

func TestCleanAnyWalksDecodedJSON(t *testing.T) {
	p := newPurifier(t)

	in := map[string]any{
		"title": "<b>t</b><script>x</script>",
		"n":     float64(3),
		"ok":    true,
		"nil":   nil,
		"tags":  []any{"<i>a</i><script>x</script>", float64(1), map[string]any{"deep": "<u onclick=x()>d</u>"}},
		"strs":  []string{"<s>x</s><script></script>"},
		"map":   map[string]string{"k": "<em>v</em><script></script>"},
	}
	want := map[string]any{
		"title": "<b>t</b>",
		"n":     float64(3),
		"ok":    true,
		"nil":   nil,
		"tags":  []any{"<i>a</i>", float64(1), map[string]any{"deep": "<u>d</u>"}},
		"strs":  []string{"<s>x</s>"},
		"map":   map[string]string{"k": "<em>v</em>"},
	}

	if got := p.CleanAny(in); !reflect.DeepEqual(got, want) {
		t.Errorf("CleanAny =\n%#v\nwant\n%#v", got, want)
	}
	if in["title"] != "<b>t</b><script>x</script>" {
		t.Error("CleanAny modified its input")
	}
	if got := p.CleanAny(42); got != 42 {
		t.Errorf("CleanAny(42) = %v", got)
	}
	if got, err := p.CleanAnyWith(map[string]any{"a": "<b>x</b>"}, "text"); err != nil || !reflect.DeepEqual(got, map[string]any{"a": "x"}) {
		t.Errorf("CleanAnyWith = %v, %v", got, err)
	}
}

type note struct {
	Text string `purify:"comment"`
	Raw  string
}

type blogPost struct {
	Title    string            `purify:"text"`
	Body     string            `purify:"rich-text"`
	Teaser   *string           `purify:""`
	Tags     []string          `purify:"strict"`
	Meta     map[string]string `purify:"text"`
	Skipped  string            `purify:"-"`
	Untagged string
	Notes    []note
	ByName   map[string]note
	Author   *note
	Inner    struct {
		Bio string `purify:"comment"`
	}
}

func TestCleanStructCleansTaggedFields(t *testing.T) {
	p := newPurifier(t)
	teaser := "<b>t</b><script>x()</script>"

	a := blogPost{
		Title:    "<b>Title</b><script>x()</script>",
		Body:     `<p style="color:red" onclick="x()">Body</p><script>x()</script>`,
		Teaser:   &teaser,
		Tags:     []string{"<b>x</b><u>y</u><i>z</i><h1>h</h1>"},
		Meta:     map[string]string{"k": "<b>v</b>"},
		Skipped:  "<script>x()</script>",
		Untagged: "<script>x()</script>",
		Notes:    []note{{Text: `<a href="https://a.test">l</a><script></script>`, Raw: "<script>r</script>"}},
		ByName:   map[string]note{"n": {Text: "<b>x</b><script></script>"}},
		Author:   &note{Text: "<i>a</i><script></script>"},
	}
	a.Inner.Bio = "<em>bio</em><script></script>"

	if err := p.CleanStruct(&a); err != nil {
		t.Fatal(err)
	}

	checks := map[string][2]string{
		"Title":     {a.Title, "Title"},
		"Body":      {a.Body, `<p style="color: red">Body</p>`},
		"Teaser":    {*a.Teaser, "<b>t</b>"},
		"Tags":      {a.Tags[0], "<b>x</b><u>y</u><i>z</i>h"},
		"Meta":      {a.Meta["k"], "v"},
		"Skipped":   {a.Skipped, "<script>x()</script>"},
		"Untagged":  {a.Untagged, "<script>x()</script>"},
		"Note text": {a.Notes[0].Text, `<a href="https://a.test" rel="nofollow noreferrer">l</a>`},
		"Note raw":  {a.Notes[0].Raw, "<script>r</script>"},
		"ByName":    {a.ByName["n"].Text, "<b>x</b>"},
		"Author":    {a.Author.Text, "<i>a</i>"},
		"Inner":     {a.Inner.Bio, "<em>bio</em>"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}

func TestCleanStructErrors(t *testing.T) {
	p := newPurifier(t)

	for name, target := range map[string]any{
		"not a pointer":     blogPost{},
		"nil":               nil,
		"nil pointer":       (*blogPost)(nil),
		"pointer to string": new(string),
	} {
		if err := p.CleanStruct(target); !errors.Is(err, purifier.ErrInvalidTarget) {
			t.Errorf("%s: %v", name, err)
		}
	}

	var unknown struct {
		A string `purify:"nope"`
	}
	if err := p.CleanStruct(&unknown); !errors.Is(err, purifier.ErrUnknownProfile) {
		t.Errorf("unknown profile: %v", err)
	}

	var number struct {
		N int `purify:""`
	}
	err := p.CleanStruct(&number)
	if !errors.Is(err, purifier.ErrUnsupportedField) || !strings.Contains(err.Error(), "N (int)") {
		t.Errorf("unsupported type: %v", err)
	}

	var hidden struct {
		secret string `purify:""`
	}
	_ = hidden.secret
	if err := p.CleanStruct(&hidden); !errors.Is(err, purifier.ErrUnsupportedField) {
		t.Errorf("unexported field: %v", err)
	}

	var badMap struct {
		M map[int]string `purify:""`
	}
	if err := p.CleanStruct(&badMap); !errors.Is(err, purifier.ErrUnsupportedField) {
		t.Errorf("map with int keys: %v", err)
	}
}

type node struct {
	Text string `purify:""`
	Next *node
}

func TestCleanStructSurvivesCycles(t *testing.T) {
	p := newPurifier(t)

	a := &node{Text: "<b>a</b><script></script>"}
	a.Next = &node{Text: "<b>b</b><script></script>", Next: a}

	if err := p.CleanStruct(a); err != nil {
		t.Fatal(err)
	}
	if a.Text != "<b>a</b>" || a.Next.Text != "<b>b</b>" {
		t.Errorf("got %q, %q", a.Text, a.Next.Text)
	}
}

func TestAPurifierIsSafeForConcurrentUse(t *testing.T) {
	p := newPurifier(t,
		purifier.WithProfile("blog", purifier.RichText().Classes("p", "a").AddAttributes("*", "id").IDPrefix("u-").MaxLength(500)),
	)

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				for _, vector := range vectors() {
					assertClean(t, "default", vector, p.Clean(vector))
					out, _ := p.CleanWith(vector, "blog")
					assertClean(t, "blog", vector, out)
				}
				if got := p.Clean("<b>x</b>"); got != "<b>x</b>" {
					t.Errorf("got %q", got)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestContainsMarkup(t *testing.T) {
	p := newPurifier(t, purifier.WithProfileTransform(func(p purifier.Profile) purifier.Profile { return p.MaxLength(5) }))

	for text, want := range map[string]bool{
		"":                           false,
		"plain text":                 false,
		"Tom & Jerry":                false,
		"1 < 2 and 3 > 2":            false,
		"x &lt;b&gt; y":              false,
		"a &amp; b":                  false,
		"line one\r\nline two\rend":  false,
		"ağış üç 日本語  ":              false,
		"nul\x00byte":                false,
		"bad \xff utf8":              false,
		"<b>x</b>":                   true,
		"hello <script>x()</script>": true,
		"a <!-- c --> b":             true,
		"<!DOCTYPE html>":            true,
		"<br>":                       true,
		`<img src=x onerror=y>`:      true,
		"<?xml version='1.0'?>":      true,
	} {
		if got := p.ContainsMarkup(text); got != want {
			t.Errorf("ContainsMarkup(%q) = %v, want %v", text, got, want)
		}
	}
}
