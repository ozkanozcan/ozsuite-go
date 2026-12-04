package captcha

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const maxSide = 2000

func (c *ImageCaptcha) render(o ImageOptions, text string, rng *rand.Rand) (*image.RGBA, error) {
	w, h := o.Width, o.Height
	if w <= 0 || h <= 0 || w > maxSide || h > maxSide {
		return nil, fmt.Errorf("%w %dx%d", ErrImageSize, w, h)
	}
	if len(c.fonts) == 0 {
		return nil, ErrNoFonts
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = o.BackgroundColor.R, o.BackgroundColor.G, o.BackgroundColor.B, 255
	}
	if o.BackgroundImage {
		if len(c.backgrounds) == 0 {
			paintTexture(img, rng)
		} else {
			scaleInto(img, c.backgrounds[rng.IntN(len(c.backgrounds))])
		}
	}
	if o.Contrast != 0 {
		applyContrast(img, float64(min(max(o.Contrast, -100), 100)))
	}
	if err := c.drawText(img, o, text, rng); err != nil {
		return nil, err
	}
	drawLines(img, o, rng)

	if o.Sharpen > 0 {
		sharpen(img, float64(o.Sharpen)/10)
	}
	if o.Invert {
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 255-img.Pix[i], 255-img.Pix[i+1], 255-img.Pix[i+2]
		}
	}
	if o.Blur > 0 {
		blur(img, float64(o.Blur)*0.5)
	}

	return img, nil
}

func blend(img *image.RGBA, x, y int, col color.RGBA, alpha float64) {
	if alpha <= 0 || !image.Pt(x, y).In(img.Rect) {
		return
	}
	alpha = math.Min(alpha, 1)
	i := img.PixOffset(x, y)
	for k, c := range [3]uint8{col.R, col.G, col.B} {
		base := float64(img.Pix[i+k])
		img.Pix[i+k] = clamp8(base + (float64(c)-base)*alpha)
	}
}

func clamp8(v float64) uint8 {
	return uint8(math.Round(math.Min(math.Max(v, 0), 255)))
}

// paintTexture draws soft translucent blobs and fine noise over the background colour.
func paintTexture(img *image.RGBA, rng *rand.Rand) {
	w, h := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	for range 10 + rng.IntN(7) {
		cx, cy := rng.Float64()*w, rng.Float64()*h
		rx := math.Max(w*(0.08+rng.Float64()*0.22), 4)
		ry := math.Max(h*(0.25+rng.Float64()*0.65), 4)
		col := color.RGBA{uint8(150 + rng.IntN(106)), uint8(150 + rng.IntN(106)), uint8(150 + rng.IntN(106)), 255}
		strength := 0.25 + rng.Float64()*0.3
		for y := max(int(cy-ry), 0); y < min(int(math.Ceil(cy+ry)), img.Rect.Dy()); y++ {
			for x := max(int(cx-rx), 0); x < min(int(math.Ceil(cx+rx)), img.Rect.Dx()); x++ {
				dx, dy := (float64(x)+0.5-cx)/rx, (float64(y)+0.5-cy)/ry
				if d := dx*dx + dy*dy; d < 1 {
					blend(img, x, y, col, strength*(1-d))
				}
			}
		}
	}
	for i := 0; i < len(img.Pix); i += 4 {
		n := rng.IntN(21) - 10
		for k := range 3 {
			img.Pix[i+k] = uint8(min(max(int(img.Pix[i+k])+n, 0), 255))
		}
	}
}

