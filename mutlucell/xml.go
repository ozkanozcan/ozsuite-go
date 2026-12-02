package mutlucell

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// node is a child element: text when children is nil, else a group.
type node struct {
	name     string
	text     string
	children []node
}

func textNode(name, text string) node { return node{name: name, text: text} }

func groupNode(name string, children ...node) node { return node{name: name, children: children} }

type attr struct{ name, value string }

// isXMLChar reports whether XML 1.0 allows the character.
func isXMLChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

// clean drops the characters XML 1.0 cannot represent at all (most control
// characters), because escaping cannot express them.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if isXMLChar(r) {
			return r
		}

		return -1
	}, s)
}

// document renders <?xml ...?><root attr="..">children</root>. Every text and
// attribute value goes through encoding/xml's escaping, so user text can never
// change the structure of a request.
func document(root string, attrs []attr, children []node) (string, error) {
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)

	start := xml.StartElement{Name: xml.Name{Local: root}}
	for _, a := range attrs {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: a.name}, Value: clean(a.value)})
	}

	if err := enc.EncodeToken(xml.ProcInst{Target: "xml", Inst: []byte(`version="1.0" encoding="UTF-8"`)}); err != nil {
		return "", buildError(err)
	}
	if err := enc.EncodeToken(start); err != nil {
		return "", buildError(err)
	}
	for _, child := range children {
		if err := writeNode(enc, child); err != nil {
			return "", buildError(err)
		}
	}
	if err := enc.EncodeToken(start.End()); err != nil {
		return "", buildError(err)
	}
	if err := enc.Flush(); err != nil {
		return "", buildError(err)
	}

	return buf.String(), nil
}

func writeNode(enc *xml.Encoder, n node) error {
	start := xml.StartElement{Name: xml.Name{Local: n.name}}
	if err := enc.EncodeToken(start); err != nil {
		return err
	}
	if n.children == nil {
		if err := enc.EncodeToken(xml.CharData(clean(n.text))); err != nil {
			return err
		}
	}
	for _, child := range n.children {
		if err := writeNode(enc, child); err != nil {
			return err
		}
	}

	return enc.EncodeToken(start.End())
}

func buildError(err error) error {
	return fmt.Errorf("mutlucell: could not build the XML request: %w", err)
}
