package avatar

import (
	"bytes"
	_ "embed" // the bundled font
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// MaxSide is the largest side of a rendered image in pixels (a 4096 square
// is 64 MiB of RGBA).
const MaxSide = 4096

//go:embed fonts/OpenSans-Bold.ttf
var embeddedFontData []byte

var (
	embeddedOnce sync.Once
	embeddedFont *opentype.Font
	embeddedErr  error
)

func loadFont(f Font) (*opentype.Font, error) {
	wrap := func(err error) error { return fmt.Errorf("%w: could not load %s: %v", ErrFont, f.label(), err) }

	switch {
	case f.data != nil:
		parsed, err := opentype.Parse(f.data)
		if err != nil {
			return nil, wrap(err)
		}

		return parsed, nil
	case f.path != "":
		data, err := os.ReadFile(f.path)
		if err != nil {
			return nil, wrap(err)
		}

		parsed, err := opentype.Parse(data)
		if err != nil {
			return nil, wrap(err)
		}

		return parsed, nil
	}

	embeddedOnce.Do(func() { embeddedFont, embeddedErr = opentype.Parse(embeddedFontData) })

	if embeddedErr != nil {
		return nil, wrap(embeddedErr)
	}

	return embeddedFont, nil
}

// Render draws the avatar into straight-alpha RGBA pixels (the
// getImageObject of the PHP package).
//
// It returns ErrInvalidDimension for a side of zero or above MaxSide,
// ErrInvalidColor for a color it cannot read and ErrFont when the font cannot
// be loaded.
func (a Avatar) Render() (*image.NRGBA, error) {
	w, h := a.current.width, a.current.height
	if w <= 0 || h <= 0 || w > MaxSide || h > MaxSide {
		return nil, fmt.Errorf("%w %dx%d: both sides must be between 1 and %d pixels", ErrInvalidDimension, w, h, MaxSide)
	}

	bg, err := ParseColor(a.background)
	if err != nil {
		return nil, err
	}

	fg, err := ParseColor(a.foreground)
	if err != nil {
		return nil, err
	}

	bc, err := ParseColor(a.BorderColor())
	if err != nil {
		return nil, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	a.drawShape(img, bg, bc)

	initials := a.Initials()
	if len(bytes.TrimSpace([]byte(initials))) > 0 {
		parsed, err := loadFont(a.font)
		if err != nil {
			return nil, err
		}

		if err := drawText(img, initials, parsed, a.current.fontSize, fg); err != nil {
			return nil, err
		}
	}

	return img, nil
}

// PNG returns the avatar as PNG bytes.
func (a Avatar) PNG() ([]byte, error) {
	img, err := a.Render()
	if err != nil {
		return nil, err
	}

	return encodePNG(img)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncode, err)
	}

	return buf.Bytes(), nil
}

// DataURI encodes img as PNG and wraps it in a data:image/png;base64,... URI.
func DataURI(img image.Image) (string, error) {
	data, err := encodePNG(img)
	if err != nil {
		return "", err
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}

const pngPrefix = "data:image/png;base64,"

// Base64 returns the avatar as a data:image/png;base64,... URI for an
// <img src>. The result is cached in the avatar's cache (a process-local
// MemoryCache unless replaced) when the config enables caching.
func (a Avatar) Base64() (string, error) {
	cfg := a.config.Cache
	if !cfg.Active() || a.cache == nil {
		return a.renderURI()
	}

	key := a.CacheKey()

	// Only trust values that look like a PNG data URI.
	if hit, ok := a.cache.Get(key); ok && len(hit) > len(pngPrefix) && hit[:len(pngPrefix)] == pngPrefix {
		return hit, nil
	}

	uri, err := a.renderURI()
	if err != nil {
		return "", err
	}

	a.cache.Put(key, uri, cfg.TTL())

	return uri, nil
}

func (a Avatar) renderURI() (string, error) {
	img, err := a.Render()
	if err != nil {
		return "", err
	}

	return DataURI(img)
}

// Placeholder returns a small blurred PNG data URI for lazy loading (the
// toPlaceholder of the PHP package): the avatar at width x height with a
// quarter of the width as font size.
func (a Avatar) Placeholder(width, height int) (string, error) {
	img, err := a.WithDimension(width, height).WithFontSize(float64(width) / 4).Render()
	if err != nil {
		return "", err
	}

	return DataURI(Blur(img, max(min(width, height)/12, 1)))
}

// JPEG encodes img as JPEG. JPEG has no alpha channel, so transparent areas
// are flattened onto white.
func JPEG(img image.Image, quality int) ([]byte, error) {
	quality = min(max(quality, 1), 100)
	b := img.Bounds()
	flat := image.NewRGBA(b)
	draw.Draw(flat, b, image.NewUniform(White.toStd()), image.Point{}, draw.Src)
	draw.Draw(flat, b, img, b.Min, draw.Over)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncode, err)
	}

	return buf.Bytes(), nil
}

