package purifier_test

import (
	"errors"
	"fmt"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

func ExamplePurifier_Clean() {
	p := purifier.MustNew()

	fmt.Println(p.Clean(`<p onclick="x()">Hi</p><script>x()</script>`))
	// Output: <p>Hi</p>
}

func ExamplePurifier_CleanWith() {
	p := purifier.MustNew()

	comment, _ := p.CleanWith(`<a href="https://example.com">site</a><img src="x.png">`, "comment")
	fmt.Println(comment)

	_, err := p.CleanWith("x", "missing")
	fmt.Println(errors.Is(err, purifier.ErrUnknownProfile))
	// Output:
	// <a href="https://example.com" rel="nofollow noreferrer">site</a>
	// true
}

func ExampleNew_customProfile() {
	p, err := purifier.New(
		purifier.WithProfile("blog", purifier.RichText().
			AddTags("mark").
			Classes("code", "language-go", "language-php").
			Target(purifier.TargetBlank).
			MaxLength(50_000)),
		purifier.WithDefaultProfile("blog"),
	)
	if err != nil {
		panic(err)
	}

	fmt.Println(p.Clean(`<mark>hi</mark><code class="language-go evil">x</code>`))
	// Output: <mark>hi</mark><code class="language-go">x</code>
}

func ExampleProfile_MaxLength() {
	s, _ := purifier.Standard().MaxLength(20).Build()

	fmt.Println(s.Clean(`<p>The quick <b>brown fox</b> jumps</p>`))
	// Output: <p>The quick</p>
}

func ExamplePurifier_CleanStruct() {
	type Comment struct {
		Author string `purify:"text"`
		Body   string `purify:"comment"`
	}

	c := Comment{Author: "<b>Ada</b>", Body: `<i>nice</i><script>x()</script>`}
	_ = purifier.MustNew().CleanStruct(&c)

	fmt.Println(c.Author, c.Body)
	// Output: Ada <i>nice</i>
}

func ExampleProfile_ExternalLinkRel() {
	profile := purifier.Standard().
		ExternalLinkRel("noopener").
		InternalHosts("example.com", "www.example.com")
	s, _ := profile.Build()

	fmt.Println(s.Clean(`<a href="https://other.test/">a</a> <a href="//WWW.Example.com/b">b</a> <a href="/c">c</a>`))
	// Output: <a href="https://other.test/" rel="noopener">a</a> <a href="//WWW.Example.com/b">b</a> <a href="/c">c</a>
}

func ExampleProfile_KeepRel() {
	s, _ := purifier.Comment().KeepRel("nofollow", "ugc", "sponsored").Build()

	fmt.Println(s.Clean(`<a href="https://a.test" rel="UGC me">a</a>`))
	// Output: <a href="https://a.test" rel="nofollow noreferrer ugc">a</a>
}
