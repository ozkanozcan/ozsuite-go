package uuid

import "errors"

var (
	// ErrInvalidUuid means a string is not a UUID.
	ErrInvalidUuid = errors.New("uuid: invalid UUID")
	// ErrInvalidLength means binary input is not exactly 16 bytes.
	ErrInvalidLength = errors.New("uuid: a binary UUID must be exactly 16 bytes")
	// ErrInvalidGuid means a string is not a SQL Server GUID.
	ErrInvalidGuid = errors.New("uuid: invalid SQL Server GUID")
	// ErrNameRequired means a version 3 or 5 UUID was asked for without a name.
	ErrNameRequired = errors.New("uuid: a name is required for version 3 and 5 UUIDs")
	// ErrNamespaceRequired means a version 3 or 5 UUID was asked for without a
	// valid namespace UUID.
	ErrNamespaceRequired = errors.New("uuid: a valid namespace UUID is required for version 3 and 5 UUIDs")
	// ErrUnsupportedVersion means version 2 was requested, which is not
	// supported.
	ErrUnsupportedVersion = errors.New("uuid: version 2 is unsupported")
	// ErrInvalidVersion means the requested version is not one of 1, 3, 4, 5,
	// 6, 7 or 8.
	ErrInvalidVersion = errors.New("uuid: invalid or unsupported version")
)
