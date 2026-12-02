package qrcode

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"  // register GIF for logos
	_ "image/jpeg" // register JPEG for logos
	"image/png"
)

// maxLogoPixels caps the decoded logo so a hostile image cannot exhaust
// memory.
const maxLogoPixels = 4096 * 4096

func renderPNG(m *Matrix, b Builder) ([]byte, error) {
	total := m.width + b.margin*2
	scale := b.size / total

	if scale == 0 {
		return nil, &SizeError{Size: b.size, Minimum: total}
	}

	offset := (b.size - scale*total) / 2
	origin := offset + b.margin*scale

	var img image.Image
	if len(b.logo) == 0 {
		img = drawPaletted(m, b, scale, origin)
	} else {
		logo, err := decodeLogo(b.logo)
		if err != nil {
			return nil, err
		}

		canvas := drawNRGBA(m, b, scale, origin)
		mergeLogo(canvas, logo, scale*m.width, origin, b.logoRatio)
		img = canvas
	}

	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, fmt.Errorf("qrcode: writing the PNG: %w", err)
	}

	return out.Bytes(), nil
}

// moduleBounds returns the pixel rectangle of module (x, y).
func moduleBounds(x, y, scale, origin int) image.Rectangle {
	left, top := origin+x*scale, origin+y*scale

	return image.Rect(left, top, left+scale, top+scale)
}

// isRound reports whether the module is drawn as a disc.
func isRound(m *Matrix, b Builder, x, y int) bool {
	return b.style == StyleDot && !m.isFinder(x, y)
}

// insideDisc reports whether pixel (dx, dy) of a scale x scale module lies in
// the inscribed circle.
func insideDisc(dx, dy, scale int) bool {
	radius := float64(scale) / 2
	cx, cy := float64(dx)+0.5-radius, float64(dy)+0.5-radius

	return cx*cx+cy*cy <= radius*radius
}

// drawPaletted draws a two-color image, which PNG stores at one bit per
// pixel. It is the compact path used when no logo is merged.
func drawPaletted(m *Matrix, b Builder, scale, origin int) *image.Paletted {
	palette := color.Palette{toNRGBA(b.background), toNRGBA(b.foreground)}
	img := image.NewPaletted(image.Rect(0, 0, b.size, b.size), palette)

	for y := 0; y < m.width; y++ {
		for x := 0; x < m.width; x++ {
			if !m.IsDark(x, y) {
				continue
			}

			rect := moduleBounds(x, y, scale, origin)
			round := isRound(m, b, x, y)

			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					if round && !insideDisc(dx, dy, scale) {
						continue
					}

					img.SetColorIndex(rect.Min.X+dx, rect.Min.Y+dy, 1)
				}
			}
		}
	}

	return img
}

// drawNRGBA draws the code on a true-color canvas, the base for a logo merge.
func drawNRGBA(m *Matrix, b Builder, scale, origin int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, b.size, b.size))
	draw.Draw(img, img.Bounds(), image.NewUniform(toNRGBA(b.background)), image.Point{}, draw.Src)

	fg := toNRGBA(b.foreground)

	for y := 0; y < m.width; y++ {
		for x := 0; x < m.width; x++ {
			if !m.IsDark(x, y) {
				continue
			}

			rect := moduleBounds(x, y, scale, origin)
			round := isRound(m, b, x, y)

			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					if round && !insideDisc(dx, dy, scale) {
						continue
					}

					img.SetNRGBA(rect.Min.X+dx, rect.Min.Y+dy, fg)
				}
			}
		}
	}

	return img
}

func toNRGBA(c Color) color.NRGBA {
	return color.NRGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()}
}

// decodeLogo reads a PNG, JPEG or GIF logo.
func decodeLogo(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidLogo, err)
	}

	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxLogoPixels {
		return nil, fmt.Errorf("%w: %dx%d pixels is not a usable size", ErrInvalidLogo, cfg.Width, cfg.Height)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidLogo, err)
	}

	return img, nil
}

// mergeLogo scales the logo to ratio of the code's width and draws it, centered,
// over the modules.
func mergeLogo(dst *image.NRGBA, logo image.Image, codeWidth, origin int, ratio float64) {
	bounds := logo.Bounds()
	lw, lh := bounds.Dx(), bounds.Dy()

	target := max(int(float64(codeWidth)*ratio), 1)
	factor := float64(target) / float64(max(lw, lh))
	width := max(int(float64(lw)*factor+0.5), 1)
	height := max(int(float64(lh)*factor+0.5), 1)
	left := origin + (codeWidth-width)/2
	top := origin + (codeWidth-height)/2

	scaled := scaleBilinear(logo, width, height)
	draw.Draw(dst, image.Rect(left, top, left+width, top+height), scaled, image.Point{}, draw.Over)
}

// scaleBilinear resamples src to width x height with bilinear filtering on
// premultiplied color, so transparent edges do not bleed.
func scaleBilinear(src image.Image, width, height int) *image.RGBA64 {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := image.NewRGBA64(image.Rect(0, 0, width, height))

	at := func(x, y int) [4]float64 {
		r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()

		return [4]float64{float64(r), float64(g), float64(bl), float64(a)}
	}

	for y := 0; y < height; y++ {
		fy := min(max((float64(y)+0.5)/float64(height)*float64(sh)-0.5, 0), float64(sh-1))
		y0 := int(fy)
		y1 := min(y0+1, sh-1)
		ty := fy - float64(y0)

		for x := 0; x < width; x++ {
			fx := min(max((float64(x)+0.5)/float64(width)*float64(sw)-0.5, 0), float64(sw-1))
			x0 := int(fx)
			x1 := min(x0+1, sw-1)
			tx := fx - float64(x0)

			p00, p10, p01, p11 := at(x0, y0), at(x1, y0), at(x0, y1), at(x1, y1)

			var px [4]uint16
			for c := range px {
				top := p00[c]*(1-tx) + p10[c]*tx
				bottom := p01[c]*(1-tx) + p11[c]*tx
				px[c] = uint16(min(max(top*(1-ty)+bottom*ty+0.5, 0), 65535))
			}

			// Interpolated premultiplied values can never exceed alpha.
			px[0], px[1], px[2] = min(px[0], px[3]), min(px[1], px[3]), min(px[2], px[3])
			out.SetRGBA64(x, y, color.RGBA64{R: px[0], G: px[1], B: px[2], A: px[3]})
		}
	}

	return out
}
