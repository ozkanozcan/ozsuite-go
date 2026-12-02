package breadcrumbs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Params are the parameters a breadcrumb is generated with, like the
// arguments of Breadcrumbs::render('post', $post) in diglactic's package.
// A route's path parameters arrive as strings; [Params.Int] converts them.
// A nil Params is valid and empty.
type Params map[string]any

// With returns a copy of p with name set to value. The receiver is not
// changed, so it is safe on a nil Params.
func (p Params) With(name string, value any) Params {
	out := make(Params, len(p)+1)
	for k, v := range p {
		out[k] = v
	}
	out[name] = value

	return out
}

// Has reports whether the parameter is present.
func (p Params) Has(name string) bool {
	_, ok := p[name]

	return ok
}

// Get returns the raw value of a parameter.
func (p Params) Get(name string) (any, bool) {
	v, ok := p[name]

	return v, ok
}

// String returns a parameter as text: strings as they are, numbers, booleans
// and fmt.Stringer values formatted. ok is false when the parameter is missing
// or has another type.
func (p Params) String(name string) (string, bool) {
	switch v := p[name].(type) {
	case string:
		return v, true
	case fmt.Stringer:
		return v.String(), true
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprint(v), true
	default:
		return "", false
	}
}

// Int returns a parameter as an integer. Integer types convert, floats only
// when they hold a whole number, and strings such as "5" parse, which is how
// route parameters arrive. ok is false when it is missing or not an integer.
func (p Params) Int(name string) (int64, bool) {
	switch v := p[name].(type) {
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		return uintToInt(uint64(v))
	case uint8:
		return int64(v), true
	case uint16:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		return uintToInt(v)
	case float32:
		return floatToInt(float64(v))
	case float64:
		return floatToInt(v)
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)

		return n, err == nil
	default:
		return 0, false
	}
}

// Bool returns a parameter as a boolean. Strings parse with strconv.ParseBool.
func (p Params) Bool(name string) (bool, bool) {
	switch v := p[name].(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(v))

		return b, err == nil
	default:
		return false, false
	}
}

func uintToInt(v uint64) (int64, bool) {
	if v > math.MaxInt64 {
		return 0, false
	}

	return int64(v), true
}

func floatToInt(v float64) (int64, bool) {
	if v != math.Trunc(v) || v < math.MinInt64 || v >= math.MaxInt64 {
		return 0, false
	}

	return int64(v), true
}
