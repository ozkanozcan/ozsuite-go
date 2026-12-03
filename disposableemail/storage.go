package disposableemail

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SaveFile writes the domain list to path as a JSON array, atomically (a
// temporary file in the same folder, then a rename), creating missing folders.
// The list is normalized first. An empty list is refused with [ErrEmptyList] so
// a failed fetch can never wipe the stored list.
func SaveFile(path string, domains []string) error {
	list := NormalizeDomains(domains)
	if len(list) == 0 {
		return ErrEmptyList
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("disposableemail: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".disposable-*.tmp")
	if err != nil {
		return fmt.Errorf("disposableemail: %w", err)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("disposableemail: %w", err)
	}
	if err := os.Chmod(name, 0o644); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("disposableemail: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("disposableemail: %w", err)
	}

	return nil
}

// LoadFile reads a list written by [SaveFile]. A missing file returns an error
// that matches [fs.ErrNotExist]; a file that is not a JSON array of strings
// returns [ErrInvalidSource].
func LoadFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("disposableemail: %w", err)
	}

	return ParseDomains(data)
}

// RemoveFile deletes a stored list. A missing file is not an error.
func RemoveFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("disposableemail: %w", err)
	}

	return nil
}

// Load returns the best available list: the stored file at path when it exists
// and holds domains, otherwise the bundled list. This is the order the PHP
// package uses (storage first, then the shipped list).
func Load(path string) ([]string, error) {
	if path != "" {
		list, err := LoadFile(path)
		switch {
		case err == nil && len(list) > 0:
			return list, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}

	return Embedded()
}