// scaleInto draws src scaled to the size of dst with bilinear sampling.
func scaleInto(dst *image.RGBA, src image.Image) {
	sb := src.Bounds()
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	for y := range h {
		for x := range w {
			sx := (float64(x)+0.5)*float64(sb.Dx())/float64(w) - 0.5
			sy := (float64(y)+0.5)*float64(sb.Dy())/float64(h) - 0.5
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)
			at := func(px, py int) [3]float64 {
				px, py = min(max(px, 0), sb.Dx()-1), min(max(py, 0), sb.Dy()-1)
				r, g, b, _ := src.At(sb.Min.X+px, sb.Min.Y+py).RGBA()

				return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
			}
			p00, p10, p01, p11 := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
			i := dst.PixOffset(x, y)
			for k := range 3 {
				v := p00[k]*(1-fx)*(1-fy) + p10[k]*fx*(1-fy) + p01[k]*(1-fx)*fy + p11[k]*fx*fy
				dst.Pix[i+k] = clamp8(v)
			}
			dst.Pix[i+3] = 255
		}
	}
}

func applyContrast(img *image.RGBA, amount float64) {
	factor := (259 * (amount*2.55 + 255)) / (255 * (259 - amount*2.55))
	for i := 0; i < len(img.Pix); i += 4 {
		for k := range 3 {
			img.Pix[i+k] = clamp8(factor*(float64(img.Pix[i+k])-128) + 128)
		}
	}
}

// boxBlur returns a copy blurred with a (2r+1) square box, three times, which approximates a Gaussian.
func boxBlurred(img *image.RGBA, r int) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	cur := make([]float64, len(img.Pix))
	for i, v := range img.Pix {
		cur[i] = float64(v)
	}
	tmp := make([]float64, len(cur))
	for range 3 {
		for y := range h { // horizontal
			for x := range w {
				for k := range 3 {
					var sum float64
					for d := -r; d <= r; d++ {
						sum += cur[(y*w+min(max(x+d, 0), w-1))*4+k]
					}
					tmp[(y*w+x)*4+k] = sum / float64(2*r+1)
				}
			}
		}
		for y := range h { // vertical
			for x := range w {
				for k := range 3 {
					var sum float64
					for d := -r; d <= r; d++ {
						sum += tmp[(min(max(y+d, 0), h-1)*w+x)*4+k]
					}
					cur[(y*w+x)*4+k] = sum / float64(2*r+1)
				}
			}
		}
	}
	out := image.NewRGBA(img.Rect)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = clamp8(cur[i]), clamp8(cur[i+1]), clamp8(cur[i+2]), 255
	}

	return out
}

func blur(img *image.RGBA, sigma float64) {
	r := max(int(math.Round(sigma)), 1)
	copy(img.Pix, boxBlurred(img, r).Pix)
}

func sharpen(img *image.RGBA, amount float64) {
	amount = math.Min(math.Max(amount, 0), 3)
	soft := boxBlurred(img, 1)
	for i := 0; i < len(img.Pix); i += 4 {
		for k := range 3 {
			base := float64(img.Pix[i+k])
			img.Pix[i+k] = clamp8(base + (base-float64(soft.Pix[i+k]))*amount)
		}
	}
}

func (c *ImageCaptcha) drawText(img *image.RGBA, o ImageOptions, text string, rng *rand.Rand) error {
	chars := []rune(text)
	if len(chars) == 0 {
		return nil
	}
	w, h := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	pad := float64(o.TextLeftPadding)
	cell := math.Max((w-pad)/float64(len(chars)), 1)
	limit := float64(max(o.Angle, -o.Angle))

	for i, ch := range chars {
		if ch == ' ' {
			continue
		}
		f := c.fonts[rng.IntN(len(c.fonts))]
		size := math.Max(math.Min(h*(0.55+rng.Float64()*0.25), cell*1.5), 8)
		angle := 0.0
		if limit > 0 {
			angle = (rng.Float64()*2 - 1) * limit
		}
		cx := pad + cell*(float64(i)+0.5)
		cy := h/2 + (rng.Float64()*2-1)*h*0.05
		if o.MarginTop > 0 {
			cy = float64(o.MarginTop) + size*0.4
		}
		col := pickColor(o, rng)

		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNoFonts, err)
		}
		drawGlyph(img, face, ch, col, angle, cx, cy)
		_ = face.Close()
	}

	return nil
}

