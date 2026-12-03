package migrationgen

import (
	"errors"
	"fmt"
)

// Sentinel errors, for errors.Is.
var (
	// ErrUnsupportedDriver means the database is not SQLite, MySQL, MariaDB
	// or PostgreSQL.
	ErrUnsupportedDriver = errors.New("unsupported database driver")
	// ErrInvalidPattern means a filename pattern does not end in .go, has no
	// [name], or contains a path separator.
	ErrInvalidPattern = errors.New("invalid filename pattern")
	// ErrInvalidTemplate means the migration template lacks a required
	// placeholder.
	ErrInvalidTemplate = errors.New("invalid migration template")
	// ErrInvalidDate means the date option is not a date the generator
	// understands.
	ErrInvalidDate = errors.New("invalid date")
	// ErrQuery wraps a failed introspection query.
	ErrQuery = errors.New("introspection query failed")
	// ErrMissingColumn means an introspection row lacks a column that the
	// query selects.
	ErrMissingColumn = errors.New("the introspection row lacks a column")
	// ErrFormat means generated code does not parse, which is a bug in the
	// generator or in a custom template.
	ErrFormat = errors.New("generated code is not valid Go")
	// ErrRegistry means the migrations list file cannot be updated.
	ErrRegistry = errors.New("cannot update the migrations list")
)

// MissingColumnError is an introspection row without a column that its query
// selects. It matches ErrMissingColumn.
type MissingColumnError struct {
	// Column is the missing column.
	Column string
}

// Error implements error.
func (e *MissingColumnError) Error() string {
	return fmt.Sprintf("the introspection row has no %q column", e.Column)
}

// Is reports whether target is ErrMissingColumn.
func (e *MissingColumnError) Is(target error) bool { return target == ErrMissingColumn }
