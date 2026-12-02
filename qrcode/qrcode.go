// Package qrcode generates QR codes with a fluent builder, the Go counterpart
// of the PHP package simplesoftwareio/simple-qrcode.
//
// The QR matrix is computed by github.com/yeqown/go-qrcode/v2. This package
// adds the PHP-package-like API: size, margin, error correction, colors,
// module style, text encoding, SVG and PNG output (written here with the
// standard library), a logo merge for PNG, data URIs and the payload helpers
// for emails, phone numbers, SMS, Wi-Fi, geo locations, Bitcoin and vCards.
//
// A [Builder] is an immutable value: every option method returns a changed
// copy, so a configured builder can be shared and reused safely.
//
//	svg, err := qrcode.New().
//		Size(256).
//		Margin(2).
//		ErrorCorrection(qrcode.High).
//		Foreground(qrcode.RGB(0x1d, 0x4e, 0xd8)).
//		SVG("https://laravel.com/go")
//
// It is a community package, not an official Laravel package. For Laravel Go
// integration see the adapter module github.com/ozkanozcan/ozsuite-go/laravelgo/qrcode.
package qrcode

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"

	qr "github.com/yeqown/go-qrcode/v2"
)

const (
	// DefaultSize is the default image side in pixels.
	DefaultSize = 300
	// DefaultMargin is the default quiet zone in modules, as the QR
	// specification asks for.
	DefaultMargin = 4
	// MaxSize is the largest image side in pixels.
	MaxSize = 8192
	// MaxMargin is the largest quiet zone in modules.
	MaxMargin = 100
	// DefaultLogoRatio is the default share of the code's width a logo covers.
	DefaultLogoRatio = 0.2
	// MaxLogoRatio is the largest share of the code's width a logo may cover.
	// Larger logos make codes unreadable.
	MaxLogoRatio = 0.3
)

// Builder is the fluent QR code builder, the counterpart of the PHP package's
// QrCode facade. Create one with [New]; the zero value is not usable.
//
// Defaults differ from the PHP package on purpose: a 4 module quiet zone (the
// QR specification) instead of 0, error correction level M instead of L, and
// 300 pixels instead of 100.
//
// Option methods never fail on the spot. A bad value (an invalid color string,
// a size out of range) is remembered and returned by the render methods and by
// [Builder.Validate], so a chain reads like the PHP one.
type Builder struct {
	size       int
	margin     int
	ec         ErrorCorrection
	ecSet      bool
	foreground Color
	background Color
	encoding   Encoding
	style      Style
	format     Format
	version    int
	logo       []byte
	logoRatio  float64
	err        error
}

// New returns a builder with the default options: 300 pixels, a 4 module
// margin, error correction M, black on white, UTF-8, square modules, SVG.
func New() Builder {
	return Builder{
		size:       DefaultSize,
		margin:     DefaultMargin,
		ec:         Medium,
		foreground: Black,
		background: White,
		encoding:   EncodingUTF8,
		style:      StyleSquare,
		format:     FormatSVG,
		logoRatio:  DefaultLogoRatio,
	}
}

func (b Builder) fail(err error) Builder {
	if b.err == nil {
		b.err = err
	}

	return b
}

// Size sets the image side in pixels, 1 to [MaxSize] (size() in PHP). SVG
// scales to any size; PNG needs at least one pixel per module including the
// margin.
func (b Builder) Size(pixels int) Builder {
	if pixels < 1 || pixels > MaxSize {
		return b.fail(fmt.Errorf("%w: %d, use 1 to %d", ErrInvalidSize, pixels, MaxSize))
	}

	b.size = pixels

	return b
}

// Margin sets the quiet zone around the code in modules, 0 to [MaxMargin]
// (margin() in PHP).
func (b Builder) Margin(modules int) Builder {
	if modules < 0 || modules > MaxMargin {
		return b.fail(fmt.Errorf("%w: %d, use 0 to %d", ErrInvalidMargin, modules, MaxMargin))
	}

	b.margin = modules

	return b
}

// ErrorCorrection sets the error correction level (errorCorrection() in PHP).
// Without a call, the level is M, or H when a logo is merged.
func (b Builder) ErrorCorrection(level ErrorCorrection) Builder {
	if !level.valid() {
		return b.fail(optionError("error correction level", level.String()))
	}

	b.ec, b.ecSet = level, true

	return b
}

// Foreground sets the color of the dark modules (color() in PHP).
func (b Builder) Foreground(c Color) Builder {
	b.foreground = c

	return b
}

// ForegroundHex sets the foreground from #rgb, #rrggbb or #rrggbbaa. A bad
// string is reported by the render methods.
func (b Builder) ForegroundHex(hex string) Builder {
	c, err := ParseColor(hex)
	if err != nil {
		return b.fail(err)
	}

	return b.Foreground(c)
}

