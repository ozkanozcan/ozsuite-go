package hashids

import "errors"

var (
	// ErrInvalidConfig wraps every configuration error returned by [New],
	// [NewConnection] and [NewManager]. The reason is wrapped as well, so
	// errors.Is works with both.
	ErrInvalidConfig = errors.New("hashids: invalid configuration")
	// ErrAlphabetTooShort means the alphabet has fewer than 16 unique characters.
	ErrAlphabetTooShort = errors.New("the Hashids alphabet must contain at least 16 unique characters")
	// ErrAlphabetHasSpace means the alphabet contains a space.
	ErrAlphabetHasSpace = errors.New("the Hashids alphabet can't contain spaces")
	// ErrNegativeLength means the minimum id length is negative.
	ErrNegativeLength = errors.New("the Hashids minimum length can't be negative")
	// ErrUnknownConnection means a connection name is not configured.
	ErrUnknownConnection = errors.New("hashids: connection not configured")
	// ErrInvalidID means an id is not one this instance could have produced:
	// wrong salt, foreign characters, tampering, or numbers beyond uint64.
	ErrInvalidID = errors.New("hashids: invalid id")
	// ErrNoNumbers means there was nothing to encode.
	ErrNoNumbers = errors.New("hashids: no numbers to encode")
	// ErrInvalidHex means the input to EncodeHex is empty or not hexadecimal.
	ErrInvalidHex = errors.New("hashids: invalid hexadecimal string")
	// ErrNotSingle means an id holds several numbers where one was expected.
	ErrNotSingle = errors.New("hashids: id does not hold exactly one number")
)
