package seedgen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// The markers that choose where generated entries go in the All list, the Go
// spelling of iSeed's #iseed_start and #iseed_end.
const (
	SectionStart = "// iseed_start"
	SectionEnd   = "// iseed_end"
)

// NewSeedersFile returns a seeders.go for applications that have none yet: an
// empty All list with the iSeed section markers.
func NewSeedersFile(pkg string) string {
	if pkg == "" {
		pkg = DefaultPackage
	}
	return "// Package " + pkg + " holds the application's database seeders.\n" +
		"package " + pkg + "\n\n" +
		"import laravel \"go.laravel.com\"\n\n" +
		"// All are the application's seeders, which db:seed runs in order.\n" +
		"var All = []laravel.Seeder{\n\t" + SectionStart + "\n\t" + SectionEnd + "\n}\n"
}

// seederList is the All list of a parsed seeders file.
type seederList struct {
	src  []byte
	fset *token.FileSet
	file *ast.File
	list *ast.CompositeLit
}

func parseList(src []byte) (*seederList, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "seeders.go", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if name.Name != "All" || i >= len(vs.Values) {
					continue
				}
				if lit, ok := vs.Values[i].(*ast.CompositeLit); ok {
					return &seederList{src: src, fset: fset, file: file, list: lit}, nil
				}
			}
		}
	}
	return nil, ErrNoSeederList
}

func (l *seederList) offset(p token.Pos) int { return l.fset.Position(p).Offset }

// markers returns the byte offsets of the start of the line of each section
// marker inside the list, or ok false when the list does not hold both in
// order.
func (l *seederList) markers() (start, end int, ok bool) {
	start, end = -1, -1
	from, to := l.offset(l.list.Lbrace), l.offset(l.list.Rbrace)
	for _, group := range l.file.Comments {
		for _, c := range group.List {
			at := l.offset(c.Pos())
			if at < from || at > to {
				continue
			}
			switch strings.TrimSpace(c.Text) {
			case SectionStart:
				start = at
			case SectionEnd:
				end = at
			}
		}
	}
	if start < 0 || end < 0 || start >= end {
		return 0, 0, false
	}
	return start, end, true
}

func (l *seederList) lineStart(at int) int {
	return bytes.LastIndexByte(l.src[:at], '\n') + 1
}

// listed reports whether the list already has a seeder called name.
func (l *seederList) listed(name string) bool {
	for _, element := range l.list.Elts {
		kv, ok := element.(*ast.CompositeLit)
		if !ok {
			continue
		}
		for _, field := range kv.Elts {
			pair, ok := field.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, _ := pair.Key.(*ast.Ident)
			value, _ := pair.Value.(*ast.BasicLit)
			if key == nil || value == nil || key.Name != "Name" {
				continue
			}
			if text, err := strconv.Unquote(value.Value); err == nil && text == name {
				return true
			}
		}
	}
	return false
}

func formatted(src []byte) ([]byte, error) {
	out, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}
	return out, nil
}

// AddSeeder adds s to the All list of the seeders file src and returns the new
// text. The entry goes before the "// iseed_end" marker when the list has the
// section markers, otherwise at the end of the list. A seeder that is already
// listed (same Name) leaves the text as it is.
//
// It returns [ErrNoSeederList] when src has no `var All = []...{}` list.
func AddSeeder(src []byte, s Seeder) ([]byte, error) {
	l, err := parseList(src)
	if err != nil {
		return nil, err
	}
	if l.listed(s.Name) {
		return src, nil
	}
	entry := s.Entry() + "\n"
	var at int
	if _, end, ok := l.markers(); ok {
		at = l.lineStart(end)
	} else {
		at = l.offset(l.list.Rbrace)
		if src[at-1] != '\n' {
			// A list closed on the line of its last element: that element
			// may lack its trailing comma.
			if last := bytes.TrimRight(src[:at], " \t"); len(last) > 0 && last[len(last)-1] != ',' && last[len(last)-1] != '{' {
				entry = "," + "\n" + entry
			} else {
				entry = "\n" + entry
			}
		}
	}
	edited := make([]byte, 0, len(src)+len(entry))
	edited = append(append(append(edited, src[:at]...), entry...), src[at:]...)
	return formatted(edited)
}

// CleanSection empties the iSeed section of the All list, between the
// "// iseed_start" and "// iseed_end" markers (--clean). A list without
// markers is left as it is.
func CleanSection(src []byte) ([]byte, error) {
	l, err := parseList(src)
	if err != nil {
		return nil, err
	}
	start, end, ok := l.markers()
	if !ok {
		return src, nil
	}
	from, to := l.lineStart(start), l.lineStart(end)
	// Keep the start marker's line, drop what follows up to the end marker.
	next := bytes.IndexByte(src[from:], '\n') + from + 1
	if next > to {
		return src, nil
	}
	edited := append(append([]byte{}, src[:next]...), src[to:]...)
	return formatted(edited)
}