// Background sets the color behind the code (backgroundColor() in PHP).
// [Transparent] leaves it out of an SVG and makes a PNG see-through.
func (b Builder) Background(c Color) Builder {
	b.background = c

	return b
}

// BackgroundHex sets the background from #rgb, #rrggbb or #rrggbbaa. A bad
// string is reported by the render methods.
func (b Builder) BackgroundHex(hex string) Builder {
	c, err := ParseColor(hex)
	if err != nil {
		return b.fail(err)
	}

	return b.Background(c)
}

// Encoding sets how text becomes bytes (encoding() in PHP).
func (b Builder) Encoding(e Encoding) Builder {
	if e < EncodingUTF8 || e > EncodingASCII {
		return b.fail(optionError("encoding", e.String()))
	}

	b.encoding = e

	return b
}

// Style sets the module shape (style() in PHP).
func (b Builder) Style(s Style) Builder {
	if s != StyleSquare && s != StyleDot {
		return b.fail(optionError("style", s.String()))
	}

	b.style = s

	return b
}

// Format sets the output format used by [Builder.Generate], [Builder.Write]
// and [Builder.DataURI] (format() in PHP).
func (b Builder) Format(f Format) Builder {
	if f != FormatSVG && f != FormatPNG {
		return b.fail(optionError("format", f.String()))
	}

	b.format = f

	return b
}

// Version forces a QR version from 1 (21 modules) to 40 (177 modules). By
// default the smallest version that fits is chosen. 0 restores the default.
func (b Builder) Version(version int) Builder {
	if version < 0 || version > 40 {
		return b.fail(fmt.Errorf("%w: %d", ErrInvalidVersion, version))
	}

	b.version = version

	return b
}

// Logo merges an image (PNG, JPEG or GIF) into the center of PNG output
// (merge() and mergeString() in PHP). Error correction rises to H unless you
// set a level yourself. SVG output ignores the logo. The bytes are copied.
func (b Builder) Logo(image []byte) Builder {
	b.logo = bytes.Clone(image)

	return b
}

// LogoRatio sets the share of the code's width the logo covers, above 0 and
// at most [MaxLogoRatio]. The default is [DefaultLogoRatio].
func (b Builder) LogoRatio(ratio float64) Builder {
	if !(ratio > 0 && ratio <= MaxLogoRatio) {
		return b.fail(fmt.Errorf("%w: ratio %v must be above 0 and at most %v", ErrInvalidLogo, ratio, MaxLogoRatio))
	}

	b.logoRatio = ratio

	return b
}

// Validate reports the first problem with the builder's options, or nil. The
// render methods call it, so use it to fail early, for example while reading
// configuration.
func (b Builder) Validate() error {
	switch {
	case b.err != nil:
		return b.err
	case b.size < 1 || b.size > MaxSize:
		return fmt.Errorf("%w: %d, use 1 to %d (create the builder with New)", ErrInvalidSize, b.size, MaxSize)
	case b.margin < 0 || b.margin > MaxMargin:
		return fmt.Errorf("%w: %d, use 0 to %d", ErrInvalidMargin, b.margin, MaxMargin)
	case !b.ec.valid():
		return optionError("error correction level", b.ec.String())
	case b.encoding < EncodingUTF8 || b.encoding > EncodingASCII:
		return optionError("encoding", b.encoding.String())
	case b.style != StyleSquare && b.style != StyleDot:
		return optionError("style", b.style.String())
	case b.format != FormatSVG && b.format != FormatPNG:
		return optionError("format", b.format.String())
	}

	return nil
}

// errorCorrection is the level used for encoding: the chosen one, or H when a
// logo is merged and no level was chosen.
func (b Builder) errorCorrection() ErrorCorrection {
	if len(b.logo) > 0 && !b.ecSet {
		return High
	}

	return b.ec
}

// Matrix encodes data into a module matrix without rendering it.
//
// Errors match ErrEmptyData, ErrEncode (data too long for the version and
// level, or an encoder failure), ErrUnsupportedCharacter and the option
// errors of [Builder.Validate].
func (b Builder) Matrix(data string) (*Matrix, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}

	return b.matrix(data)
}

func (b Builder) matrix(data string) (m *Matrix, err error) {
	if data == "" {
		return nil, ErrEmptyData
	}

	raw, err := b.encoding.encode(data)
	if err != nil {
		return nil, err
	}

	opts := []qr.EncodeOption{b.errorCorrection().option()}
	if b.version > 0 {
		opts = append(opts, qr.WithVersion(b.version))
	}

	// The library picks numeric, alphanumeric or byte mode for plain ASCII.
	// Everything else goes in byte mode as given, which is what the chosen
	// encoding means. (Left to itself it would convert UTF-8 text that looks
	// like Japanese to Shift JIS.)
	if !isASCII(raw) {
		opts = append(opts, qr.WithEncodingMode(qr.EncModeByte))
	}

	// The library reports some failures with a panic. Keep them out of the
	// caller's program.
	defer func() {
		if r := recover(); r != nil {
			m, err = nil, fmt.Errorf("%w: %v", ErrEncode, r)
		}
	}()

	code, err := qr.NewWith(string(raw), opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEncode, err)
	}

	var capture matrixWriter
	if err := code.Save(&capture); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEncode, err)
	}

	return &Matrix{width: len(capture.rows), modules: flatten(capture.rows)}, nil
}

