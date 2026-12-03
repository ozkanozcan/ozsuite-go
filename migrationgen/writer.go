package migrationgen

import (
	"fmt"
	"os"
	"path/filepath"
)

// WriteFiles writes the migration files into dir, creating the directory
// first, and returns the written paths. A file with the same name is
// replaced. It then adds the migrations to the All list in the directory's
// migrations.go, creating the file when it does not exist, so the
// application finds them. A new migrations.go uses the generation's package
// name. It writes nothing when there are no files.
func WriteFiles(dir string, generation *Generation) ([]string, error) {
	if len(generation.Files) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("`%s`: %w", dir, err)
	}
	pkg := generation.Package
	if pkg == "" {
		pkg = DefaultPackage
	}
	written := make([]string, 0, len(generation.Files)+1)
	for _, file := range generation.Files {
		path := filepath.Join(dir, file.Filename)
		if err := os.WriteFile(path, []byte(file.Contents), 0o644); err != nil {
			return written, fmt.Errorf("`%s`: %w", path, err)
		}
		written = append(written, path)
	}

	registry := filepath.Join(dir, RegistryFile)
	source, err := os.ReadFile(registry)
	if err != nil && !os.IsNotExist(err) {
		return written, fmt.Errorf("`%s`: %w", registry, err)
	}
	updated, err := AddToRegistry(source, pkg, generation.Entries())
	if err != nil {
		return written, err
	}
	if err := os.WriteFile(registry, updated, 0o644); err != nil {
		return written, fmt.Errorf("`%s`: %w", registry, err)
	}
	return written, nil
}
