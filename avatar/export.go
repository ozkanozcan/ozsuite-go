package avatar

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Format is an export format. WebP of the PHP package is not supported.
type Format string

// The formats.
const (
	// FormatPNG is lossless with alpha, the default.
	FormatPNG Format = "png"
	// FormatJPEG flattens transparent areas onto white.
	FormatJPEG Format = "jpg"
)

// Extension returns the file extension without the dot.
func (f Format) Extension() string {
	if f == FormatJPEG {
		return "jpg"
	}

	return "png"
}

// ParseFormat reads png, jpg or jpeg, ignoring case.
func ParseFormat(value string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "png":
		return FormatPNG, nil
	case "jpg", "jpeg":
		return FormatJPEG, nil
	}

	return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, value)
}

// FormatFromPath returns the format a file name asks for: JPEG for .jpg and
// .jpeg, PNG otherwise.
func FormatFromPath(path string) Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return FormatJPEG
	}

	return FormatPNG
}

// ExportOptions are the encoder options.
type ExportOptions struct {
	// Quality is the JPEG quality, 1 to 100. Zero means 90.
	Quality int
}

// Encode renders the avatar and encodes it.
func (a Avatar) Encode(format Format, opts ExportOptions) ([]byte, error) {
	img, err := a.Render()
	if err != nil {
		return nil, err
	}

	return encodeImage(img, format, opts)
}

func encodeImage(img image.Image, format Format, opts ExportOptions) ([]byte, error) {
	switch format {
	case FormatPNG:
		return encodePNG(img)
	case FormatJPEG:
		q := opts.Quality
		if q == 0 {
			q = 90
		}

		return JPEG(img, q)
	}

	return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, format)
}

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("%w: %v", ErrEncode, err)
		}
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("%w: %v", ErrEncode, err)
	}

	return nil
}

// Save writes the avatar to path: .jpg and .jpeg make a JPEG, anything else a
// PNG. Missing directories are created.
func (a Avatar) Save(path string) (*image.NRGBA, error) {
	return a.Export(path, FormatFromPath(path), ExportOptions{})
}

// SaveQuality is Save with a JPEG quality (the quality argument of the PHP
// save).
func (a Avatar) SaveQuality(path string, quality int) (*image.NRGBA, error) {
	return a.Export(path, FormatFromPath(path), ExportOptions{Quality: quality})
}

// Export renders and writes to path in the given format, whatever the
// extension says.
func (a Avatar) Export(path string, format Format, opts ExportOptions) (*image.NRGBA, error) {
	img, err := a.Render()
	if err != nil {
		return nil, err
	}

	data, err := encodeImage(img, format, opts)
	if err != nil {
		return nil, err
	}

	return img, writeFile(path, data)
}

// ResponsiveSize is one entry of ExportResponsiveSizes.
type ResponsiveSize struct {
	// Name goes into the file name.
	Name  string
	Width int
	// Height defaults to Width.
	Height int
	// FontSize defaults to 37.5% of the width.
	FontSize float64
}

// ExportedFile is a file written by an export.
type ExportedFile struct {
	// Name is the size name or the avatar name.
	Name string
	Path string
}

// ExportResponsiveSizes writes one file per size, named
// <stem>_<size name>.<extension> next to basePath. The avatar itself is not
// changed.
func (a Avatar) ExportResponsiveSizes(basePath string, sizes []ResponsiveSize, format Format) ([]ExportedFile, error) {
	stem := strings.TrimSuffix(filepath.Base(basePath), filepath.Ext(basePath))
	files := make([]ExportedFile, 0, len(sizes))

	for _, s := range sizes {
		height := s.Height
		if height == 0 {
			height = s.Width
		}

		font := s.FontSize
		if font == 0 {
			font = math.Floor(float64(s.Width) * 0.375)
		}

		path := filepath.Join(filepath.Dir(basePath), fmt.Sprintf("%s_%s.%s", stem, s.Name, format.Extension()))

		if _, err := a.WithDimension(s.Width, height).WithFontSize(font).Export(path, format, ExportOptions{}); err != nil {
			return nil, err
		}

		files = append(files, ExportedFile{Name: s.Name, Path: path})
	}

	return files, nil
}

// SanitizeFilename makes a name safe for a file name: unsafe characters
// become _, runs collapse, the ends are trimmed and the result is cut to 100
// characters.
func SanitizeFilename(name string) string {
	var b strings.Builder

	last := rune(0)

	for _, r := range name {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 0x20 || r == 0x7f {
			r = '_'
		}

		if r == '_' && last == '_' {
			continue
		}

		b.WriteRune(r)

		last = r
	}

	runes := []rune(strings.Trim(b.String(), "_"))
	if len(runes) > 100 {
		runes = runes[:100]
	}

	return string(runes)
}

