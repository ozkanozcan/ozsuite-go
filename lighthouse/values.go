package lighthouse

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// AttributeGetter is implemented by records that expose their attributes themselves. The default
// field resolver and @inject use it before falling back to maps and struct fields.
type AttributeGetter interface {
	GraphQLAttribute(name string) (any, bool)
}

// lazyValue is an attribute computed when a field is selected; introspection objects use it.
type lazyValue func(args map[string]any) (any, error)

// DateTimeFormat is how time.Time values are written to String and custom scalar outputs, matching
// Lighthouse's DateTime scalar.
const DateTimeFormat = "2006-01-02 15:04:05"

// attribute reads an attribute of a record: a map key, an AttributeGetter, or a struct field matched
// by its json tag, its name, or its snake_case name.
func attribute(record any, name string) (any, bool) {
	switch r := record.(type) {
	case nil:
		return nil, false
	case map[string]any:
		v, ok := r[name]
		return v, ok
	case map[string]string:
		v, ok := r[name]
		return v, ok
	case AttributeGetter:
		return r.GraphQLAttribute(name)
	}

	rv := reflect.ValueOf(record)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return nil, false
		}
		v := rv.MapIndex(reflect.ValueOf(name).Convert(rv.Type().Key()))
		if !v.IsValid() {
			return nil, false
		}
		return v.Interface(), true
	case reflect.Struct:
		return structField(rv, name)
	}
	return nil, false
}

func structField(rv reflect.Value, name string) (any, bool) {
	t := rv.Type()
	var fallback = -1
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			if v, ok := structField(rv.Field(i), name); ok {
				return v, true
			}
			continue
		}
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		if tag == "-" {
			continue
		}
		if tag == name || (tag == "" && f.Name == name) {
			return rv.Field(i).Interface(), true
		}
		if fallback < 0 && (strings.EqualFold(f.Name, name) || Snake(f.Name) == name) {
			fallback = i
		}
	}
	if fallback >= 0 {
		return rv.Field(fallback).Interface(), true
	}
	return nil, false
}

// toInt64 converts numbers and numeric strings to int64.
func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case float32:
		return floatToInt(float64(n))
	case float64:
		return floatToInt(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return floatToInt(f)
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
			return i, true
		}
	case []byte:
		return toInt64(string(n))
	case bool:
		if n {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func floatToInt(f float64) (int64, bool) {
	if f != math.Trunc(f) || f > math.MaxInt64 || f < math.MinInt64 {
		return 0, false
	}
	return int64(f), true
}

// toFloat64 converts numbers and numeric strings to float64.
func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	case []byte:
		return toFloat64(string(n))
	}
	if i, ok := toInt64(v); ok {
		if _, isBool := v.(bool); !isBool {
			return float64(i), true
		}
	}
	return 0, false
}

// toBool converts booleans, 0/1 integers and boolean strings.
func toBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case string:
		switch strings.ToLower(b) {
		case "1", "true":
			return true, true
		case "0", "false", "":
			return false, true
		}
		return false, false
	case []byte:
		return toBool(string(b))
	}
	if i, ok := toInt64(v); ok {
		return i != 0, true
	}
	return false, false
}

// toString renders scalars as text.
func toString(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case []byte:
		return string(s), true
	case time.Time:
		return s.Format(DateTimeFormat), true
	case *time.Time:
		if s == nil {
			return "", false
		}
		return s.Format(DateTimeFormat), true
	case bool:
		return strconv.FormatBool(s), true
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(s), 'f', -1, 32), true
	case json.Number:
		return s.String(), true
	case fmt.Stringer:
		return s.String(), true
	}
	if i, ok := toInt64(v); ok {
		return strconv.FormatInt(i, 10), true
	}
	return "", false
}

// keyOf normalizes a key value so that 1, int64(1) and "1" match when grouping related rows.
func keyOf(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	if i, ok := toInt64(v); ok {
		if _, isBool := v.(bool); !isBool {
			return "i" + strconv.FormatInt(i, 10), true
		}
	}
	if s, ok := toString(v); ok {
		return "s" + s, true
	}
	return fmt.Sprintf("v%v", v), true
}

// isEmptyValue reports whether a value is absent for validation: nil, an empty string or an empty list.
func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}
