package lighthouse

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// loadSchemaFile reads a schema file and every file it imports, recursively, as one source per
// file. An import line is "#import other.graphql" or a glob such as "#import types/*.graphql",
// resolved relative to the importing file. Each file is read once, so import cycles are harmless.
func loadSchemaFile(path string) ([]*ast.Source, error) {
	var sources []*ast.Source
	seen := map[string]bool{}
	if err := loadInto(path, seen, &sources); err != nil {
		return nil, err
	}
	return sources, nil
}

func loadInto(path string, seen map[string]bool, out *[]*ast.Source) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("lighthouse: could not read the schema file [%s]: %w", path, err)
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	if seen[absolute] {
		return nil
	}
	seen[absolute] = true

	data, err := os.ReadFile(absolute)
	if err != nil {
		return fmt.Errorf("lighthouse: could not read the schema file [%s]: %w", path, err)
	}

	// Import lines become blank lines, so line numbers in errors stay correct.
	lines := strings.Split(string(data), "\n")
	var imports []string
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#import") {
			continue
		}
		lines[i] = ""
		if target := strings.TrimSpace(strings.TrimPrefix(trimmed, "#import")); target != "" {
			imports = append(imports, target)
		}
	}
	*out = append(*out, &ast.Source{Name: absolute, Input: strings.Join(lines, "\n")})

	directory := filepath.Dir(absolute)
	for _, target := range imports {
		pattern := target
		if !filepath.IsAbs(pattern) {
			pattern = filepath.Join(directory, target)
		}
		files, err := filepath.Glob(pattern)
		if err != nil {
			return fmt.Errorf("lighthouse: the schema import [%s] in [%s] is not a valid pattern: %w", target, path, err)
		}
		sort.Strings(files)
		var regular []string
		for _, file := range files {
			if info, err := os.Stat(file); err == nil && !info.IsDir() {
				regular = append(regular, file)
			}
		}
		if len(regular) == 0 {
			return fmt.Errorf("lighthouse: the schema import [%s] in [%s] matches no file", target, path)
		}
		for _, file := range regular {
			if err := loadInto(file, seen, out); err != nil {
				return err
			}
		}
	}
	return nil
}
