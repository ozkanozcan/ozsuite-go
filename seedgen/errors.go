package seedgen

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidName means a table, seeder, event or other name cannot be
	// written into a seeder.
	ErrInvalidName = errors.New("seedgen: invalid name")
	// ErrRowWidth means a row does not have one value per column.
	ErrRowWidth = errors.New("seedgen: row has the wrong number of values")
	// ErrUnsupportedValue means a value has a type that cannot be written as
	// Go source.
	ErrUnsupportedValue = errors.New("seedgen: unsupported value")
	// ErrUnknownPlaceholder means a custom stub uses a {{placeholder}} that
	// does not exist.
	ErrUnknownPlaceholder = errors.New("seedgen: unknown stub placeholder")
	// ErrInvalidSource means the generated or edited text is not valid Go.
	ErrInvalidSource = errors.New("seedgen: the source is not valid Go")
	// ErrNoSeederList means a seeders file has no `var All = ...` list.
	ErrNoSeederList = errors.New("seedgen: the file has no All list of seeders")
	// ErrBlobFormat means an unknown binary format name.
	ErrBlobFormat = errors.New("seedgen: unknown blob format")
)

func invalidName(name, reason string) error {
	return fmt.Errorf("%w: %q: %s", ErrInvalidName, name, reason)
}
