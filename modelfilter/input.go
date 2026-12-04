package modelfilter

import (
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Input is the input of a filter: ordered key and value pairs, like a request's
// query string. Filter methods run in the order the keys were added. The zero
// value is an empty input and a nil *Input reads as empty.
//
//	input := modelfilter.NewInput().Set("name", "Ada").Set("company_id", 7)
type Input struct {
	keys   []string
	values map[string]any
}

// NewInput returns an empty input.
func NewInput() *Input { return &Input{} }

// InputFromMap returns an input with the pairs of m, in key order.
func InputFromMap(m map[string]any) *Input {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	in := &Input{}
	for _, key := range keys {
		in.Set(key, m[key])
	}
	return in
}

// InputFromValues returns an input from a query string, such as
// r.URL.Query(), in key order. A key with one value is a string, a key with
// several values is a []string, and a key ending in "[]" ("tags[]=a&tags[]=b")
// is always a []string under the name without the brackets.
func InputFromValues(values url.Values) *Input {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	in := &Input{}
	for _, key := range keys {
		list := values[key]
		if name, ok := strings.CutSuffix(key, "[]"); ok {
			in.Set(name, slices.Clone(list))
			continue
		}
		switch len(list) {
		case 0:
		case 1:
			in.Set(key, list[0])
		default:
			in.Set(key, slices.Clone(list))
		}
	}
	return in
}

// Set adds a value, or replaces the value of an existing key in place, and
// returns the input.
func (in *Input) Set(key string, value any) *Input {
	if in.values == nil {
		in.values = map[string]any{}
	}
	if _, exists := in.values[key]; !exists {
		in.keys = append(in.keys, key)
	}
	in.values[key] = value
	return in
}

// Merge adds every pair of other. It is push($array) of the PHP package.
func (in *Input) Merge(other *Input) *Input {
	if other == nil {
		return in
	}
	for _, key := range other.keys {
		in.Set(key, other.values[key])
	}
	return in
}

// Get returns the value of key and whether the key is present.
func (in *Input) Get(key string) (any, bool) {
	if in == nil {
		return nil, false
	}
	value, ok := in.values[key]
	return value, ok
}

// GetOr returns the value of key, or def when the key is missing. It is
// input($key, $default) of the PHP package.
func (in *Input) GetOr(key string, def any) any {
	if value, ok := in.Get(key); ok {
		return value
	}
	return def
}

// Has reports whether key is present.
func (in *Input) Has(key string) bool {
	_, ok := in.Get(key)
	return ok
}

// Keys returns the keys in order.
func (in *Input) Keys() []string {
	if in == nil {
		return nil
	}
	return slices.Clone(in.keys)
}

// Len returns the number of pairs.
func (in *Input) Len() int {
	if in == nil {
		return 0
	}
	return len(in.keys)
}

// Clone returns a copy that can change independently.
func (in *Input) Clone() *Input {
	out := &Input{}
	if in == nil {
		return out
	}
	for _, key := range in.keys {
		out.Set(key, in.values[key])
	}
	return out
}

// Map returns the pairs as a map.
func (in *Input) Map() map[string]any {
	out := map[string]any{}
	if in == nil {
		return out
	}
	for _, key := range in.keys {
		out[key] = in.values[key]
	}
	return out
}

// Each calls fn for every pair in order and stops when fn returns false.
func (in *Input) Each(fn func(key string, value any) bool) {
	if in == nil {
		return
	}
	for _, key := range in.keys {
		if !fn(key, in.values[key]) {
			return
		}
	}
}

// retain returns a new input with the pairs keep accepts.
func (in *Input) retain(keep func(key string, value any) bool) *Input {
	out := &Input{}
	in.Each(func(key string, value any) bool {
		if keep(key, value) {
			out.Set(key, value)
		}
		return true
	})
	return out
}

// QueryValues returns the input as query string values the way PHP's
// http_build_query flattens it: lists become key[0], key[1], maps key[name],
// booleans "1" and "0", and nil is skipped. Paginators take these to keep the
// filters in their page links.
func (in *Input) QueryValues() url.Values {
	values := url.Values{}
	in.Each(func(key string, value any) bool {
		flatten(values, key, value)
		return true
	})
	return values
}

func flatten(values url.Values, prefix string, value any) {
	if value == nil {
		return
	}
	switch v := value.(type) {
	case string:
		values.Add(prefix, v)
		return
	case bool:
		if v {
			values.Add(prefix, "1")
		} else {
			values.Add(prefix, "0")
		}
		return
	case fmt.Stringer:
		if rv := reflect.ValueOf(v); rv.Kind() != reflect.Pointer || !rv.IsNil() {
			values.Add(prefix, v.String())
		}
		return
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !rv.IsNil() {
			flatten(values, prefix, rv.Elem().Interface())
		}
	case reflect.Slice, reflect.Array:
		for i := range rv.Len() {
			flatten(values, prefix+"["+strconv.Itoa(i)+"]", rv.Index(i).Interface())
		}
	case reflect.Map:
		keys := rv.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
		for _, key := range keys {
			flatten(values, prefix+"["+fmt.Sprint(key)+"]", rv.MapIndex(key).Interface())
		}
	default:
		values.Add(prefix, fmt.Sprint(value))
	}
}

// DefaultInclude is the default rule for filter input: nil, "" and empty lists
// or maps are not input. false, 0 and other values are.
func DefaultInclude(value any) bool {
	if value == nil {
		return false
	}
	if s, ok := value.(string); ok {
		return s != ""
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		return !rv.IsNil() && DefaultInclude(rv.Elem().Interface())
	case reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len() > 0
	}
	return true
}
