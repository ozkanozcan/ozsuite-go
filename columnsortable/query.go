package columnsortable

import (
	"fmt"
	"strconv"
	"strings"
)

// Limits of a parsed query string, like PHP's max_input_vars and
// max_input_nesting_level: a request cannot make the parser allocate without bound.
const (
	maxDepth = 64
	maxPairs = 1000
)

// Value is a query parameter value: nothing, a string, or a nested list or map.
type Value struct {
	kind  valueKind
	str   string
	array Query
}

type valueKind uint8

const (
	kindNull valueKind = iota
	kindString
	kindArray
)

// Null is the value that is left out of the query string, so it drops a key.
func Null() Value { return Value{} }

// Str is a string value.
func Str(s string) Value { return Value{kind: kindString, str: s} }

// Array is a nested list or map (tags[]=a, filter[name]=x).
func Array(q Query) Value { return Value{kind: kindArray, array: q} }

// IsNull reports whether the value is Null.
func (v Value) IsNull() bool { return v.kind == kindNull }

// String returns the string of a string value and "" for the others.
func (v Value) String() string { return v.str }

// IsString reports whether the value is a string.
func (v Value) IsString() bool { return v.kind == kindString }

// Array returns the nested parameters of an array value.
func (v Value) Array() (Query, bool) { return v.array, v.kind == kindArray }

// Blank reports whether the value counts as empty for persisting: null, an
// empty string or an empty array. Links skip such keys.
func (v Value) Blank() bool {
	switch v.kind {
	case kindString:
		return v.str == ""
	case kindArray:
		return v.array.Len() == 0
	}

	return true
}

// ValueOf converts a Go value: nil and nil pointers to Null, strings, bool
// (1 or 0, as http_build_query writes them), numbers, fmt.Stringer, a
// [Query] or map[string]any to an array, and a slice to an indexed array.
func ValueOf(v any) Value {
	switch x := v.(type) {
	case nil:
		return Null()
	case Value:
		return x
	case string:
		return Str(x)
	case *string:
		if x == nil {
			return Null()
		}

		return Str(*x)
	case bool:
		if x {
			return Str("1")
		}

		return Str("0")
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return Str(fmt.Sprint(x))
	case Query:
		return Array(x)
	case map[string]any:
		q := Query{}
		for key, item := range x {
			q = q.Set(key, item)
		}

		return Array(sortedQuery(q))
	case []string:
		q := Query{}
		for i, item := range x {
			q = q.Set(strconv.Itoa(i), item)
		}

		return Array(q)
	case []any:
		q := Query{}
		for i, item := range x {
			q = q.Set(strconv.Itoa(i), item)
		}

		return Array(q)
	case fmt.Stringer:
		return Str(x.String())
	}

	return Str(fmt.Sprint(v))
}

// sortedQuery orders the keys of a map conversion so output is deterministic.
func sortedQuery(q Query) Query {
	items := append([]queryItem(nil), q.items...)
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].key < items[j-1].key; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}

	return Query{items: items}
}

type queryItem struct {
	key   string
	value Value
}

// Query is an ordered list of query parameters the way PHP reads and writes
// them: a[b]=1 nests, a[]=1 appends and [Query.Build] is http_build_query.
// Methods return a new Query; the receiver is never changed.
type Query struct {
	items []queryItem
}

// ParseQuery parses a raw query string (without the ?). Bracket keys nest, +
// is a space and invalid percent escapes are kept as they are.
func ParseQuery(raw string) Query {
	var q Query
	count := 0

	for pair := range strings.SplitSeq(raw, "&") {
		if pair == "" {
			continue
		}
		if count >= maxPairs {
			break
		}
		count++

		key, value, _ := strings.Cut(pair, "=")
		key, value = decode(key), decode(value)
		if key == "" {
			continue
		}

		base, segments := splitKey(key)
		q = q.insertPath(base, segments, Str(value))
	}

	return q
}

// Set returns the query with key set. An existing key keeps its position.
func (q Query) Set(key string, value any) Query {
	v := ValueOf(value)
	items := append([]queryItem(nil), q.items...)
	for i := range items {
		if items[i].key == key {
			items[i].value = v

			return Query{items: items}
		}
	}

	return Query{items: append(items, queryItem{key: key, value: v})}
}

