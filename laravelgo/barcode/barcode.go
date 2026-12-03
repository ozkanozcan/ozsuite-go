// Package barcode is the Laravel Go adapter of the barcode core module
// (github.com/ozkanozcan/ozsuite-go/barcode): 1D and 2D barcodes as SVG, PNG
// and HTML, with defaults read from the environment, an application service,
// template functions, response helpers and a validation rule.
//
// It is the Go counterpart of the PHP package milon/barcode. It is a
// community package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{barcode.New()},
//
// then reach the generator from any context with [From], return an image from
// a handler with [SVGResponse] or [PNGResponse], or call the template
// functions barcode, barcodeURI, barcodePNG, barcodeBase64 and barcodeHTML in a view.
package barcode

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/barcode"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Generator builds barcodes of one type. It is immutable: option methods
	// return a modified copy.
	Generator = core.Generator
	// Type is a barcode type, named like milon/barcode (C128, EAN13, ...).
	Type = core.Type
	// ECLevel is the error correction level of a QR code.
	ECLevel = core.ECLevel
	// Color is an RGBA color.
	Color = core.Color
	// Encoded is a validated and encoded barcode (the module matrix).
	Encoded = core.Encoded
	// DataError is returned when data cannot be encoded in the chosen type.
	DataError = core.DataError
)

// Barcode types.
const (
	// Code128 is Code 128 with automatic character sets (C128).
	Code128 = core.Code128
	// Code128A is Code 128 set A (C128A).
	Code128A = core.Code128A
	// Code128B is Code 128 set B (C128B).
	Code128B = core.Code128B
	// Code128C is Code 128 set C (C128C).
	Code128C = core.Code128C
	// Code39 is Code 39 (C39).
	Code39 = core.Code39
	// Code39Checksum is Code 39 with a check character (C39+).
	Code39Checksum = core.Code39Checksum
	// Code39Ext is Code 39 Extended (C39E).
	Code39Ext = core.Code39Ext
	// Code39ExtChecksum is Code 39 Extended with a check character (C39E+).
	Code39ExtChecksum = core.Code39ExtChecksum
	// Code93 is Code 93 (C93).
	Code93 = core.Code93
	// Code93Ext is Code 93 Extended (C93E).
	Code93Ext = core.Code93Ext
	// EAN13 is EAN-13.
	EAN13 = core.EAN13
	// EAN8 is EAN-8.
	EAN8 = core.EAN8
	// UPCA is UPC-A.
	UPCA = core.UPCA
	// ITF is Interleaved 2 of 5 (I25).
	ITF = core.ITF
	// ITFChecksum is Interleaved 2 of 5 with a check digit (I25+).
	ITFChecksum = core.ITFChecksum
	// Standard2of5 is Standard 2 of 5 (S25).
	Standard2of5 = core.Standard2of5
	// Standard2of5Checksum is Standard 2 of 5 with a check digit (S25+).
	Standard2of5Checksum = core.Standard2of5Checksum
	// Codabar is Codabar (CODABAR).
	Codabar = core.Codabar
	// EAN2 is the two digit EAN/UPC supplement (EAN2).
	EAN2 = core.EAN2
	// EAN5 is the five digit EAN/UPC supplement (EAN5).
	EAN5 = core.EAN5
	// UPCE is UPC-E (UPCE).
	UPCE = core.UPCE
	// MSI is MSI Plessey (MSI).
	MSI = core.MSI
	// MSIChecksum is MSI Plessey with a modulo 11 check digit (MSI+).
	MSIChecksum = core.MSIChecksum
	// Code11 is Code 11 (CODE11).
	Code11 = core.Code11
	// Pharmacode is the one-track Pharmacode (PHARMA).
	Pharmacode = core.Pharmacode
	// Pharmacode2Track is the two-track Pharmacode (PHARMA2T).
	Pharmacode2Track = core.Pharmacode2Track
	// GS1128 is GS1-128, Code 128 with GS1 Application Identifiers (GS1-128).
	GS1128 = core.GS1128
	// Postnet is the USPS POSTNET code (POSTNET).
	Postnet = core.Postnet
	// Planet is the USPS PLANET code (PLANET).
	Planet = core.Planet
	// RMS4CC is the Royal Mail 4-State Customer Code (RMS4CC).
	RMS4CC = core.RMS4CC
	// KIX is the Dutch KIX code (KIX).
	KIX = core.KIX
	// IMB is the USPS Intelligent Mail barcode (IMB).
	IMB = core.IMB
	// QR is a QR Code (QRCODE).
	QR = core.QR
	// DataMatrix is a Data Matrix code (DATAMATRIX).
	DataMatrix = core.DataMatrix
	// PDF417 is a PDF417 code.
	PDF417 = core.PDF417
	// Aztec is an Aztec code (AZTEC).
	Aztec = core.Aztec
)

