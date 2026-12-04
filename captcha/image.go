package captcha

import (
	"bytes"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font/opentype"
)

// Errors of the image captcha, for errors.Is.
var (
	// ErrUnknownPreset means the preset name is not registered.
	ErrUnknownPreset = errors.New("captcha: unknown preset")
	// ErrNoCharacters means the character set is empty, so no text can be generated.
	ErrNoCharacters = errors.New("captcha: the character set is empty")
	// ErrNoFonts means no usable font is available.
	ErrNoFonts = errors.New("captcha: no usable font")
	// ErrImageSize means the image size is zero or too large.
	ErrImageSize = errors.New("captcha: unsupported image size")
)

//go:embed fonts/ABeeZee-Regular.ttf fonts/Asap-Bold.ttf
var builtinFonts embed.FS

// ImageCaptcha generates mews/captcha style image captchas from named
// presets. It holds the presets, the fonts (two OFL fonts are built in) and
// optional background pictures. It is safe for concurrent use once built.
type ImageCaptcha struct {
	presets     ImagePresets
	fonts       []*opentype.Font
	backgrounds []image.Image
}

// ImageOption configures NewImageCaptcha.
type ImageOption func(*ImageCaptcha) error

// NewImageCaptcha returns a generator with the five builtin presets and the
// builtin fonts.
func NewImageCaptcha(opts ...ImageOption) (*ImageCaptcha, error) {
	c := &ImageCaptcha{presets: DefaultImagePresets()}
	for _, name := range []string{"fonts/ABeeZee-Regular.ttf", "fonts/Asap-Bold.ttf"} {
		data, err := builtinFonts.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoFonts, err)
		}
		c.fonts = append(c.fonts, f)
	}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	return c, nil
}

// WithPreset adds or replaces a preset.
func WithPreset(name string, o ImageOptions) ImageOption {
	return func(c *ImageCaptcha) error {
		c.presets[name] = o

		return nil
	}
}

// WithCharacters uses these characters in every preset, like the global
// characters setting of mews/captcha.
func WithCharacters(characters string) ImageOption {
	return func(c *ImageCaptcha) error {
		for name, o := range c.presets {
			o.Characters = []rune(characters)
			c.presets[name] = o
		}

		return nil
	}
}

// WithAllPresets changes every preset, such as a longer expiry or another format.
func WithAllPresets(change func(*ImageOptions)) ImageOption {
	return func(c *ImageCaptcha) error {
		for name, o := range c.presets {
			change(&o)
			c.presets[name] = o
		}

		return nil
	}
}

// WithFontsDir uses the .ttf and .otf fonts of a directory instead of the
// builtin ones, like fontsDirectory of mews/captcha.
func WithFontsDir(dir string) ImageOption {
	return func(c *ImageCaptcha) error {
		var fonts []*opentype.Font
		paths, err := filesWithExt(dir, ".ttf", ".otf")
		if err != nil {
			return err
		}
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("captcha: %w", err)
			}
			if f, err := opentype.Parse(data); err == nil {
				fonts = append(fonts, f)
			}
		}
		if len(fonts) == 0 {
			return fmt.Errorf("%w: %s holds no .ttf or .otf font", ErrNoFonts, dir)
		}
		c.fonts = fonts

		return nil
	}
}

// WithFont adds a font given as the bytes of a .ttf or .otf file.
func WithFont(data []byte) ImageOption {
	return func(c *ImageCaptcha) error {
		f, err := opentype.Parse(data)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNoFonts, err)
		}
		c.fonts = append(c.fonts, f)

		return nil
	}
}

// WithBackgroundsDir draws on the .png, .jpg and .jpeg pictures of a directory
// instead of the generated background, like bgsDirectory of mews/captcha. They
// are scaled to the image size.
func WithBackgroundsDir(dir string) ImageOption {
	return func(c *ImageCaptcha) error {
		paths, err := filesWithExt(dir, ".png", ".jpg", ".jpeg")
		if err != nil {
			return err
		}
		var pictures []image.Image
		for _, path := range paths {
			f, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("captcha: %w", err)
			}
			img, _, err := image.Decode(f)
			_ = f.Close()
			if err != nil {
				return fmt.Errorf("captcha: cannot decode the background %s: %w", path, err)
			}
			pictures = append(pictures, img)
		}
		c.backgrounds = pictures

		return nil
	}
}

