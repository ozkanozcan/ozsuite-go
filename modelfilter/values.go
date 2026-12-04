package modelfilter

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Query string values arrive as text, so filter methods usually convert them.
// These helpers accept the types an [Input] can hold (strings from a query
// string, numbers and booleans from JSON or code) and report whether the value
// could be converted.

// String returns the value as text. nil gives "" and false.
func String(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case []byte:
		return string(v), true
	case fmt.Stringer:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return "", false
		}
		return String(rv.Elem().Interface())
	case reflect.Slice, reflect.Array, reflect.Map, reflect.Struct, reflect.Func, reflect.Chan:
		return "", false
	}
	return fmt.Sprint(value), true
}

// Int returns the value as an integer: an integer type, a float with no
// fraction, or text such as "7".
func Int(value any) (int64, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if rv.Uint() > 1<<63-1 {
			return 0, false
		}
		return int64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if f != float64(int64(f)) {
			return 0, false
		}
		return int64(f), true
	case reflect.String:
		n, err := strconv.ParseInt(strings.TrimSpace(rv.String()), 10, 64)
		return n, err == nil
	case reflect.Pointer:
		if rv.IsNil() {
			return 0, false
		}
		return Int(rv.Elem().Interface())
	}
	return 0, false
}

// Float returns the value as a float: a number type or text such as "1.5".
func Float(value any) (float64, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	case reflect.String:
		f, err := strconv.ParseFloat(strings.TrimSpace(rv.String()), 64)
		return f, err == nil
	case reflect.Pointer:
		if rv.IsNil() {
			return 0, false
		}
		return Float(rv.Elem().Interface())
	}
	return 0, false
}

// Bool returns the value as a boolean: a bool, or text such as "1", "true",
// "on", "yes", "0", "false", "off" and "no", ignoring case, like PHP's
// filter_var with FILTER_VALIDATE_BOOLEAN. Numbers are true unless zero.
func Bool(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no":
			return false, true
		}
		return false, false
	}
	if f, ok := Float(value); ok {
		return f != 0, true
	}
	return false, false
}

// Strings returns the value as a list of text: a []string, a []any (every
// element converted), or one value as a list of one. Elements that cannot be
// converted are skipped.
func Strings(value any) []string {
	switch v := value.(type) {
	case nil:
		return nil
	case []string:
		return append([]string(nil), v...)
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]string, 0, rv.Len())
		for i := range rv.Len() {
			if s, ok := String(rv.Index(i).Interface()); ok {
				out = append(out, s)
			}
		}
		return out
	}
	if s, ok := String(value); ok {
		return []string{s}
	}
	return nil
}