func pickColor(o ImageOptions, rng *rand.Rand) color.RGBA {
	if len(o.FontColors) == 0 {
		return color.RGBA{uint8(rng.IntN(151)), uint8(rng.IntN(151)), uint8(rng.IntN(151)), 255}
	}

	return o.FontColors[rng.IntN(len(o.FontColors))]
}

func drawGlyph(img *image.RGBA, face font.Face, ch rune, col color.RGBA, angleDeg, cx, cy float64) {
	dr, mask, maskp, _, ok := face.Glyph(fixed.Point26_6{}, ch)
	if !ok || dr.Empty() {
		return
	}
	gw, gh := dr.Dx()+2, dr.Dy()+2
	cov := make([]float64, gw*gh)
	for y := range dr.Dy() {
		for x := range dr.Dx() {
			_, _, _, a := mask.At(maskp.X+x, maskp.Y+y).RGBA()
			cov[(y+1)*gw+x+1] = float64(a) / 65535
		}
	}
	sample := func(x, y float64) float64 {
		x0, y0 := math.Floor(x), math.Floor(y)
		fx, fy := x-x0, y-y0
		at := func(px, py float64) float64 {
			if px < 0 || py < 0 || px >= float64(gw) || py >= float64(gh) {
				return 0
			}

			return cov[int(py)*gw+int(px)]
		}

		return at(x0, y0)*(1-fx)*(1-fy) + at(x0+1, y0)*fx*(1-fy) + at(x0, y0+1)*(1-fx)*fy + at(x0+1, y0+1)*fx*fy
	}

	sin, cos := math.Sincos(angleDeg * math.Pi / 180)
	hx, hy := float64(gw)/2, float64(gh)/2
	radius := math.Hypot(hx, hy) + 1
	for y := max(int(math.Floor(cy-radius)), 0); y < min(int(math.Ceil(cy+radius)), img.Rect.Dy()); y++ {
		for x := max(int(math.Floor(cx-radius)), 0); x < min(int(math.Ceil(cx+radius)), img.Rect.Dx()); x++ {
			rx, ry := float64(x)+0.5-cx, float64(y)+0.5-cy
			v := sample(rx*cos+ry*sin+hx-0.5, -rx*sin+ry*cos+hy-0.5)
			if v > 0 {
				blend(img, x, y, col, v)
			}
		}
	}
}

func drawLines(img *image.RGBA, o ImageOptions, rng *rand.Rand) {
	if o.Lines <= 0 {
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	// mews/captcha draws lines + 1 lines.
	for i := 0; i <= min(o.Lines, 100); i++ {
		sx, sy := float64(rng.IntN(w+1)+i*rng.IntN(h+1)), float64(rng.IntN(h+1))
		ex, ey := float64(rng.IntN(w+1)), float64(rng.IntN(h+1))
		drawLine(img, sx, sy, ex, ey, float64(max(o.LineWidth, 1)), o.LineColor)
	}
}

func drawLine(img *image.RGBA, sx, sy, ex, ey, thickness float64, col color.RGBA) {
	half := thickness / 2
	dx, dy := ex-sx, ey-sy
	l2 := dx*dx + dy*dy
	for y := max(int(math.Floor(math.Min(sy, ey)-half-1)), 0); y < min(int(math.Ceil(math.Max(sy, ey)+half+1)), img.Rect.Dy()); y++ {
		for x := max(int(math.Floor(math.Min(sx, ex)-half-1)), 0); x < min(int(math.Ceil(math.Max(sx, ex)+half+1)), img.Rect.Dx()); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			t := 0.0
			if l2 > 0 {
				t = math.Min(math.Max(((px-sx)*dx+(py-sy)*dy)/l2, 0), 1)
			}
			d := math.Hypot(px-(sx+t*dx), py-(sy+t*dy))
			blend(img, x, y, col, half+0.5-d)
		}
	}
}
