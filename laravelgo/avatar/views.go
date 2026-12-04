package avatar

import (
	"fmt"
	"html/template"
	"math"
	"reflect"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/avatar"
)

func itoa(n int) string { return strconv.Itoa(n) }

// viewInline is the avatar template function: an inline <svg> element.
//
//	{{avatar .Name}}
//	{{avatar .Name "size" 48 "shape" "square" "background" "#112233"}}
//
// The options are key and value pairs: size, width, height, shape, chars,
// fontSize, theme, background, foreground, borderSize, borderColor,
// borderRadius, uppercase, ascii, rtl, responsive and fontFamily.
func (p *Package) viewInline(name any, options ...any) (template.HTML, error) {
	a, err := applyViewOptions(p.Template().Create(viewText(name)), options)
	if err != nil {
		return "", err
	}

	// Every attribute value is XML-escaped and the numbers are formatted.
	return template.HTML(a.SVG()), nil
}

// viewURI is the avatarURI template function: an SVG data URI for an
// <img src>. It takes the options of avatar.
func (p *Package) viewURI(name any, options ...any) (template.URL, error) {
	a, err := applyViewOptions(p.Template().Create(viewText(name)), options)
	if err != nil {
		return "", err
	}

	return template.URL(a.SVGDataURI()), nil
}

// viewBase64 is the avatarBase64 template function: a PNG data URI for an
// <img src>. It takes the options of avatar.
func (p *Package) viewBase64(name any, options ...any) (template.URL, error) {
	a, err := applyViewOptions(p.Template().Create(viewText(name)), options)
	if err != nil {
		return "", err
	}

	uri, err := a.Base64()
	if err != nil {
		return "", err
	}

	return template.URL(uri), nil
}

// viewGravatar is the avatarGravatar template function: a Gravatar URL for an
// email. "size" sets s; every other option becomes a query parameter (d, r, ...).
//
//	<img src="{{avatarGravatar .Email "size" 80 "d" "identicon"}}" alt="">
func (p *Package) viewGravatar(name any, options ...any) (template.URL, error) {
	if len(options)%2 != 0 {
		return "", fmt.Errorf("avatar: options must be key and value pairs, got %d arguments", len(options))
	}

	a := p.Template().Create(viewText(name))
	params := map[string]string{}

	for i := 0; i < len(options); i += 2 {
		key, ok := options[i].(string)
		if !ok {
			return "", fmt.Errorf("avatar: option name %v must be a string", options[i])
		}

		if key == "size" || key == "width" {
			n, err := viewInt(options[i+1])
			if err != nil {
				return "", fmt.Errorf("avatar: option %q: %w", key, err)
			}

			a = a.WithSize(n)

			continue
		}

		params[key] = viewText(options[i+1])
	}

	return template.URL(a.GravatarWith(params)), nil
}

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

func applyViewOptions(a Avatar, options []any) (Avatar, error) {
	if len(options)%2 != 0 {
		return a, fmt.Errorf("avatar: options must be key and value pairs, got %d arguments", len(options))
	}

	var size, width, height *int

	for i := 0; i < len(options); i += 2 {
		key, ok := options[i].(string)
		if !ok {
			return a, fmt.Errorf("avatar: option name %v must be a string", options[i])
		}

		value := options[i+1]

		var err error

		switch key {
		case "size", "width", "height":
			var n int
			if n, err = viewInt(value); err == nil {
				target := map[string]**int{"size": &size, "width": &width, "height": &height}[key]
				*target = &n
			}
		case "theme":
			a = a.WithTheme(viewText(value))
		case "shape":
			var s Shape
			if s, err = core.ParseShape(viewText(value)); err == nil {
				a = a.WithShape(s)
			}
		case "chars":
			var n int
			if n, err = viewInt(value); err == nil {
				a = a.WithChars(n)
			}
		case "fontSize":
			var f float64
			if f, err = viewFloat(value); err == nil {
				a = a.WithFontSize(f)
			}
		case "background":
			a = a.WithBackground(viewText(value))
		case "foreground":
			a = a.WithForeground(viewText(value))
		case "borderSize", "borderRadius":
			var n int
			if n, err = viewInt(value); err == nil {
				b := a.Border()
				if key == "borderSize" {
					b.Size = n
				} else {
					b.Radius = n
				}

				a = a.WithBorder(b.Size, b.Color, b.Radius)
			}
		case "borderColor":
			b := a.Border()
			a = a.WithBorder(b.Size, viewText(value), b.Radius)
		case "uppercase", "ascii", "rtl", "responsive":
			var v bool
			if v, err = viewBool(value); err == nil {
				switch key {
				case "uppercase":
					a = a.WithUppercase(v)
				case "ascii":
					a = a.WithASCII(v)
				case "rtl":
					a = a.WithRTL(v)
				default:
					a = a.WithResponsive(v)
				}
			}
		case "fontFamily":
			a = a.WithFontFamily(viewText(value))
		default:
			return a, fmt.Errorf("avatar: unknown option %q, use size, width, height, shape, chars, fontSize, theme, background, foreground, borderSize, borderColor, borderRadius, uppercase, ascii, rtl, responsive, fontFamily", key)
		}

		if err != nil {
			return a, fmt.Errorf("avatar: option %q: %w", key, err)
		}
	}

	w, h := a.Width(), a.Height()
	if size != nil {
		w, h = *size, *size
	}

	if width != nil {
		w = *width
	}

	if height != nil {
		h = *height
	}

	a = a.WithDimension(w, h)

	// Keep the text in proportion when only the size changes.
	if size != nil && !hasKey(options, "fontSize") {
		a = a.WithFontSize(math.Floor(float64(w) * 0.48))
	}

	return a, nil
}

func hasKey(options []any, name string) bool {
	for i := 0; i < len(options); i += 2 {
		if k, ok := options[i].(string); ok && k == name {
			return true
		}
	}

	return false
}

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

func viewFloat(value any) (float64, error) {
	v := reflect.ValueOf(value)

	switch v.Kind() {
	case reflect.Float32, reflect.Float64:
		return v.Float(), nil
	case reflect.String:
		f, err := strconv.ParseFloat(strings.TrimSpace(v.String()), 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a number", v.String())
		}

		return f, nil
	}

	n, err := viewInt(value)

	return float64(n), err
}

func viewBool(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		return strconv.ParseBool(strings.TrimSpace(v))
	}

	return false, fmt.Errorf("%v is not true or false", value)
}
