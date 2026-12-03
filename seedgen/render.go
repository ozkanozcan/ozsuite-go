package seedgen

import (
	"database/sql/driver"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// BlobFormat is how binary columns are written into a seeder.
type BlobFormat string

const (
	// BlobHex writes the bytes as hexadecimal text decoded by a small helper
	// function at the end of the file. It is the default.
	BlobHex BlobFormat = "hex"
	// BlobBase64 writes the bytes as base64 text decoded by a helper function.
	BlobBase64 BlobFormat = "base64"
	// BlobEscaped writes a conversion of an escaped string literal, such as
	// []byte("\x00\xff"). Best for short values.
	BlobEscaped BlobFormat = "escaped"
)

// ParseBlobFormat parses "hex", "base64" or "escaped" (also "bytes"),
// ignoring case. An empty text is [BlobHex].
func ParseBlobFormat(text string) (BlobFormat, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "hex":
		return BlobHex, nil
	case "base64":
		return BlobBase64, nil
	case "escaped", "bytes":
		return BlobEscaped, nil
	}
	return "", fmt.Errorf("%w: %q is not hex, base64 or escaped", ErrBlobFormat, text)
}

// renderer writes values as Go expressions and remembers what the file needs
// beyond its imports.
type renderer struct {
	blobs BlobFormat
	// funcName is the seeder's function, the prefix of its helper functions.
	funcName string

	time, math, hex, base64 bool
}

// Quote returns a Go string literal that reads back as exactly s. Printable
// Unicode is kept as is, so non-ASCII text stays readable in the seeder;
// control characters and invisible or bidirectional marks are escaped.
func Quote(s string) string { return strconv.Quote(s) }

const (
	minInt32 = -1 << 31
	maxInt32 = 1<<31 - 1
)

func intLiteral(v int64) string {
	if v >= minInt32 && v <= maxInt32 {
		return strconv.FormatInt(v, 10)
	}
	return "int64(" + strconv.FormatInt(v, 10) + ")"
}

func uintLiteral(v uint64) string {
	switch {
	case v <= maxInt32:
		return strconv.FormatUint(v, 10)
	case v <= math.MaxInt64:
		return "int64(" + strconv.FormatUint(v, 10) + ")"
	}
	return "uint64(" + strconv.FormatUint(v, 10) + ")"
}

func (r *renderer) floatLiteral(v float64, bits int) string {
	switch {
	case math.IsNaN(v):
		r.math = true
		return "math.NaN()"
	case math.IsInf(v, 1):
		r.math = true
		return "math.Inf(1)"
	case math.IsInf(v, -1):
		r.math = true
		return "math.Inf(-1)"
	case v == 0 && math.Signbit(v):
		r.math = true
		return "math.Copysign(0, -1)"
	}
	text := strconv.FormatFloat(v, 'g', -1, bits)
	if !strings.ContainsAny(text, ".eE") {
		// Without a dot, Go reads the constant as an int.
		text += ".0"
	}
	return text
}

func (r *renderer) timeLiteral(t time.Time) string {
	r.time = true
	if t.IsZero() {
		return "time.Time{}"
	}
	zone := "time.UTC"
	if _, offset := t.Zone(); offset != 0 {
		zone = fmt.Sprintf("time.FixedZone(%s, %d)", Quote(t.Format("-07:00")), offset)
	} else {
		t = t.UTC()
	}
	return fmt.Sprintf("time.Date(%d, time.%s, %d, %d, %d, %d, %d, %s)",
		t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), zone)
}

func (r *renderer) bytesLiteral(b []byte) string {
	if len(b) == 0 {
		return "[]byte{}"
	}
	switch r.blobs {
	case BlobEscaped:
		return "[]byte(" + Quote(string(b)) + ")"
	case BlobBase64:
		r.base64 = true
		return r.funcName + "Base64(" + Quote(base64.StdEncoding.EncodeToString(b)) + ")"
	default:
		r.hex = true
		return r.funcName + "Hex(" + Quote(hex.EncodeToString(b)) + ")"
	}
}

func unsupported(v any) error {
	return fmt.Errorf("%w: %T", ErrUnsupportedValue, v)
}

// expr returns the Go expression that rebuilds v.
func (r *renderer) expr(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "nil", nil
	case bool:
		return strconv.FormatBool(v), nil
	case string:
		return Quote(v), nil
	case int:
		return intLiteral(int64(v)), nil
	case int8:
		return intLiteral(int64(v)), nil
	case int16:
		return intLiteral(int64(v)), nil
	case int32:
		return intLiteral(int64(v)), nil
	case int64:
		return intLiteral(v), nil
	case uint:
		return uintLiteral(uint64(v)), nil
	case uint8:
		return uintLiteral(uint64(v)), nil
	case uint16:
		return uintLiteral(uint64(v)), nil
	case uint32:
		return uintLiteral(uint64(v)), nil
	case uint64:
		return uintLiteral(v), nil
	case float32:
		return r.floatLiteral(float64(v), 32), nil
	case float64:
		return r.floatLiteral(v, 64), nil
	case []byte:
		if v == nil {
			return "nil", nil
		}
		return r.bytesLiteral(v), nil
	case time.Time:
		return r.timeLiteral(v), nil
	case *time.Time:
		if v == nil {
			return "nil", nil
		}
		return r.timeLiteral(*v), nil
	}
	return r.reflected(v)
}

// reflected handles what the type switch does not: Valuers, pointers and
// named types of the basic kinds.
func (r *renderer) reflected(v any) (string, error) {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return "nil", nil
	}
	if valuer, ok := v.(driver.Valuer); ok {
		inner, err := valuer.Value()
		if err != nil {
			return "", fmt.Errorf("%w: %T: %w", ErrUnsupportedValue, v, err)
		}
		if reflect.TypeOf(inner) == reflect.TypeOf(v) {
			return "", unsupported(v)
		}
		return r.expr(inner)
	}
	switch rv.Kind() {
	case reflect.Pointer:
		return r.expr(rv.Elem().Interface())
	case reflect.Bool:
		return r.expr(rv.Bool())
	case reflect.String:
		return r.expr(rv.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return r.expr(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return r.expr(rv.Uint())
	case reflect.Float32:
		return r.expr(float32(rv.Float()))
	case reflect.Float64:
		return r.expr(rv.Float())
	case reflect.Slice:
		// A named byte slice such as json.RawMessage holds text.
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return r.expr(string(rv.Bytes()))
		}
	}
	return "", unsupported(v)
}

// helpers returns the helper functions the file needs, named after the
// seeder so several seeders can share one package.
func (r *renderer) helpers() string {
	var out strings.Builder
	if r.hex {
		fmt.Fprintf(&out, "\n// %[1]sHex decodes the hexadecimal text of a binary column.\n"+
			"func %[1]sHex(text string) []byte {\n\tdata, _ := hex.DecodeString(text)\n\n\treturn data\n}\n", r.funcName)
	}
	if r.base64 {
		fmt.Fprintf(&out, "\n// %[1]sBase64 decodes the base64 text of a binary column.\n"+
			"func %[1]sBase64(text string) []byte {\n\tdata, _ := base64.StdEncoding.DecodeString(text)\n\n\treturn data\n}\n", r.funcName)
	}
	return out.String()
}