// Get returns the value of key.
func (q Query) Get(key string) (Value, bool) {
	for _, it := range q.items {
		if it.key == key {
			return it.value, true
		}
	}

	return Value{}, false
}

// GetString returns the string value of key, or "" and false.
func (q Query) GetString(key string) (string, bool) {
	v, ok := q.Get(key)
	if !ok || !v.IsString() {
		return "", false
	}

	return v.str, true
}

// Has reports whether key is present, even with an empty value.
func (q Query) Has(key string) bool {
	_, ok := q.Get(key)

	return ok
}

// Filled reports whether key has a non-empty value (filled() in Laravel).
func (q Query) Filled(key string) bool {
	v, ok := q.Get(key)

	return ok && !v.Blank()
}

// Remove returns the query without key.
func (q Query) Remove(key string) Query {
	return q.Except(key)
}

// Except returns the query without the given keys.
func (q Query) Except(keys ...string) Query {
	var out Query
	for _, it := range q.items {
		skip := false
		for _, k := range keys {
			if it.key == k {
				skip = true

				break
			}
		}
		if !skip {
			out.items = append(out.items, it)
		}
	}

	return out
}

// Len returns the number of top-level parameters.
func (q Query) Len() int { return len(q.items) }

// Keys returns the top-level keys in order.
func (q Query) Keys() []string {
	keys := make([]string, len(q.items))
	for i, it := range q.items {
		keys[i] = it.key
	}

	return keys
}

// MergedInto returns base first, then q for keys base does not have: PHP's
// array_merge(base, q). A key present in both keeps the position it has in
// base and the value of q.
func (q Query) MergedInto(base Query) Query {
	out := base
	for _, it := range q.items {
		out = out.Set(it.key, it.value)
	}

	return out
}

// Build returns the query string as http_build_query writes it: + for spaces,
// %XX for everything but letters, digits and -_., brackets for nested keys, and
// no null or empty-array values.
func (q Query) Build() string {
	var b strings.Builder
	for _, it := range q.items {
		buildInto(&b, encode(it.key), it.value)
	}

	return b.String()
}

func buildInto(b *strings.Builder, key string, v Value) {
	switch v.kind {
	case kindString:
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(key + "=" + encode(v.str))
	case kindArray:
		for _, it := range v.array.items {
			buildInto(b, key+"%5B"+encode(it.key)+"%5D", it.value)
		}
	}
}

func (q Query) insertPath(base string, segments []string, v Value) Query {
	if len(segments) == 0 {
		return q.Set(base, v)
	}

	inner := Query{}
	if existing, ok := q.Get(base); ok {
		if arr, isArray := existing.Array(); isArray {
			inner = arr
		}
	}

	return q.Set(base, Array(inner.insertSegment(segments, v)))
}

func (q Query) insertSegment(segments []string, v Value) Query {
	first, rest := segments[0], segments[1:]
	if first == "" {
		first = strconv.Itoa(q.nextIndex())
	}

	return q.insertPath(first, rest, v)
}

func (q Query) nextIndex() int {
	next := 0
	for _, it := range q.items {
		if n, err := strconv.Atoi(it.key); err == nil && n >= next {
			next = n + 1
		}
	}

	return next
}

// splitKey turns a[b][c] into ("a", ["b", "c"]) and a[] into ("a", [""]). A
// key whose brackets do not close is one plain key.
func splitKey(key string) (string, []string) {
	open := strings.IndexByte(key, '[')
	if open <= 0 {
		return key, nil
	}

	base, rest := key[:open], key[open:]
	var segments []string
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest[1:], ']')
		if end < 0 {
			return key, nil
		}
		segments = append(segments, rest[1:1+end])
		rest = rest[end+2:]
		if len(segments) >= maxDepth {
			break
		}
	}

	return base, segments
}

func decode(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '+':
			out = append(out, ' ')
		case c == '%' && i+2 < len(s) && unhex(s[i+1]) >= 0 && unhex(s[i+2]) >= 0:
			out = append(out, byte(unhex(s[i+1])<<4|unhex(s[i+2])))
			i += 2
		default:
			out = append(out, c)
		}
	}

	return strings.ToValidUTF8(string(out), "�")
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}

	return -1
}

// encode is PHP's urlencode.
func encode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}

	return b.String()
}