func filesWithExt(dir string, exts ...string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("captcha: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		for _, want := range exts {
			if ext == want {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}

	return out, nil
}

// Presets returns a copy of the presets.
func (c *ImageCaptcha) Presets() ImagePresets {
	out := make(ImagePresets, len(c.presets))
	for k, v := range c.presets {
		out[k] = v
	}

	return out
}

// Preset returns the options of a preset.
func (c *ImageCaptcha) Preset(name string) (ImageOptions, bool) {
	o, ok := c.presets[name]

	return o, ok
}

// Generated is a rendered captcha: the image and the hashed answer to store.
type Generated struct {
	// Image is the encoded image.
	Image []byte
	// Format is the encoding of Image.
	Format ImageFormat
	// Answer is the hashed answer to store.
	Answer Answer
	// ExpiresIn is how long the captcha stays valid.
	ExpiresIn time.Duration

	solution string
}

// Solution returns the plain answer. Keep it server side: showing it defeats
// the captcha. It exists so tests can solve what they generated.
func (g *Generated) Solution() string { return g.solution }

// MIME returns the content type of the image.
func (g *Generated) MIME() string { return g.Format.MIME() }

// DataURI returns the image as a data: URI.
func (g *Generated) DataURI() string { return dataURI(g.Format, g.Image) }

// String omits the image and the solution.
func (g *Generated) String() string {
	return fmt.Sprintf("Generated{%s, %d bytes}", g.Format, len(g.Image))
}

func dataURI(f ImageFormat, data []byte) string {
	return "data:" + f.MIME() + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// Generate renders an image with the options of a preset, using the system's
// random number generator.
func (c *ImageCaptcha) Generate(preset string) (*Generated, error) {
	return c.GenerateWith(rand.New(cryptoSource{}), preset)
}

// GenerateWith is Generate with your own random number generator. A seeded
// generator makes the output reproducible for tests. Do not seed it in production.
func (c *ImageCaptcha) GenerateWith(rng *rand.Rand, preset string) (*Generated, error) {
	o, ok := c.presets[preset]
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrUnknownPreset, preset)
	}

	return c.GenerateOptions(rng, o)
}

// GenerateOptions renders an image with options that are not a registered preset.
func (c *ImageCaptcha) GenerateOptions(rng *rand.Rand, o ImageOptions) (*Generated, error) {
	shown, answer, err := generateText(o, rng)
	if err != nil {
		return nil, err
	}
	img, err := c.render(o, shown, rng)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	switch o.Format {
	case FormatPNG:
		err = png.Encode(&buf, img)
	default:
		q := min(max(o.Quality, 1), 100)
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: q})
	}
	if err != nil {
		return nil, fmt.Errorf("captcha: cannot encode the image: %w", err)
	}
	format := o.Format
	if format != FormatPNG {
		format = FormatJPEG
	}

	return &Generated{Image: buf.Bytes(), Format: format, Answer: NewAnswer(answer, o.Sensitive), ExpiresIn: o.Expire, solution: answer}, nil
}

func generateText(o ImageOptions, rng *rand.Rand) (shown, answer string, err error) {
	if o.Math {
		x, y := 10+rng.IntN(21), 1+rng.IntN(9)

		return fmt.Sprintf("%d + %d = ", x, y), strconv.Itoa(x + y), nil
	}
	if o.FixedAnswer != "" {
		return o.FixedAnswer, o.FixedAnswer, nil
	}
	if len(o.Characters) == 0 || o.Length <= 0 {
		return "", "", ErrNoCharacters
	}
	var b strings.Builder
	for range o.Length {
		ch := o.Characters[rng.IntN(len(o.Characters))]
		if !o.Sensitive {
			ch = []rune(strings.ToLower(string(ch)))[0]
		}
		b.WriteRune(ch)
	}

	return b.String(), b.String(), nil
}
