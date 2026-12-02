package qrcode

import (
	"fmt"
	"html/template"
	"math"
	"reflect"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/qrcode"
)

// viewInline is the qrcode template function: an inline <svg> element.
//
//	{{qrcode .URL}}
//	{{qrcode .URL "size" 160 "color" "#1d4ed8"}}
//
// The options are key and value pairs that override the configured defaults:
// size, margin, ec, color, background, style and encoding.
func (p *Package) viewInline(data any, options ...any) (template.HTML, error) {
	b, err := applyViewOptions(p.Builder(), options, false)
	if err != nil {
		return "", err
	}

	svg, err := b.SVGInline(viewText(data))
	if err != nil {
		return "", err
	}

	// The element holds only numbers and validated colors, so it is safe markup.
	return template.HTML(svg), nil
}

// viewURI is the qrcodeURI template function: a data URI for an <img src>,
// SVG unless the "format" option says png.
//
//	<img src="{{qrcodeURI .URL "margin" 1}}" alt="QR code">
//
// It takes the options of qrcode and "format".
func (p *Package) viewURI(data any, options ...any) (template.URL, error) {
	b, err := applyViewOptions(p.Builder(), options, true)
	if err != nil {
		return "", err
	}

	uri, err := b.DataURI(viewText(data))
	if err != nil {
		return "", err
	}

	return template.URL(uri), nil
}

// viewText turns the data argument into text. Templates pass values as they
// are, so accept more than string.
func viewText(data any) string {
	switch v := data.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(data)
	}
}

func applyViewOptions(b Builder, options []any, allowFormat bool) (Builder, error) {
	if len(options)%2 != 0 {
		return b, fmt.Errorf("qrcode: options must be key and value pairs, got %d arguments", len(options))
	}

	for i := 0; i < len(options); i += 2 {
		key, ok := options[i].(string)
		if !ok {
			return b, fmt.Errorf("qrcode: option name %v must be a string", options[i])
		}

		value := options[i+1]

		var err error

		switch key {
		case "size":
			var n int
			if n, err = viewInt(value); err == nil {
				b = b.Size(n)
			}
		case "margin":
			var n int
			if n, err = viewInt(value); err == nil {
				b = b.Margin(n)
			}
		case "ec":
			var level ErrorCorrection
			if level, err = viewEnum(value, core.ParseErrorCorrection); err == nil {
				b = b.ErrorCorrection(level)
			}
		case "color":
			var c Color
			if c, err = viewColor(value); err == nil {
				b = b.Foreground(c)
			}
		case "background":
			var c Color
			if c, err = viewColor(value); err == nil {
				b = b.Background(c)
			}
		case "style":
			var s Style
			if s, err = viewEnum(value, core.ParseStyle); err == nil {
				b = b.Style(s)
			}
		case "encoding":
			var e Encoding
			if e, err = viewEnum(value, core.ParseEncoding); err == nil {
				b = b.Encoding(e)
			}
		case "format":
			if !allowFormat {
				return b, fmt.Errorf("qrcode: the format option is only for qrcodeURI")
			}

			var f Format
			if f, err = viewEnum(value, core.ParseFormat); err == nil {
				b = b.Format(f)
			}
		default:
			names := "size, margin, ec, color, background, style, encoding"
			if allowFormat {
				names += ", format"
			}

			return b, fmt.Errorf("qrcode: unknown option %q, use %s", key, names)
		}

		if err != nil {
			return b, fmt.Errorf("qrcode: option %q: %w", key, err)
		}
	}

	return b, b.Validate()
}

// viewInt reads a whole number from the types a template can hold: any
// integer, a float with no fraction, or a numeric string.
func viewInt(value any) (int, error) {
	v := reflect.ValueOf(value)

	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(v.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() > math.MaxInt32 {
			return 0, fmt.Errorf("%d is too large", v.Uint())
		}

		return int(v.Uint()), nil
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if f != math.Trunc(f) || math.Abs(f) > math.MaxInt32 {
			return 0, fmt.Errorf("%v is not a whole number", f)
		}

		return int(f), nil
	case reflect.String:
		n, err := strconv.Atoi(strings.TrimSpace(v.String()))
		if err != nil {
			return 0, fmt.Errorf("%q is not a whole number", v.String())
		}

		return n, nil
	default:
		return 0, fmt.Errorf("%v is not a number", value)
	}
}

func viewColor(value any) (Color, error) {
	return viewEnum(value, core.ParseColor)
}

// viewEnum accepts the option as its own type, or as text to parse.
func viewEnum[T any](value any, parse func(string) (T, error)) (T, error) {
	if v, ok := value.(T); ok {
		return v, nil
	}

	var zero T

	switch s := value.(type) {
	case string:
		return parse(s)
	case fmt.Stringer:
		return parse(s.String())
	default:
		return zero, fmt.Errorf("%v is not text", value)
	}
}