// QR error correction levels.
const (
	// LevelL recovers about 7 percent of the code.
	LevelL = core.LevelL
	// LevelM recovers about 15 percent of the code, the default.
	LevelM = core.LevelM
	// LevelQ recovers about 25 percent of the code.
	LevelQ = core.LevelQ
	// LevelH recovers about 30 percent of the code.
	LevelH = core.LevelH
)

// Sentinel errors of the core module, for errors.Is.
const (
	// ErrInvalidData is matched by every error about data a type cannot encode.
	ErrInvalidData = core.ErrInvalidData
	// ErrInvalidCharacter is also matched for a character the type cannot encode.
	ErrInvalidCharacter = core.ErrInvalidCharacter
	// ErrInvalidLength is also matched for a length the type does not allow.
	ErrInvalidLength = core.ErrInvalidLength
	// ErrChecksum is also matched for a wrong check digit.
	ErrChecksum = core.ErrChecksum
	// ErrUnsupportedType means the barcode type is unknown or not implemented.
	ErrUnsupportedType = core.ErrUnsupportedType
	// ErrInvalidColor means a color is not #rgb, #rrggbb or #rrggbbaa.
	ErrInvalidColor = core.ErrInvalidColor
	// ErrInvalidOption means an option value is not accepted.
	ErrInvalidOption = core.ErrInvalidOption
	// ErrImageTooLarge means the requested image would be unreasonably large.
	ErrImageTooLarge = core.ErrImageTooLarge
)

// Helpers that re-export the core functions building values. The package's
// own constructor [New] is the one for [Package].

// NewGenerator returns a generator for one barcode type with default options.
func NewGenerator(t Type) Generator { return core.New(t) }

// ParseType reads a type name such as "C128", "ean-13" or "qr".
func ParseType(s string) (Type, error) { return core.ParseType(s) }

// ParseColor parses #rgb, #rrggbb or #rrggbbaa.
func ParseColor(s string) (Color, error) { return core.ParseColor(s) }

// ParseECLevel reads L, M, Q or H.
func ParseECLevel(s string) (ECLevel, error) { return core.ParseECLevel(s) }

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return core.RGB(r, g, b) }

// Types returns every supported barcode type.
func Types() []Type { return core.Types() }

// Validate reports whether data can be encoded as barcode type t.
func Validate(t Type, data string) error { return core.Validate(t, data) }

// sentinel is the type of this package's own sentinel errors.
type sentinel string

// Error implements error.
func (e sentinel) Error() string { return string(e) }

// Permanent reports true: the same input cannot succeed on a retry.
func (e sentinel) Permanent() bool { return true }

// ErrInvalidConfig is wrapped by every error that Register returns for a bad
// setting.
const ErrInvalidConfig sentinel = "barcode: invalid configuration"

// Config is the package's defaults, read from the environment by Register.
// Every barcode made through [Service] starts from them.
type Config struct {
	// Type is the default barcode type (BARCODE_TYPE).
	Type Type
	// ModuleWidth is the width of the narrowest bar, or the module size of a
	// 2D code, in pixels (BARCODE_WIDTH). Zero means automatic: 2 for 1D, 4
	// for 2D.
	ModuleWidth int
	// Height is the bar height of 1D codes in pixels (BARCODE_HEIGHT).
	Height int
	// QuietZone is the empty space around the code in modules (BARCODE_MARGIN).
	// A negative value means automatic: 10 for 1D, 4 for 2D.
	QuietZone int
	// Foreground is the bar color (BARCODE_FOREGROUND).
	Foreground Color
	// Background is the background color (BARCODE_BACKGROUND).
	Background Color
	// ShowText prints the code below the bars in SVG output (BARCODE_SHOW_TEXT).
	ShowText bool
	// ErrorCorrection is the QR error correction level (BARCODE_EC_LEVEL).
	ErrorCorrection ECLevel
}

