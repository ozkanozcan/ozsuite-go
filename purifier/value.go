package purifier

import (
	"reflect"
)

// CleanSlice returns a new slice with every element cleaned with the default
// profile. A nil slice stays nil.
func (p *Purifier) CleanSlice(items []string) []string {
	return cleanSlice(p.sanitizers[p.def], items)
}

// CleanSliceWith is [Purifier.CleanSlice] with a named profile.
func (p *Purifier) CleanSliceWith(items []string, name string) ([]string, error) {
	sanitizer, err := p.Sanitizer(name)
	if err != nil {
		return nil, err
	}

	return cleanSlice(sanitizer, items), nil
}

func cleanSlice(s *Sanitizer, items []string) []string {
	if items == nil {
		return nil
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = s.Clean(item)
	}

	return out
}

// CleanMap returns a new map with every value cleaned with the default
// profile. Keys are kept as they are. A nil map stays nil.
func (p *Purifier) CleanMap(items map[string]string) map[string]string {
	return cleanMap(p.sanitizers[p.def], items)
}

// CleanMapWith is [Purifier.CleanMap] with a named profile.
func (p *Purifier) CleanMapWith(items map[string]string, name string) (map[string]string, error) {
	sanitizer, err := p.Sanitizer(name)
	if err != nil {
		return nil, err
	}

	return cleanMap(sanitizer, items), nil
}

func cleanMap(s *Sanitizer, items map[string]string) map[string]string {
	if items == nil {
		return nil
	}
	out := make(map[string]string, len(items))
	for key, item := range items {
		out[key] = s.Clean(item)
	}

	return out
}

// CleanAny cleans every string inside a decoded JSON style value with the
// default profile and returns the result as a new value: a string, a []string,
// a map[string]string, and any nesting of []any and map[string]any. Other
// values (numbers, booleans, nil) are returned unchanged. The input is not
// modified.
func (p *Purifier) CleanAny(value any) any {
	return cleanAny(p.sanitizers[p.def], value)
}

// CleanAnyWith is [Purifier.CleanAny] with a named profile.
func (p *Purifier) CleanAnyWith(value any, name string) (any, error) {
	sanitizer, err := p.Sanitizer(name)
	if err != nil {
		return nil, err
	}

	return cleanAny(sanitizer, value), nil
}

func cleanAny(s *Sanitizer, value any) any {
	switch v := value.(type) {
	case string:
		return s.Clean(v)
	case []string:
		return cleanSlice(s, v)
	case map[string]string:
		return cleanMap(s, v)
	case []any:
		if v == nil {
			return v
		}
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cleanAny(s, item)
		}

		return out
	case map[string]any:
		if v == nil {
			return v
		}
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = cleanAny(s, item)
		}

		return out
	}

	return value
}

// StructTag is the struct tag that marks a field for [Purifier.CleanStruct].
// Its value is a profile name; an empty value (`purify:""`) means the default
// profile and "-" skips the field.
const StructTag = "purify"

// CleanStruct cleans, in place, every field of *target that carries a purify
// tag, with the profile the tag names (the default profile when the tag is
// empty). It descends into nested structs, pointers to structs and slices,
// arrays and map values of structs, so a form with a list of comments is
// handled in one call:
//
//	type Post struct {
//		Title string `purify:"text"`
//		Body  string `purify:"rich-text"`
//		Tags  []string `purify:"strict"`
//		Notes []Note
//	}
//
// Tagged fields may be a string (or a type with string kind), a pointer to
// one, a slice or array of them, or a map with string keys and such values.
// Untagged fields are never touched. It returns ErrInvalidTarget when target
// is not a non-nil pointer to a struct, a *ProfileError for an unknown profile
// name (before it changes anything in that field) and ErrUnsupportedField for
// a tagged field of another type or an unexported one. Fields cleaned before
// an error keep their cleaned value.
func (p *Purifier) CleanStruct(target any) error {
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
		return ErrInvalidTarget
	}

	return p.cleanStruct(value.Elem(), map[uintptr]struct{}{})
}

func (p *Purifier) cleanStruct(value reflect.Value, seen map[uintptr]struct{}) error {
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		tag, tagged := field.Tag.Lookup(StructTag)
		fieldValue := value.Field(i)

		if tagged && tag == "-" {
			continue
		}
		if tagged {
			if !field.IsExported() {
				return unsupported(typ, field, "unexported")
			}
			sanitizer, err := p.Sanitizer(tag)
			if err != nil {
				return err
			}
			if !cleanValue(sanitizer, fieldValue) {
				return unsupported(typ, field, field.Type.String())
			}

			continue
		}
		if field.IsExported() {
			if err := p.descend(fieldValue, seen); err != nil {
				return err
			}
		}
	}

	return nil
}

// descend looks for tagged fields inside untagged values.
func (p *Purifier) descend(value reflect.Value, seen map[uintptr]struct{}) error {
	switch value.Kind() {
	case reflect.Struct:
		return p.cleanStruct(value, seen)
	case reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		if _, done := seen[value.Pointer()]; done {
			return nil
		}
		seen[value.Pointer()] = struct{}{}

		return p.descend(value.Elem(), seen)
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return nil
		}
		if !holdsStructs(value.Type().Elem()) {
			return nil
		}
		for i := 0; i < value.Len(); i++ {
			if err := p.descend(value.Index(i), seen); err != nil {
				return err
			}
		}
	case reflect.Map:
		if value.IsNil() || !holdsStructs(value.Type().Elem()) {
			return nil
		}
		// Map values are not addressable: clean a copy and store it back.
		iter := value.MapRange()
		for iter.Next() {
			copied := reflect.New(value.Type().Elem()).Elem()
			copied.Set(iter.Value())
			if err := p.descend(copied, seen); err != nil {
				return err
			}
			value.SetMapIndex(iter.Key(), copied)
		}
	case reflect.Interface:
		if value.IsNil() {
			return nil
		}
		inner := value.Elem()
		if inner.Kind() == reflect.Pointer {
			return p.descend(inner, seen)
		}
	}

	return nil
}

func holdsStructs(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}

	return t.Kind() == reflect.Struct || t.Kind() == reflect.Interface
}

// cleanValue cleans a tagged settable value and reports whether its type is
// supported.
func cleanValue(s *Sanitizer, value reflect.Value) bool {
	switch value.Kind() {
	case reflect.String:
		value.SetString(s.Clean(value.String()))
	case reflect.Pointer:
		if value.IsNil() {
			return supportedType(value.Type())
		}

		return cleanValue(s, value.Elem())
	case reflect.Slice:
		if !supportedType(value.Type()) {
			return false
		}
		for i := 0; i < value.Len(); i++ {
			cleanValue(s, value.Index(i))
		}
	case reflect.Array:
		if !supportedType(value.Type()) {
			return false
		}
		for i := 0; i < value.Len(); i++ {
			cleanValue(s, value.Index(i))
		}
	case reflect.Map:
		if !supportedType(value.Type()) {
			return false
		}
		iter := value.MapRange()
		for iter.Next() {
			cleaned := reflect.New(value.Type().Elem()).Elem()
			cleaned.Set(iter.Value())
			cleanValue(s, cleaned)
			value.SetMapIndex(iter.Key(), cleaned)
		}
	default:
		return false
	}

	return true
}

// supportedType reports whether a tagged field type is made of strings.
func supportedType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return supportedType(t.Elem())
	case reflect.Map:
		return t.Key().Kind() == reflect.String && supportedType(t.Elem())
	}

	return false
}