// option maps the level to the encoder library's option.
func (e ErrorCorrection) option() qr.EncodeOption {
	switch e {
	case Low:
		return qr.WithErrorCorrectionLevel(qr.ErrorCorrectionLow)
	case Quartile:
		return qr.WithErrorCorrectionLevel(qr.ErrorCorrectionQuart)
	case High:
		return qr.WithErrorCorrectionLevel(qr.ErrorCorrectionHighest)
	default:
		return qr.WithErrorCorrectionLevel(qr.ErrorCorrectionMedium)
	}
}

// matrixWriter is the encoder library's Writer that keeps the bitmap.
type matrixWriter struct{ rows [][]bool }

// Write keeps the matrix's bitmap.
func (w *matrixWriter) Write(m qr.Matrix) error {
	w.rows = m.Bitmap()

	return nil
}

// Close does nothing.
func (w *matrixWriter) Close() error { return nil }

func flatten(rows [][]bool) []bool {
	out := make([]bool, 0, len(rows)*len(rows))
	for _, row := range rows {
		out = append(out, row...)
	}

	return out
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}

	return true
}

// Matrix is the encoded modules of a QR code, before any rendering.
type Matrix struct {
	width   int
	modules []bool
}

// Width returns the modules per side, 21 for version 1 up to 177 for
// version 40.
func (m *Matrix) Width() int { return m.width }

// Version returns the QR version, 1 to 40.
func (m *Matrix) Version() int { return (m.width - 17) / 4 }

// IsDark reports whether the module at column x, row y is dark. Positions
// outside the matrix are light.
func (m *Matrix) IsDark(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.width && y < m.width && m.modules[y*m.width+x]
}

// isFinder reports whether the module belongs to one of the three corner
// finder patterns.
func (m *Matrix) isFinder(x, y int) bool {
	far := m.width - 7

	return (x < 7 && y < 7) || (x >= far && y < 7) || (x < 7 && y >= far)
}

// SVG renders an SVG document with an XML prolog (generate() with the svg
// format in PHP).
func (b Builder) SVG(data string) (string, error) {
	return b.svg(data, true)
}

// SVGInline renders the <svg> element without the XML prolog, to inline in
// HTML.
func (b Builder) SVGInline(data string) (string, error) {
	return b.svg(data, false)
}

func (b Builder) svg(data string, prolog bool) (string, error) {
	m, err := b.Matrix(data)
	if err != nil {
		return "", err
	}

	return renderSVG(m, b, prolog), nil
}

// PNG renders a PNG image (format('png') in PHP).
//
// The image is exactly Size pixels square. Modules are drawn at the largest
// whole-pixel scale that fits, and leftover pixels widen the quiet zone. A
// size below one pixel per module is a *SizeError.
func (b Builder) PNG(data string) ([]byte, error) {
	m, err := b.Matrix(data)
	if err != nil {
		return nil, err
	}

	return renderPNG(m, b)
}

// Generate renders the format chosen with [Builder.Format], SVG by default.
// It is the counterpart of the PHP generate() call.
func (b Builder) Generate(data string) ([]byte, error) {
	if b.format == FormatPNG {
		return b.PNG(data)
	}

	svg, err := b.SVG(data)
	if err != nil {
		return nil, err
	}

	return []byte(svg), nil
}

// Write renders the chosen format to w.
func (b Builder) Write(w io.Writer, data string) error {
	out, err := b.Generate(data)
	if err != nil {
		return err
	}

	_, err = w.Write(out)

	return err
}

// ContentType returns the media type of [Builder.Generate]'s output.
func (b Builder) ContentType() string { return b.format.ContentType() }

// DataURI renders the chosen format as a data:image/...;base64 URI, ready for
// an <img src>.
func (b Builder) DataURI(data string) (string, error) {
	out, err := b.Generate(data)
	if err != nil {
		return "", err
	}

	return "data:" + b.format.ContentType() + ";base64," + base64.StdEncoding.EncodeToString(out), nil
}

// SVGDataURI renders an SVG as a data:image/svg+xml;base64 URI.
func (b Builder) SVGDataURI(data string) (string, error) {
	return b.Format(FormatSVG).DataURI(data)
}

// PNGDataURI renders a PNG as a data:image/png;base64 URI.
func (b Builder) PNGDataURI(data string) (string, error) {
	return b.Format(FormatPNG).DataURI(data)
}
