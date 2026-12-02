package qrcode

import "fmt"

// sentinel is the type of the package's errors that carry no detail. The
// constants are comparable, so errors.Is works on wrapped values.
type sentinel string

// Error implements error.
func (e sentinel) Error() string { return string(e) }

// Errors of the package. Test for them with errors.Is.
const (
	// ErrEmptyData means there is nothing to encode.
	ErrEmptyData sentinel = "qrcode: the data to encode is empty"
	// ErrEncode means the data does not fit the chosen version and error
	// correction level, or the encoder could not build the code.
	ErrEncode sentinel = "qrcode: could not encode the data"
	// ErrInvalidVersion means the forced version is outside 1 to 40.
	ErrInvalidVersion sentinel = "qrcode: invalid version, use 1 to 40"
	// ErrInvalidSize means the image size is outside 1 to MaxSize.
	ErrInvalidSize sentinel = "qrcode: invalid size"
	// ErrInvalidMargin means the margin is outside 0 to MaxMargin.
	ErrInvalidMargin sentinel = "qrcode: invalid margin"
	// ErrSizeTooSmall means a PNG would get less than one pixel per module.
	// The error value is a *SizeError.
	ErrSizeTooSmall sentinel = "qrcode: size is too small for this code"
	// ErrInvalidColor means a color string is not #rgb, #rrggbb or #rrggbbaa.
	ErrInvalidColor sentinel = "qrcode: invalid color"
	// ErrInvalidOption means an option string (error correction level,
	// style, encoding or format) is not recognised.
	ErrInvalidOption sentinel = "qrcode: invalid option"
	// ErrUnsupportedCharacter means the text contains a character the chosen
	// encoding cannot represent.
	ErrUnsupportedCharacter sentinel = "qrcode: character not supported by the chosen encoding"
	// ErrInvalidLogo means the logo is not a readable PNG, JPEG or GIF image,
	// is too large, or its ratio is out of range.
	ErrInvalidLogo sentinel = "qrcode: invalid logo"
	// ErrInvalidURL means the text is not an absolute http or https URL.
	ErrInvalidURL sentinel = "qrcode: invalid URL"
)

// SizeError is returned when a PNG cannot give every module at least one
// pixel. It matches ErrSizeTooSmall with errors.Is.
type SizeError struct {
	// Size is the requested image side in pixels.
	Size int
	// Minimum is the smallest side that fits this code and margin.
	Minimum int
}

// Error implements error.
func (e *SizeError) Error() string {
	return fmt.Sprintf("%s: size %d, need at least %d pixels for this code and margin", string(ErrSizeTooSmall), e.Size, e.Minimum)
}

// Is reports whether target is ErrSizeTooSmall.
func (e *SizeError) Is(target error) bool { return target == ErrSizeTooSmall }

// optionError builds an ErrInvalidOption error that names the option.
func optionError(option, value string) error {
	return fmt.Errorf("%w: unknown %s %q", ErrInvalidOption, option, value)
}