// blend composites src (straight alpha, scaled by coverage) over the pixel.
func blend(img *image.NRGBA, x, y int, src Color, coverage float64) {
	if coverage <= 0 {
		return
	}

	coverage = min(coverage, 1)
	sa := float64(src.A) / 255 * coverage

	if sa <= 0 {
		return
	}

	i := img.PixOffset(x, y)
	p := img.Pix[i : i+4 : i+4]
	da := float64(p[3]) / 255
	oa := sa + da*(1-sa)
	ch := [3]uint8{src.R, src.G, src.B}

	for c := range 3 {
		v := (float64(ch[c])*sa + float64(p[c])*da*(1-sa)) / oa
		p[c] = uint8(math.Round(math.Min(math.Max(v, 0), 255)))
	}

	p[3] = uint8(math.Round(math.Min(math.Max(oa*255, 0), 255)))
}

func roundedBoxDistance(px, py, hw, hh, r float64) float64 {
	qx := math.Abs(px) - (hw - r)
	qy := math.Abs(py) - (hh - r)

	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func coverage(distance float64) float64 { return math.Min(math.Max(0.5-distance, 0), 1) }

func (a Avatar) drawShape(img *image.NRGBA, background, borderColor Color) {
	w, h := float64(a.current.width), float64(a.current.height)
	border := float64(max(a.current.border.Size, 0))
	half := border / 2
	cx, cy := w/2, h/2
	hw, hh := math.Max((w-border)/2, 0), math.Max((h-border)/2, 0)
	circle := a.current.shape == Circle
	radius := hw

	if !circle {
		radius = math.Min(math.Min(float64(max(a.current.border.Radius, 0)), hw), hh)
	}

	// Signed distance to the box grown by grow (negative shrinks).
	distance := func(dx, dy, grow float64) float64 {
		bw, bh := hw+grow, hh+grow

		switch {
		case circle:
			return math.Hypot(dx, dy) - (radius + grow)
		case radius > 0:
			return roundedBoxDistance(dx, dy, bw, bh, math.Min(math.Min(math.Max(radius+grow, 0), bw), bh))
		}

		return roundedBoxDistance(dx, dy, bw, bh, 0)
	}

	innerOK := hw-half > 0 && hh-half > 0

	for y := range a.current.height {
		for x := range a.current.width {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy

			blend(img, x, y, background, coverage(distance(dx, dy, 0)))

			if border > 0 {
				outer := coverage(distance(dx, dy, half))
				inner := 0.0

				if innerOK {
					inner = coverage(distance(dx, dy, -half))
				}

				blend(img, x, y, borderColor, outer*(1-inner))
			}
		}
	}
}

func drawText(img *image.NRGBA, text string, f *opentype.Font, size float64, color Color) error {
	if size <= 0 {
		return nil
	}

	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFont, err)
	}

	defer face.Close()

	type placed struct {
		r rune
		x fixed.Int26_6
	}

	var (
		glyphs []placed
		caret  fixed.Int26_6
		prev   rune
	)

	for i, r := range []rune(text) {
		if i > 0 {
			caret += face.Kern(prev, r)
		}

		glyphs = append(glyphs, placed{r, caret})

		adv, ok := face.GlyphAdvance(r)
		if !ok {
			adv, _ = face.GlyphAdvance(0xFFFD)
		}

		caret += adv
		prev = r
	}

	// Ink box with the baseline at y = 0.
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	found := false

	for _, g := range glyphs {
		b, _, ok := face.GlyphBounds(g.r)
		if !ok || b.Empty() {
			continue
		}

		found = true
		minX = math.Min(minX, float64(g.x+b.Min.X)/64)
		maxX = math.Max(maxX, float64(g.x+b.Max.X)/64)
		minY = math.Min(minY, float64(b.Min.Y)/64)
		maxY = math.Max(maxY, float64(b.Max.Y)/64)
	}

	if !found {
		return nil
	}

	shiftX := float64(img.Bounds().Dx())/2 - (minX+maxX)/2
	shiftY := float64(img.Bounds().Dy())/2 - (minY+maxY)/2
	bounds := img.Bounds()

	for _, g := range glyphs {
		dot := fixed.Point26_6{
			X: g.x + fixed.Int26_6(math.Round(shiftX*64)),
			Y: fixed.Int26_6(math.Round(shiftY * 64)),
		}

		dr, mask, maskp, _, ok := face.Glyph(dot, g.r)
		if !ok {
			continue
		}

		dr = dr.Intersect(bounds)

		for y := dr.Min.Y; y < dr.Max.Y; y++ {
			for x := dr.Min.X; x < dr.Max.X; x++ {
				_, _, _, ma := mask.At(maskp.X+x-dr.Min.X, maskp.Y+y-dr.Min.Y).RGBA()
				blend(img, x, y, color, float64(ma)/65535)
			}
		}
	}

	return nil
}
