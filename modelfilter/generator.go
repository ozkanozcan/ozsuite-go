package modelfilter

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// ErrInvalidName means a filter name cannot be turned into a file, a function
// and a model name. It wraps the reason.
var ErrInvalidName = errors.New("modelfilter: invalid filter name")

// DefaultStub is the stub used when the application does not set its own
// (ELOQUENTFILTER_STUB). Placeholders: {{class}} (UserFilter), {{function}}
// (NewUserFilter), {{model}} (User), {{package}} (filters) and {{model_import}}
// (the import path of the models) and {{model_package}} (its last element).
const DefaultStub = `// Package {{package}} holds the model filters of the application.
package {{package}}

import (
	modelfilter "github.com/ozkanozcan/ozsuite-go/laravelgo/modelfilter"

	"{{model_import}}"
)

// {{function}} returns the filter of {{model}}: input keys map to the methods
// registered here, so company_id calls "company" and first_name calls
// "firstName". Register methods with Method, for example:
//
//	Method("name", func(q *model.Builder[{{model_package}}.{{model}}], value any) *model.Builder[{{model_package}}.{{model}}] {
//		text, _ := modelfilter.String(value)
//		return modelfilter.WhereLike(q, "name", text)
//	})
func {{function}}() *modelfilter.Filter[{{model_package}}.{{model}}] {
	return modelfilter.NewFilter[{{model_package}}.{{model}}]()
}
`

// FilterName is a filter name that was parsed and checked: "admin/user_profile"
// gives class UserProfileFilter, function NewUserProfileFilter, model
// UserProfile, file user_profile_filter.go and directory admin.
type FilterName struct {
	// Directories are the directories below the filters directory, in snake
	// case.
	Directories []string
	// Class is the filter's name, always ending in "Filter".
	Class string
	// Function is the constructor, "New" plus the class.
	Function string
	// Model is the model the filter is for: the class without "Filter".
	Model string
	// File is the file name: the class in snake case plus ".go".
	File string
}

// ParseFilterName parses the argument of model:filter. "/" and "\" separate
// directories, every part is converted to StudlyCase and "Filter" is appended
// when it is missing (makeClassName of the PHP package).
func ParseFilterName(name string) (FilterName, error) {
	invalid := func(reason string) (FilterName, error) {
		return FilterName{}, fmt.Errorf("%w %q: %s", ErrInvalidName, name, reason)
	}
	parts := strings.Split(strings.ReplaceAll(name, `\`, "/"), "/")
	for i, part := range parts {
		switch {
		case part == "":
			return invalid("a part of the name is empty")
		case strings.IndexFunc(part, func(r rune) bool {
			return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-')
		}) >= 0:
			return invalid("only letters, digits, _ and - are allowed")
		case unicode.IsDigit([]rune(part)[0]):
			return invalid("a part of the name starts with a digit")
		}
		parts[i] = Studly(part)
	}
	class := parts[len(parts)-1]
	if !strings.HasSuffix(class, "Filter") {
		class += "Filter"
	}
	model := strings.TrimSuffix(class, "Filter")
	if model == "" {
		return invalid("a filter needs a model name before Filter")
	}
	dirs := make([]string, 0, len(parts)-1)
	for _, part := range parts[:len(parts)-1] {
		dirs = append(dirs, Snake(part))
	}
	return FilterName{Directories: dirs, Class: class, Function: "New" + class, Model: model, File: Snake(class) + ".go"}, nil
}

// RelativePath returns the file's path below the filters directory, with "/"
// separators: "admin/user_filter.go".
func (n FilterName) RelativePath() string {
	return strings.Join(append(append([]string{}, n.Directories...), n.File), "/")
}

// StubValues are the values the stub placeholders are replaced with.
type StubValues struct {
	// Name is the parsed name.
	Name FilterName
	// Package is the Go package of the generated file.
	Package string
	// ModelImport is the import path of the package that holds the models.
	ModelImport string
}

var placeholder = regexp.MustCompile(`\{\{[a-z_]+\}\}`)

// RenderStub replaces the placeholders of a stub (applyValuesToStub). Unknown
// {{words}} are left as they are. {{model_package}} is the last element of the
// model import path.
func RenderStub(stub string, v StubValues) string {
	modelPackage := v.ModelImport
	if i := strings.LastIndex(modelPackage, "/"); i >= 0 {
		modelPackage = modelPackage[i+1:]
	}
	values := map[string]string{
		"{{class}}":         v.Name.Class,
		"{{function}}":      v.Name.Function,
		"{{model}}":         v.Name.Model,
		"{{package}}":       v.Package,
		"{{model_import}}":  v.ModelImport,
		"{{model_package}}": modelPackage,
	}
	return placeholder.ReplaceAllStringFunc(stub, func(found string) string {
		if value, ok := values[found]; ok {
			return value
		}
		return found
	})
}

// PackageName returns the Go package name for a directory path: its last
// element, lowercased, with every character that a package name cannot hold
// removed. An empty result is "filters".
func PackageName(dir string) string {
	dir = strings.ReplaceAll(dir, `\`, "/")
	dir = dir[strings.LastIndex(dir, "/")+1:]
	var sb strings.Builder
	for _, r := range strings.ToLower(dir) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	name := sb.String()
	if name == "" || unicode.IsDigit([]rune(name)[0]) {
		return "filters"
	}
	return name
}
