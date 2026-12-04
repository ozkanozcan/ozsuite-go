package localization

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Translator provides the translated URL segments of named routes, the part of
// Laravel's translator that the PHP package uses ("routes.about" is "acerca-de" in es).
type Translator interface {
	// Has reports whether key has a translation in locale.
	Has(key, locale string) bool
	// Get returns the translation of key in locale. A missing key returns the key.
	Get(key, locale string) string
}

// MapTranslator is an in-memory Translator: locale, then key, then segment.
//
//	localization.MapTranslator{"es": {"routes.about": "acerca-de"}}
type MapTranslator map[string]map[string]string

// Has implements Translator.
func (m MapTranslator) Has(key, locale string) bool {
	_, ok := m[locale][key]
	return ok
}

// Get implements Translator.
func (m MapTranslator) Get(key, locale string) string {
	if v, ok := m[locale][key]; ok {
		return v
	}
	return key
}

// LoadJSON reads translations from fsys laid out like Laravel's lang
// directory with JSON files: dir/<locale>/<file>.json. Nested objects are
// flattened with dots and every key is prefixed by the file name, so
// lang/es/routes.json {"about": "acerca-de"} becomes "routes.about". Only the
// locales in the list are read; a locale without a directory is skipped.
func LoadJSON(fsys fs.FS, dir string, locales []string) (MapTranslator, error) {
	out := MapTranslator{}
	for _, locale := range locales {
		files, err := fs.Glob(fsys, path.Join(dir, locale, "*.json"))
		if err != nil {
			return nil, fmt.Errorf("localization: listing translations of %s: %w", locale, err)
		}
		sort.Strings(files)
		for _, file := range files {
			data, err := fs.ReadFile(fsys, file)
			if err != nil {
				return nil, fmt.Errorf("localization: reading %s: %w", file, err)
			}
			var tree map[string]any
			if err := json.Unmarshal(data, &tree); err != nil {
				return nil, fmt.Errorf("localization: parsing %s: %w", file, err)
			}
			if out[locale] == nil {
				out[locale] = map[string]string{}
			}
			flatten(out[locale], strings.TrimSuffix(path.Base(file), ".json"), tree)
		}
	}
	return out, nil
}

func flatten(into map[string]string, prefix string, tree map[string]any) {
	for k, v := range tree {
		key := prefix + "." + k
		switch v := v.(type) {
		case string:
			into[key] = v
		case map[string]any:
			flatten(into, key, v)
		}
	}
}
