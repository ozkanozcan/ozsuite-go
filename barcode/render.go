package barcode

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
)

// MaxPixels is the largest image, in pixels, that rendering accepts. A larger
// request fails with [ErrImageTooLarge].
const MaxPixels = 25_000_000

// maxOption caps single sizes, so that arithmetic on them cannot overflow.
const maxOption = 100_000

const (
	textHeight   = 16 // extra pixels below the bars for the text
	textFontSize = 12
)

// layout is the pixel geometry of one rendering.
type layout struct {
	modW, rowH    int // pixel size of one module column and one module row
	quietX        int // quiet zone left and right in pixels
	quietY        int // quiet zone above and below in pixels
	width, height int // image size, without text
	extra         int // extra height for text
}

func (g Generator) layout(e *Encoded, withText bool) (layout, error) {
	twoD := e.typ.Is2D()

	modW := g.moduleWidth
	if modW == 0 {
		modW = defaultModuleWidth1D
		if twoD {
			modW = defaultModuleWidth2D
		}
	}

	quiet := g.quietZone
	if !g.quietSet {
		quiet = defaultQuietZone1D
		if twoD {
			quiet = defaultQuietZone2D
		}
	}

	rowH := g.height
	if rowH == 0 {
		rowH = defaultHeight
	}
	if twoD {
		rowH = modW * e.aspect
	}

	if modW > maxOption || rowH > maxOption || quiet > maxOption {
		return layout{}, fmt.Errorf("%w: option value above %d", ErrImageTooLarge, maxOption)
	}

	l := layout{modW: modW, rowH: rowH, quietX: quiet * modW}
	if twoD {
		l.quietY = l.quietX
	}
	l.width = e.cols*modW + 2*l.quietX
	l.height = len(e.rows)*rowH + 2*l.quietY

	if withText && !twoD && !g.hideText && e.text != "" {
		l.extra = textHeight
	}

	if int64(l.width)*int64(l.height+l.extra) > MaxPixels {
		return layout{}, fmt.Errorf("%w: %d x %d pixels", ErrImageTooLarge, l.width, l.height+l.extra)
	}

	return l, nil
}

// runs calls fn for each run of dark modules in a row: the first column and
// the number of columns.
func runs(row []bool, fn func(start, n int)) {
	for x := 0; x < len(row); {
		if !row[x] {
			x++
			continue
		}
		start := x
		for x < len(row) && row[x] {
			x++
		}
		fn(start, x-start)
	}
}

func (g Generator) renderSVG(e *Encoded, prolog bool) (string, error) {
	l, err := g.layout(e, true)
	if err != nil {
		return "", err
	}

	fg, bg := g.foreground(), g.background()
	total := l.height + l.extra

	var b strings.Builder
	if prolog {
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	}
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" version="1.1" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges">`,
		l.width, total, l.width, total)

	if bg.A != 0 {
		fmt.Fprintf(&b, `<rect width="%d" height="%d"%s/>`, l.width, total, fill(bg))
	}

	fmt.Fprintf(&b, `<path%s d="`, fill(fg))
	for y, row := range e.rows {
		top := l.quietY + y*l.rowH
		runs(row, func(start, n int) {
			x, w := l.quietX+start*l.modW, n*l.modW
			fmt.Fprintf(&b, "M%d,%dh%dv%dh-%dz", x, top, w, l.rowH, w)
		})
	}
	b.WriteString(`"/>`)

	if l.extra > 0 {
		fmt.Fprintf(&b, `<text x="%s" y="%d" text-anchor="middle" font-family="monospace" font-size="%d"%s>%s</text>`,
			strconv.FormatFloat(float64(l.width)/2, 'f', -1, 64), l.height+textHeight-4, textFontSize, fill(fg), escapeXML(e.text))
	}

	b.WriteString("</svg>")
	if prolog {
		b.WriteByte('\n')
	}

	return b.String(), nil
}

func fill(c Color) string {
	if c.A == 255 {
		return ` fill="` + c.hex() + `"`
	}

	return ` fill="` + c.hex() + `" fill-opacity="` + opacity(c.A) + `"`
}

func escapeXML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func (g Generator) renderImage(e *Encoded) (image.Image, error) {
	l, err := g.layout(e, false)
	if err != nil {
		return nil, err
	}

	fg, bg := g.foreground(), g.background()
	palette := color.Palette{
		color.NRGBA{bg.R, bg.G, bg.B, bg.A},
		color.NRGBA{fg.R, fg.G, fg.B, fg.A},
	}
	img := image.NewPaletted(image.Rect(0, 0, l.width, l.height), palette) // index 0: background

	line := make([]uint8, l.width)
	for y, row := range e.rows {
		clear(line)
		runs(row, func(start, n int) {
			for x := l.quietX + start*l.modW; x < l.quietX+(start+n)*l.modW; x++ {
				line[x] = 1
			}
		})

		for py := l.quietY + y*l.rowH; py < l.quietY+(y+1)*l.rowH; py++ {
			copy(img.Pix[py*img.Stride:], line)
		}
	}

	return img, nil
}

func (g Generator) renderPNG(e *Encoded) ([]byte, error) {
	img, err := g.renderImage(e)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("barcode: write the PNG: %w", err)
	}

	return buf.Bytes(), nil
}

func (g Generator) renderHTML(e *Encoded) (string, error) {
	l, err := g.layout(e, false)
	if err != nil {
		return "", err
	}

	fg, bg := g.foreground(), g.background()

	var b strings.Builder
	fmt.Fprintf(&b, `<div style="font-size:0;position:relative;width:%dpx;height:%dpx`, l.width, l.height)
	if bg.A != 0 {
		b.WriteString(";background-color:" + bg.css())
	}
	b.WriteString(`">`)

	for y, row := range e.rows {
		top := l.quietY + y*l.rowH
		runs(row, func(start, n int) {
			fmt.Fprintf(&b, `<div style="background-color:%s;width:%dpx;height:%dpx;position:absolute;left:%dpx;top:%dpx"></div>`,
				fg.css(), n*l.modW, l.rowH, l.quietX+start*l.modW, top)
		})
	}
	b.WriteString("</div>")

	return b.String(), nil
}
