package disposableemail

import "errors"

var (
	// ErrEmptySource means a source URL is empty.
	ErrEmptySource = errors.New("disposableemail: source URL is empty")
	// ErrInvalidSource means a source answered something that is not a
	// non-empty JSON array of domain strings, or a URL that is not http(s).
	ErrInvalidSource = errors.New("disposableemail: invalid source")
	// ErrNoSources means a fetch was asked for without any source URL.
	ErrNoSources = errors.New("disposableemail: no source URLs")
	// ErrEmptyList means a domain list with no usable domain was refused, so a
	// bad fetch can never wipe the stored list.
	ErrEmptyList = errors.New("disposableemail: the domain list is empty")
)
