// Package qrcode is the Laravel Go adapter of the qrcode core module
// (github.com/ozkanozcan/ozsuite-go/qrcode): QR codes with a fluent builder,
// configured from the environment, reachable from any context, usable in
// views and as HTTP responses.
//
// It is the Laravel Go counterpart of the PHP package
// simplesoftwareio/simple-qrcode. The QR matrix is computed by
// github.com/yeqown/go-qrcode/v2, which the core module wraps. This package is
// a community package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{qrcode.New()},
//
// then build codes anywhere with [From]:
//
//	svg, err := qrcode.From(ctx).Size(200).SVG("https://laravel.com/go")
//
// in a view with the qrcode and qrcodeURI functions:
//
//	{{qrcode .URL "size" 160 "color" "#1d4ed8"}}
//	<img src="{{qrcodeURI .URL "margin" 1}}" alt="QR code">
//
// or from a handler with [SVGResponse] and [PNGResponse].
package qrcode

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/qrcode"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Builder is the immutable fluent QR code builder.
	Builder = core.Builder
	// Matrix is the encoded modules of a code.
	Matrix = core.Matrix
	// Color is an RGBA color. Create one with RGB, RGBA or ParseColor.
	Color = core.Color
	// ErrorCorrection is the error correction level.
	ErrorCorrection = core.ErrorCorrection
	// Style is the module shape.
	Style = core.Style
	// Encoding is the text encoding.
	Encoding = core.Encoding
	// Format is the output format.
	Format = core.Format
	// WiFi is a Wi-Fi network payload.
	WiFi = core.WiFi
	// WiFiEncryption is the security type of a Wi-Fi network.
	WiFiEncryption = core.WiFiEncryption
	// VCard is a contact card payload.
	VCard = core.VCard
	// BitcoinRequest holds the optional parts of a Bitcoin payment request.
	BitcoinRequest = core.BitcoinRequest
	// SizeError is returned when a PNG is smaller than one pixel per module.
	SizeError = core.SizeError
)

// Constants of the core module.
const (
	// Low recovers about 7% of the code.
	Low = core.Low
	// Medium recovers about 15%. It is the default.
	Medium = core.Medium
	// Quartile recovers about 25%.
	Quartile = core.Quartile
	// High recovers about 30%. A merged logo selects it.
	High = core.High

	// StyleSquare draws square modules.
	StyleSquare = core.StyleSquare
	// StyleDot draws round modules with square finder patterns.
	StyleDot = core.StyleDot

	// EncodingUTF8 is the default text encoding.
	EncodingUTF8 = core.EncodingUTF8
	// EncodingISO88591 is Latin-1.
	EncodingISO88591 = core.EncodingISO88591
	// EncodingASCII is 7-bit ASCII.
	EncodingASCII = core.EncodingASCII

	// FormatSVG is the default output format.
	FormatSVG = core.FormatSVG
	// FormatPNG is the raster output format.
	FormatPNG = core.FormatPNG

	// WiFiWPA is WPA or WPA2.
	WiFiWPA = core.WiFiWPA
	// WiFiWEP is WEP.
	WiFiWEP = core.WiFiWEP
	// WiFiOpen is an open network.
	WiFiOpen = core.WiFiOpen

	// Black is opaque black.
	Black = core.Black
	// White is opaque white.
	White = core.White
	// Transparent is fully transparent.
	Transparent = core.Transparent
)

// Errors of the core module, for errors.Is.
const (
	// ErrEmptyData means there is nothing to encode.
	ErrEmptyData = core.ErrEmptyData
	// ErrEncode means the data does not fit, or the encoder failed.
	ErrEncode = core.ErrEncode
	// ErrInvalidVersion means the forced version is outside 1 to 40.
	ErrInvalidVersion = core.ErrInvalidVersion
	// ErrInvalidSize means the image size is out of range.
	ErrInvalidSize = core.ErrInvalidSize
	// ErrInvalidMargin means the margin is out of range.
	ErrInvalidMargin = core.ErrInvalidMargin
	// ErrSizeTooSmall means a PNG would get less than one pixel per module.
	ErrSizeTooSmall = core.ErrSizeTooSmall
	// ErrInvalidColor means a color string is not valid hex.
	ErrInvalidColor = core.ErrInvalidColor
	// ErrInvalidOption means an option string is not recognised.
	ErrInvalidOption = core.ErrInvalidOption
	// ErrUnsupportedCharacter means the encoding cannot represent a character.
	ErrUnsupportedCharacter = core.ErrUnsupportedCharacter
	// ErrInvalidLogo means the logo is unreadable, too large or out of range.
	ErrInvalidLogo = core.ErrInvalidLogo
	// ErrInvalidURL means the text is not an absolute http or https URL.
	ErrInvalidURL = core.ErrInvalidURL
)

// NewBuilder returns a builder with the core module's built-in defaults,
// ignoring the application's QRCODE_* settings. Use [From] to start from the
// configured defaults.
func NewBuilder() Builder { return core.New() }

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return core.RGB(r, g, b) }

// RGBA returns a color with alpha.
func RGBA(r, g, b, a uint8) Color { return core.RGBA(r, g, b, a) }

