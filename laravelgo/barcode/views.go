package barcode

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/barcode"
)

// funcs returns the template functions. They start from the configured
// defaults and take the data, then option name and value pairs:
//
//	{{barcode .SKU}}
//	{{barcode .SKU "type" "C128" "height" 50}}
//	<img src="{{barcodeURI .EAN "type" "EAN13" "text" false}}" alt="EAN">
//	<img src="{{barcodePNG .Code "type" "QRCODE" "width" 6}}" alt="QR">
//
// The options are type, width, height, margin, color, background, text, level
// (QR error correction) and security (PDF417). Invalid data or options fail the
// render with the error.
func funcs(defaults Generator) template.FuncMap {
	return template.FuncMap{
		// barcode inlines an <svg> element.
		"barcode": func(data any, opts ...any) (template.HTML, error) {
			g, text, err := prepare(defaults, data, opts)
			if err != nil {
				return "", err
			}
			svg, err := g.SVGInline(text)

			return template.HTML(svg), err
		},
		// barcodeURI returns an SVG data URI for an <img src>.
		"barcodeURI": func(data any, opts ...any) (template.URL, error) {
			g, text, err := prepare(defaults, data, opts)
			if err != nil {
				return "", err
			}
			uri, err := g.SVGDataURI(text)

			return template.URL(uri), err
		},
		// barcodePNG returns a PNG data URI for an <img src>.
		"barcodePNG": func(data any, opts ...any) (template.URL, error) {
			g, text, err := prepare(defaults, data, opts)
			if err != nil {
				return "", err
			}
			uri, err := g.PNGDataURI(text)

			return template.URL(uri), err
		},
		// barcodeBase64 returns the PNG as raw base64 text, as milon's
		// getBarcodePNG() does.
		"barcodeBase64": func(data any, opts ...any) (template.HTML, error) {
			g, text, err := prepare(defaults, data, opts)
			if err != nil {
				return "", err
			}
			b64, err := g.PNGBase64(text)

			// Base64 has no characters that need escaping.
			return template.HTML(b64), err
		},
		// barcodeHTML renders the bars as <div> elements.
		"barcodeHTML": func(data any, opts ...any) (template.HTML, error) {
			g, text, err := prepare(defaults, data, opts)
			if err != nil {
				return "", err
			}
			html, err := g.HTML(text)

			return template.HTML(html), err
		},
	}
}

// prepare turns the template arguments into a generator and the data text.
func prepare(defaults Generator, data any, opts []any) (Generator, string, error) {
	if data == nil {
		return Generator{}, "", fmt.Errorf("%w: the barcode data is nil", ErrInvalidData)
	}
	if len(opts)%2 != 0 {
		return Generator{}, "", fmt.Errorf("%w: options come as name and value pairs, got %d arguments", ErrInvalidOption, len(opts))
	}

	g := defaults
	for i := 0; i < len(opts); i += 2 {
		name, ok := opts[i].(string)
		if !ok {
			return Generator{}, "", fmt.Errorf("%w: option name %v is not a string", ErrInvalidOption, opts[i])
		}

		var err error
		if g, err = option(g, name, opts[i+1]); err != nil {
			return Generator{}, "", err
		}
	}

	return g, fmt.Sprint(data), nil
}

func option(g core.Generator, name string, value any) (core.Generator, error) {
	switch name {
	case "type":
		t, err := core.ParseType(fmt.Sprint(value))
		return g.Type(t), err
	case "width":
		n, err := integer(name, value)
		return g.ModuleWidth(n), err
	case "height":
		n, err := integer(name, value)
		return g.Height(n), err
	case "margin":
		n, err := integer(name, value)
		return g.QuietZone(n), err
	case "security":
		n, err := integer(name, value)
		return g.Security(n), err
	case "color":
		c, err := core.ParseColor(fmt.Sprint(value))
		if err != nil {
			return g, err
		}
		return g.Foreground(c), nil
	case "background":
		c, err := core.ParseColor(fmt.Sprint(value))
		if err != nil {
			return g, err
		}
		return g.Background(c), nil
	case "text":
		b, err := boolean(name, value)
		return g.ShowText(b), err
	case "level":
		l, err := core.ParseECLevel(fmt.Sprint(value))
		if err != nil {
			return g, err
		}
		return g.ErrorCorrection(l), nil
	}

	return g, fmt.Errorf("%w: unknown option %q", ErrInvalidOption, name)
}

// integer reads a whole number from the kinds a template can pass.
func integer(name string, value any) (int, error) {
	switch v := value.(type) {
	case int:
		return v, nil
	case int8:
		return int(v), nil
	case int16:
		return int(v), nil
	case int32:
		return int(v), nil
	case int64:
		return clamp(v), nil
	case uint:
		return clamp(int64(min(uint64(v), math.MaxInt64))), nil
	case uint8:
		return int(v), nil
	case uint16:
		return int(v), nil
	case uint32:
		return int(v), nil
	case uint64:
		return clamp(int64(min(v, math.MaxInt64))), nil
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < math.MaxInt32 {
			return int(v), nil
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n, nil
		}
	}

	return 0, fmt.Errorf("%w: option %q needs a whole number, got %v", ErrInvalidOption, name, value)
}

// clamp keeps a number inside int32 range, far above any accepted size.
func clamp(n int64) int {
	return int(max(min(n, math.MaxInt32), math.MinInt32))
}

func boolean(name string, value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b, nil
		}
	}

	return false, fmt.Errorf("%w: option %q needs true or false, got %v", ErrInvalidOption, name, value)
}
