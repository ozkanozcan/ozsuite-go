package migrationgen

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// RegistryFile is the name of the file that lists the application's
// migrations in its All variable, as make:migration maintains it.
const RegistryFile = "migrations.go"

// RegistryEntry is one migration in the All list.
type RegistryEntry struct {
	// Name is the migration's name, the file name without .go.
	Name string
	// Function is the migration function.
	Function string
}

// Entries returns the registry entries of the generated files.
func (g *Generation) Entries() []RegistryEntry {
	entries := make([]RegistryEntry, len(g.Files))
	for i, file := range g.Files {
		entries[i] = RegistryEntry{Name: file.Name(), Function: file.Function}
	}
	return entries
}

// newRegistry is a new migrations.go, as make:migration writes it.
const newRegistry = `// Package %s holds the application's database migrations.
// make:migration writes each one and adds it to All.
package %s

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
}
`

// AddToRegistry returns the migrations.go source with entries added to the
// end of its All list. A migration already in the list is left alone, so the
// call is idempotent. When source is empty it starts a new file for package
// pkg. The error matches ErrRegistry.
func AddToRegistry(source []byte, pkg string, entries []RegistryEntry) ([]byte, error) {
	if len(strings.TrimSpace(string(source))) == 0 {
		source = []byte(fmt.Sprintf(newRegistry, pkg, pkg))
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), RegistryFile, source, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%w: `%s` can't be read: %v", ErrRegistry, RegistryFile, err)
	}
	list := findAll(parsed)
	if list == nil {
		return nil, fmt.Errorf("%w: `%s` has no `All` list to add to", ErrRegistry, RegistryFile)
	}

	listed := map[string]bool{}
	for _, element := range list.Elts {
		entry, ok := element.(*ast.CompositeLit)
		if !ok {
			continue
		}
		for _, field := range entry.Elts {
			pair, ok := field.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Name" {
				if value, ok := pair.Value.(*ast.BasicLit); ok && value.Kind == token.STRING {
					if name, err := strconv.Unquote(value.Value); err == nil {
						listed[name] = true
					}
				}
			}
		}
	}

	var added strings.Builder
	for _, entry := range entries {
		if listed[entry.Name] {
			continue
		}
		listed[entry.Name] = true
		fmt.Fprintf(&added, "{Name: %s, Run: %s},\n", strconv.Quote(entry.Name), entry.Function)
	}
	if added.Len() == 0 {
		return source, nil
	}

	at := int(list.Rbrace - parsed.FileStart)
	insert := added.String()
	if source[at-1] != '\n' {
		insert = "\n" + insert
	}
	edited := slices.Concat(source[:at], []byte(insert), source[at:])
	formatted, err := format.Source(edited)
	if err != nil {
		return nil, fmt.Errorf("%w: `%s` can't be formatted: %v", ErrRegistry, RegistryFile, err)
	}
	return formatted, nil
}

// findAll returns the list that var All is set to.
func findAll(file *ast.File) *ast.CompositeLit {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if name.Name != "All" || i >= len(value.Values) {
					continue
				}
				if list, ok := value.Values[i].(*ast.CompositeLit); ok {
					return list
				}
			}
		}
	}
	return nil
}

// PackageInfo describes the Go package in a migrations directory.
type PackageInfo struct {
	// Name is the package name, or DefaultPackage when the directory has no
	// Go files.
	Name string
	// Names are the top-level names declared in the package's files.
	Names []string
}

// InspectPackage reads the Go files of a migrations directory (not test
// files) and returns the package name and the top-level names they declare.
// Files named in replacing are about to be overwritten, so their names do
// not count. A missing directory is an empty package.
func InspectPackage(dir string, replacing []string) (PackageInfo, error) {
	info := PackageInfo{Name: DefaultPackage}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return info, nil
	}
	if err != nil {
		return info, err
	}
	skip := map[string]bool{}
	for _, name := range replacing {
		skip[name] = true
	}
	named := false
	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			// A file that does not parse can't be read for names.
			continue
		}
		if !named || name == RegistryFile {
			info.Name, named = parsed.Name.Name, true
		}
		if skip[name] {
			continue
		}
		for _, decl := range parsed.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil {
					seen[decl.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.ValueSpec:
						for _, n := range spec.Names {
							seen[n.Name] = true
						}
					case *ast.TypeSpec:
						seen[spec.Name.Name] = true
					}
				}
			}
		}
	}
	for name := range seen {
		info.Names = append(info.Names, name)
	}
	sort.Strings(info.Names)
	return info, nil
}

// GenerateIn generates the migrations of schema for the migrations directory
// dir: the files use the directory's package name, and their functions do not
// collide with names the package already declares.
func (g *Generator) GenerateIn(schema *Schema, dir string) (*Generation, error) {
	first, err := g.Generate(schema)
	if err != nil {
		return nil, err
	}
	replacing := make([]string, len(first.Files))
	for i, file := range first.Files {
		replacing[i] = file.Filename
	}
	info, err := InspectPackage(dir, replacing)
	if err != nil {
		return nil, err
	}
	options := g.options
	if options.Package == "" {
		options.Package = info.Name
	}
	options.ReservedFunctions = append(slices.Clone(options.ReservedFunctions), info.Names...)
	return NewGenerator(options).Generate(schema)
}