// BulkExport writes an avatar for each name into dir as
// <sanitized name>_<content hash>.<extension>.
func (a Avatar) BulkExport(names []string, dir string, format Format, opts ExportOptions) ([]ExportedFile, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncode, err)
	}

	files := make([]ExportedFile, 0, len(names))

	for _, name := range names {
		av := a.Create(name)
		path := filepath.Join(dir, fmt.Sprintf("%s_%s.%s", SanitizeFilename(name), av.ContentHash(), format.Extension()))

		if _, err := av.Export(path, format, opts); err != nil {
			return nil, err
		}

		files = append(files, ExportedFile{Name: name, Path: path})
	}

	return files, nil
}

// SpriteVariation says how one avatar of a sprite sheet differs from the
// avatar the sheet is made from. Empty fields change nothing.
type SpriteVariation struct {
	Background string
	Foreground string
	Shape      Shape
}

// ExportSpriteSheet writes the avatar's variations side by side into one
// image (exportSpriteSheet). Every cell is as large as the avatar.
func (a Avatar) ExportSpriteSheet(variations []SpriteVariation, path string, format Format, opts ExportOptions) (*image.NRGBA, error) {
	cells := make([]*image.NRGBA, 0, len(variations))

	for _, v := range variations {
		av := a
		if v.Background != "" {
			av = av.WithBackground(v.Background)
		}

		if v.Foreground != "" {
			av = av.WithForeground(v.Foreground)
		}

		if v.Shape != "" {
			av = av.WithShape(v.Shape)
		}

		img, err := av.Render()
		if err != nil {
			return nil, err
		}

		cells = append(cells, img)
	}

	sheet := SpriteSheet(cells)

	data, err := encodeImage(sheet, format, opts)
	if err != nil {
		return nil, err
	}

	return sheet, writeFile(path, data)
}

// SpriteSheet places images side by side, top aligned, on a transparent
// canvas as high as the tallest one.
func SpriteSheet(images []*image.NRGBA) *image.NRGBA {
	width, height := 0, 0

	for _, img := range images {
		width += img.Bounds().Dx()
		height = max(height, img.Bounds().Dy())
	}

	sheet := image.NewNRGBA(image.Rect(0, 0, width, height))
	left := 0

	for _, img := range images {
		b := img.Bounds()
		draw.Draw(sheet, image.Rect(left, 0, left+b.Dx(), b.Dy()), img, b.Min, draw.Src)
		left += b.Dx()
	}

	return sheet
}

// Blur returns a copy blurred with a box filter of the given radius in pixels,
// applied three times (close to a Gaussian). Colors are blurred
// premultiplied, so transparent pixels do not bleed their color.
func Blur(img *image.NRGBA, radius int) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	if radius <= 0 || w == 0 || h == 0 {
		out := image.NewNRGBA(b)
		copy(out.Pix, img.Pix)

		return out
	}

	data := make([]float64, w*h*4)

	for y := range h {
		for x := range w {
			i := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			alpha := float64(img.Pix[i+3]) / 255
			o := (y*w + x) * 4
			data[o] = float64(img.Pix[i]) * alpha
			data[o+1] = float64(img.Pix[i+1]) * alpha
			data[o+2] = float64(img.Pix[i+2]) * alpha
			data[o+3] = alpha
		}
	}

	for range 3 {
		data = boxBlur(data, w, h, radius, true)
		data = boxBlur(data, w, h, radius, false)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := range h {
		for x := range w {
			o := (y*w + x) * 4
			alpha := data[o+3]
			i := out.PixOffset(x, y)

			if alpha > 0 {
				for c := range 3 {
					out.Pix[i+c] = uint8(math.Round(math.Min(math.Max(data[o+c]/alpha, 0), 255)))
				}
			}

			out.Pix[i+3] = uint8(math.Round(math.Min(math.Max(alpha*255, 0), 255)))
		}
	}

	return out
}

// boxBlur is one pass along rows (horizontal) or columns. Pixels outside
// the image count as transparent.
func boxBlur(data []float64, w, h, radius int, horizontal bool) []float64 {
	out := make([]float64, len(data))
	lines, length := h, w

	if !horizontal {
		lines, length = w, h
	}

	window := float64(radius*2 + 1)

	for line := range lines {
		index := func(pos int) int {
			if horizontal {
				return (line*w + pos) * 4
			}

			return (pos*w + line) * 4
		}

		for c := range 4 {
			sum := 0.0

			for pos := 0; pos <= min(radius, length-1); pos++ {
				sum += data[index(pos)+c]
			}

			for pos := range length {
				out[index(pos)+c] = sum / window

				if entering := pos + radius + 1; entering < length {
					sum += data[index(entering)+c]
				}

				if pos >= radius {
					sum -= data[index(pos-radius)+c]
				}
			}
		}
	}

	return out
}
