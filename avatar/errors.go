package avatar

import "errors"

// Errors of the package, for errors.Is. Errors returned by the package wrap
// one of these with detail.
var (
	// ErrInvalidColor means a color string could not be read as #rgb,
	// #rrggbb, #rrggbbaa, rgb(), rgba() or a basic color name.
	ErrInvalidColor = errors.New("avatar: invalid color")
	// ErrInvalidDimension means the width or height is zero or above MaxSide.
	ErrInvalidDimension = errors.New("avatar: invalid dimension")
	// ErrUnsupportedShape means the shape is not circle or square.
	ErrUnsupportedShape = errors.New("avatar: unsupported shape")
	// ErrUnsupportedFormat means the export format is not png, jpg or jpeg.
	ErrUnsupportedFormat = errors.New("avatar: unsupported format")
	// ErrFont means a font could not be read or parsed.
	ErrFont = errors.New("avatar: font")
	// ErrEncode means encoding or writing an image failed.
	ErrEncode = errors.New("avatar: encode")
)