// ParseColor parses #rgb, #rrggbb or #rrggbbaa.
func ParseColor(value string) (Color, error) { return core.ParseColor(value) }

// URL checks that raw is an absolute http or https URL and returns it trimmed.
func URL(raw string) (string, error) { return core.URL(raw) }

// Email returns a mailto: payload.
func Email(to, subject, body string) string { return core.Email(to, subject, body) }

// Phone returns a tel: payload.
func Phone(number string) string { return core.Phone(number) }

// SMS returns an sms: payload.
func SMS(number, message string) string { return core.SMS(number, message) }

// Geo returns a geo: payload.
func Geo(latitude, longitude float64) string { return core.Geo(latitude, longitude) }

// Bitcoin returns a bitcoin: payment request payload.
func Bitcoin(address string, request BitcoinRequest) string { return core.Bitcoin(address, request) }

// Config is the package's settings, read from the environment by Register.
// They are the defaults of every builder that [From] returns.
type Config struct {
	// Size is the image side in pixels (QRCODE_SIZE).
	Size int
	// Margin is the quiet zone in modules (QRCODE_MARGIN).
	Margin int
	// ErrorCorrection is the level (QRCODE_ERROR_CORRECTION: L, M, Q or H).
	ErrorCorrection ErrorCorrection
	// Foreground is the dark module color (QRCODE_FOREGROUND).
	Foreground Color
	// Background is the background color (QRCODE_BACKGROUND), #ffffff00 for
	// transparent.
	Background Color
	// Encoding is the text encoding (QRCODE_ENCODING).
	Encoding Encoding
	// Style is the module shape (QRCODE_STYLE: square or dot).
	Style Style
}

// DefaultConfig returns the settings used when the environment sets nothing:
// 300 pixels, a 4 module margin, level M, black on white, UTF-8, square.
func DefaultConfig() Config {
	return Config{
		Size:            core.DefaultSize,
		Margin:          core.DefaultMargin,
		ErrorCorrection: Medium,
		Foreground:      Black,
		Background:      White,
		Encoding:        EncodingUTF8,
		Style:           StyleSquare,
	}
}

// Builder returns a builder with these settings, or the first error in them.
func (c Config) Builder() (Builder, error) {
	b := core.New().
		Size(c.Size).
		Margin(c.Margin).
		ErrorCorrection(c.ErrorCorrection).
		Foreground(c.Foreground).
		Background(c.Background).
		Encoding(c.Encoding).
		Style(c.Style)

	return b, b.Validate()
}

// Package installs QR code generation in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	builder   atomic.Pointer[Builder]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the default builder is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the QRCODE_* settings, applies the configure functions,
// builds the default builder, registers the package service and adds the
// qrcode and qrcodeURI view functions. It returns an error, which stops the
// application from starting, when a setting is invalid. It is safe to call
// more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	builder, err := cfg.Builder()
	if err != nil {
		return fmt.Errorf("%w (check the QRCODE_* settings in your .env file)", err)
	}

	p.builder.Store(&builder)

	app.Services(p)
	app.ViewFuncs(func(context.Context) template.FuncMap {
		return template.FuncMap{
			"qrcode":    p.viewInline,
			"qrcodeURI": p.viewURI,
		}
	})

	return nil
}

// Builder returns the default builder built by Register, or the core module's
// built-in defaults before that.
func (p *Package) Builder() Builder {
	if b := p.builder.Load(); b != nil {
		return *b
	}

	return core.New()
}

// From returns a builder that starts from the configured defaults, for the
// application that ctx carries. Builders are immutable values, so changing
// the result never affects other callers. Like laravel.ServicesOf it panics
// when the application did not install the package.
func From(ctx context.Context) Builder {
	return laravel.ServicesOf[*Package](ctx).Builder()
}

func configFromEnv(env *config.Env) Config {
	def := DefaultConfig()

	return Config{
		Size:            env.Int("QRCODE_SIZE", def.Size),
		Margin:          env.Int("QRCODE_MARGIN", def.Margin),
		ErrorCorrection: env.Value("QRCODE_ERROR_CORRECTION", def.ErrorCorrection, envParser(core.ParseErrorCorrection, "isn't one of L, M, Q or H")),
		Foreground:      env.Value("QRCODE_FOREGROUND", def.Foreground, envParser(core.ParseColor, "isn't a hex color such as #1d4ed8")),
		Background:      env.Value("QRCODE_BACKGROUND", def.Background, envParser(core.ParseColor, "isn't a hex color such as #ffffff or #ffffff00")),
		Encoding:        env.Value("QRCODE_ENCODING", def.Encoding, envParser(core.ParseEncoding, "isn't UTF-8, ISO-8859-1 or ASCII")),
		Style:           env.Value("QRCODE_STYLE", def.Style, envParser(core.ParseStyle, "isn't square or dot")),
	}
}

// envParser adapts a core parser to config.Env.Value, whose error text must
// finish the sentence `NAME is set to "value", which ...`.
func envParser[T any](parse func(string) (T, error), problem string) func(string) (T, error) {
	return func(value string) (T, error) {
		v, err := parse(value)
		if err != nil {
			var zero T

			return zero, errors.New(problem)
		}

		return v, nil
	}
}
