package barcode

import (
	"encoding/base64"
	"image"
)

// Defaults used when an option is not set.
const (
	// defaultModuleWidth1D is the narrowest bar of a 1D barcode, in pixels.
	defaultModuleWidth1D = 2
	// defaultModuleWidth2D is the size of one module of a 2D barcode, in pixels.
	defaultModuleWidth2D = 4
	// defaultHeight is the bar height of a 1D barcode, in pixels.
	defaultHeight = 60
	// defaultQuietZone1D is the empty space left and right of a 1D barcode, in modules.
	defaultQuietZone1D = 10
	// defaultQuietZone2D is the empty space around a 2D barcode, in modules.
	defaultQuietZone2D = 4
	// defaultSecurity is the PDF417 security level.
	defaultSecurity = 4
)

// Generator builds barcodes of one type. It is an immutable value: option
// methods return a modified copy, so one Generator can be shared and reused
// freely, also between goroutines.
//
// Create it with [New]. The zero Generator has no type and fails with
// [ErrUnsupportedType] until [Generator.Type] sets one.
type Generator struct {
	typ         Type
	moduleWidth int
	height      int
	quietZone   int
	quietSet    bool
	fg, bg      Color
	fgSet       bool
	bgSet       bool
	hideText    bool
	level       ECLevel
	security    int
	securitySet bool
}

// New returns a generator for one barcode type with the default options: 2
// pixel bars (4 pixel modules for 2D types), 60 pixel bar height, a quiet zone
// of 10 modules (4 for 2D types), black on white, text below the bars in SVG
// output.
func New(t Type) Generator { return Generator{typ: t} }

// Type changes the barcode type.
func (g Generator) Type(t Type) Generator {
	g.typ = t

	return g
}

// BarcodeType returns the barcode type.
func (g Generator) BarcodeType() Type { return g.typ }

// ModuleWidth sets the width of the narrowest bar of a 1D barcode, or the size
// of one module of a 2D barcode, in pixels (the $w argument of milon/barcode).
// Zero or less restores the default: 2 for 1D and 4 for 2D types.
func (g Generator) ModuleWidth(pixels int) Generator {
	g.moduleWidth = max(pixels, 0)

	return g
}

// Height sets the bar height of a 1D barcode in pixels (the $h argument).
// Zero or less restores the default of 60. 2D types ignore it: their modules
// are square, sized by [Generator.ModuleWidth].
func (g Generator) Height(pixels int) Generator {
	g.height = max(pixels, 0)

	return g
}

// QuietZone sets the empty space around the code in modules: left and right
// for 1D types, all four sides for 2D types. Scanners need about 10 for 1D and
// 4 for QR codes. A negative value restores the default; zero removes it.
func (g Generator) QuietZone(modules int) Generator {
	g.quietZone = max(modules, 0)
	g.quietSet = modules >= 0

	return g
}

// Foreground sets the bar color (the $color argument).
func (g Generator) Foreground(c Color) Generator {
	g.fg, g.fgSet = c, true

	return g
}

// Background sets the background color. [Transparent] leaves it out.
func (g Generator) Background(c Color) Generator {
	g.bg, g.bgSet = c, true

	return g
}

// ShowText turns the text below the bars of a 1D barcode on or off (the
// $showCode argument). It applies to SVG output only: PNG and HTML output
// never print text, because the standard library has no font.
func (g Generator) ShowText(show bool) Generator {
	g.hideText = !show

	return g
}

// ErrorCorrection sets the QR code error correction level. The default is
// [LevelM]. Other types ignore it. An unknown level makes encoding fail with
// [ErrInvalidOption].
func (g Generator) ErrorCorrection(level ECLevel) Generator {
	g.level = level

	return g
}

// Security sets the PDF417 security (error correction) level from 0 to 8; the
// default is 4. Other types ignore it. A level outside 0 to 8 makes encoding
// fail with [ErrInvalidOption].
func (g Generator) Security(level int) Generator {
	g.security, g.securitySet = level, true

	return g
}

func (g Generator) foreground() Color {
	if g.fgSet {
		return g.fg
	}

	return Black()
}

func (g Generator) background() Color {
	if g.bgSet {
		return g.bg
	}

	return White()
}

// SVG renders an XML document, as milon's getBarcodeSVG().
func (g Generator) SVG(data string) (string, error) {
	e, err := g.Encode(data)
	if err != nil {
		return "", err
	}

	return g.renderSVG(e, true)
}

// SVGInline renders the <svg> element without the XML prolog, to put in an
// HTML page.
func (g Generator) SVGInline(data string) (string, error) {
	e, err := g.Encode(data)
	if err != nil {
		return "", err
	}

	return g.renderSVG(e, false)
}

// SVGDataURI returns the SVG as a data:image/svg+xml;base64 URI, ready for an
// <img src>.
func (g Generator) SVGDataURI(data string) (string, error) {
	svg, err := g.SVG(data)
	if err != nil {
		return "", err
	}

	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)), nil
}

// PNG renders a PNG image, as milon's getBarcodePNG(). It never prints text.
func (g Generator) PNG(data string) ([]byte, error) {
	e, err := g.Encode(data)
	if err != nil {
		return nil, err
	}

	return g.renderPNG(e)
}

// PNGBase64 returns the PNG as base64 text without the data: prefix, exactly
// what milon's getBarcodePNG() returns.
func (g Generator) PNGBase64(data string) (string, error) {
	b, err := g.PNG(data)
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(b), nil
}

// PNGDataURI returns the PNG as a data:image/png;base64 URI.
func (g Generator) PNGDataURI(data string) (string, error) {
	b, err := g.PNGBase64(data)
	if err != nil {
		return "", err
	}

	return "data:image/png;base64," + b, nil
}

// Image renders the barcode as an image, without text. It is what PNG
// encodes. The result is an *image.Paletted.
func (g Generator) Image(data string) (image.Image, error) {
	e, err := g.Encode(data)
	if err != nil {
		return nil, err
	}

	return g.renderImage(e)
}

// HTML renders the barcode as absolutely positioned <div> bars inside a
// container <div>, as milon's getBarcodeHTML(). It prints no text.
func (g Generator) HTML(data string) (string, error) {
	e, err := g.Encode(data)
	if err != nil {
		return "", err
	}

	return g.renderHTML(e)
}
