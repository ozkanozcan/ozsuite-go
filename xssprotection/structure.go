package xssprotection

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// element is one start tag, comment or doctype of a document, with the names
// of its attributes.
type element struct {
	name  string
	attrs []string
}

// sameStructure reports whether cleaning left the document as it was, apart
// from how text is escaped and what the profile adds. It compares the text
// (entities decoded), the sequence of tags, comments and doctypes, and the
// attribute names of each tag: every attribute of the original must still be
// there, and added ones (such as rel) are fine.
func sameStructure(original, cleaned string) bool {
	if original == cleaned {
		return true
	}
	origText, origElements, complete := outline(original)
	if !complete {
		return false
	}
	cleanText, cleanElements, _ := outline(cleaned)
	if origText != cleanText || len(origElements) != len(cleanElements) {
		return false
	}
	for i, a := range origElements {
		b := cleanElements[i]
		if a.name != b.name {
			return false
		}
		for _, attr := range a.attrs {
			if !slices.Contains(b.attrs, attr) {
				return false
			}
		}
	}

	return true
}

// outline returns the text and the elements of markup. complete is false
// when the tokenizer dropped a tail, which is what happens with a tag that
// never ends ("<img src=x onerror=f()"): a browser that finds the closing
// ">" in markup that follows the value would build the tag from it.
func outline(markup string) (text string, elements []element, complete bool) {
	var (
		builder strings.Builder
		raw     int
	)
	z := html.NewTokenizer(strings.NewReader(markup))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			// The raw bytes of the error token are the dropped tail.
			return builder.String(), elements, raw == len(markup)
		}
		raw += len(z.Raw())
		switch tt {
		case html.TextToken:
			builder.Write(z.Text())
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			el := element{name: token.Data}
			for _, attr := range token.Attr {
				el.attrs = append(el.attrs, strings.ToLower(attr.Key))
			}
			elements = append(elements, el)
		case html.CommentToken:
			elements = append(elements, element{name: "!comment"})
		case html.DoctypeToken:
			elements = append(elements, element{name: "!doctype"})
		}
	}
}