// Generator returns a generator with these defaults applied.
func (c Config) Generator() Generator {
	return core.New(c.Type).
		ModuleWidth(c.ModuleWidth).
		Height(c.Height).
		QuietZone(c.QuietZone).
		Foreground(c.Foreground).
		Background(c.Background).
		ShowText(c.ShowText).
		ErrorCorrection(c.ErrorCorrection)
}

func (c Config) validate() error {
	var errs []error
	if !c.Type.Valid() {
		errs = append(errs, fmt.Errorf("type %q: %w", string(c.Type), ErrUnsupportedType))
	}
	if _, err := core.ParseECLevel(string(c.ErrorCorrection)); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// Service is the value Register adds to the application's services. Reach it
// with [From].
type Service struct {
	defaults Generator
}

// Generator returns a generator with the configured defaults and the default
// type.
func (s *Service) Generator() Generator { return s.defaults }

// For returns a generator with the configured defaults and the given type.
func (s *Service) For(t Type) Generator { return s.defaults.Type(t) }

// Package installs barcodes in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	service   atomic.Pointer[Service]
}

// New returns the package. Each configure function changes the defaults that
// Register read from the environment, before the service is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the BARCODE_* settings, applies the configure functions,
// builds the service and registers it together with the template functions
// barcode, barcodeURI, barcodePNG, barcodeBase64 and barcodeHTML. It returns an error that
// wraps [ErrInvalidConfig], which stops the application from starting, when a
// setting is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := configFromEnv(app.Env())
	if err != nil {
		return err
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}

	svc := &Service{defaults: cfg.Generator()}
	p.service.Store(svc)

	app.Services(p)
	app.ViewFuncs(func(context.Context) template.FuncMap { return funcs(svc.defaults) })

	return nil
}

// Service returns the service built by Register, or nil before that.
func (p *Package) Service() *Service { return p.service.Load() }

// From returns the service of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Package](ctx).Service()
}

// configFromEnv reads every BARCODE_* variable. An unset or empty variable
// keeps its default; a malformed one is reported, all of them together.
func configFromEnv(env *config.Env) (Config, error) {
	cfg := Config{
		Type:            core.Code128,
		Height:          60,
		QuietZone:       -1,
		Foreground:      core.Black(),
		Background:      core.White(),
		ShowText:        true,
		ErrorCorrection: core.LevelM,
	}

	var errs []error
	fail := func(name string, err error) {
		errs = append(errs, fmt.Errorf("%s: %w", name, err))
	}

	if v := env.String("BARCODE_TYPE", ""); v != "" {
		if t, err := core.ParseType(v); err != nil {
			fail("BARCODE_TYPE", err)
		} else {
			cfg.Type = t
		}
	}
	for _, in := range []struct {
		name   string
		target *int
	}{
		{"BARCODE_WIDTH", &cfg.ModuleWidth},
		{"BARCODE_HEIGHT", &cfg.Height},
		{"BARCODE_MARGIN", &cfg.QuietZone},
	} {
		if v := env.String(in.name, ""); v != "" {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err != nil {
				fail(in.name, fmt.Errorf("%q is not a whole number", v))
			} else {
				*in.target = n
			}
		}
	}
	for _, in := range []struct {
		name   string
		target *Color
	}{
		{"BARCODE_FOREGROUND", &cfg.Foreground},
		{"BARCODE_BACKGROUND", &cfg.Background},
	} {
		if v := env.String(in.name, ""); v != "" {
			if c, err := core.ParseColor(v); err != nil {
				fail(in.name, err)
			} else {
				*in.target = c
			}
		}
	}
	if v := env.String("BARCODE_SHOW_TEXT", ""); v != "" {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err != nil {
			fail("BARCODE_SHOW_TEXT", fmt.Errorf("%q is not true or false", v))
		} else {
			cfg.ShowText = b
		}
	}
	if v := env.String("BARCODE_EC_LEVEL", ""); v != "" {
		if l, err := core.ParseECLevel(v); err != nil {
			fail("BARCODE_EC_LEVEL", err)
		} else {
			cfg.ErrorCorrection = l
		}
	}

	if len(errs) > 0 {
		return cfg, fmt.Errorf("%w: %w", ErrInvalidConfig, errors.Join(errs...))
	}

	return cfg, nil
}
