package barcode

import (
	"fmt"
)

// sentinel is the type of the package's sentinel errors. They are comparable
// constants and never succeed on retry, so Permanent reports true (Laravel Go
// queues read it to stop retrying).
type sentinel string

// Error implements error.
func (e sentinel) Error() string { return string(e) }

// Permanent reports true: the same input cannot succeed on a retry.
func (e sentinel) Permanent() bool { return true }

// Sentinel errors. Test for them with errors.Is.
const (
	// ErrInvalidData is matched by every [DataError]: the data cannot be
	// encoded in the chosen barcode type.
	ErrInvalidData sentinel = "barcode: invalid data"
	// ErrInvalidCharacter is also matched when the data contains a character
	// the type cannot encode.
	ErrInvalidCharacter sentinel = "barcode: invalid character"
	// ErrInvalidLength is also matched when the data has a length the type
	// does not allow (empty, odd where even is required, too short, too long).
	ErrInvalidLength sentinel = "barcode: invalid length"
	// ErrChecksum is also matched when a check digit in the data does not
	// match the one computed from the other digits.
	ErrChecksum sentinel = "barcode: check digit mismatch"
	// ErrUnsupportedType means the barcode type is not known.
	ErrUnsupportedType sentinel = "barcode: unsupported barcode type"
	// ErrInvalidColor means a color string is not #rgb, #rrggbb or #rrggbbaa.
	ErrInvalidColor sentinel = "barcode: invalid color"
	// ErrInvalidOption means an option value is not accepted, such as an
	// unknown error correction level.
	ErrInvalidOption sentinel = "barcode: invalid option"
	// ErrImageTooLarge means the requested image would be unreasonably large,
	// see [MaxPixels].
	ErrImageTooLarge sentinel = "barcode: the image is too large"
)

// DataError is returned when data cannot be encoded. It matches
// [ErrInvalidData] with errors.Is, and also [ErrInvalidCharacter],
// [ErrInvalidLength] or [ErrChecksum] when one of them applies. When the
// underlying library rejected the data, its error is wrapped too.
type DataError struct {
	// Type is the barcode type that rejected the data.
	Type Type
	// Position is the zero-based character position of the offending
	// character, or -1 when the error is not about one character.
	Position int
	// Reason describes the problem.
	Reason string
	// Err is the error of the underlying library, or nil when this package
	// found the problem itself.
	Err error

	kind error
}

// Error implements error.
func (e *DataError) Error() string {
	return fmt.Sprintf("barcode: %s: %s", e.Type, e.Reason)
}

// Unwrap returns ErrInvalidData, the more specific sentinel when there is one
// and the library error when there is one.
func (e *DataError) Unwrap() []error {
	errs := []error{ErrInvalidData}
	if e.kind != nil {
		errs = append(errs, e.kind)
	}
	if e.Err != nil {
		errs = append(errs, e.Err)
	}

	return errs
}

// Permanent reports true: the same data cannot succeed on a retry.
func (e *DataError) Permanent() bool { return true }

func charError(t Type, r rune, position int) *DataError {
	return &DataError{
		Type:     t,
		Position: position,
		Reason:   fmt.Sprintf("cannot encode the character %q at position %d", r, position),
		kind:     ErrInvalidCharacter,
	}
}

func lengthError(t Type, reason string) *DataError {
	return &DataError{Type: t, Position: -1, Reason: reason, kind: ErrInvalidLength}
}

func checksumError(t Type, expected, actual byte) *DataError {
	return &DataError{
		Type:     t,
		Position: -1,
		Reason:   fmt.Sprintf("check digit is %d, expected %d", actual, expected),
		kind:     ErrChecksum,
	}
}

func dataError(t Type, reason string) *DataError {
	return &DataError{Type: t, Position: -1, Reason: reason}
}

func libraryError(t Type, err error) *DataError {
	return &DataError{Type: t, Position: -1, Reason: err.Error(), Err: err}
}
