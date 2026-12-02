package slug

import "errors"

// Sentinel errors, for errors.Is. Errors that wrap a cause (a failed lookup,
// an invalid option) also expose it through errors.Unwrap.
var (
	// ErrEmptySlug means the text holds nothing a slug can be built from: it
	// is empty, punctuation only, or made of characters that have no ASCII
	// form.
	ErrEmptySlug = errors.New("slug: the text produced an empty slug")
	// ErrLookup wraps an error returned by the exists or similar callback of
	// a unique-slug call, for example a failed database query. The original
	// error is reachable with errors.Is and errors.As as well.
	ErrLookup = errors.New("slug: looking up existing slugs failed")
	// ErrSuffixTaken means a custom Options.Suffix function returned a suffix
	// whose slug is already taken or reserved.
	ErrSuffixTaken = errors.New("slug: the suffix strategy produced a slug that is already taken")
	// ErrSuffixExhausted means no free suffix was found within the probe limit
	// of the exists-based unique helpers. It usually means the callback
	// reports every candidate as taken.
	ErrSuffixExhausted = errors.New("slug: no free suffix found")
	// ErrInvalidOptions wraps every error returned by New for bad options.
	ErrInvalidOptions = errors.New("slug: invalid options")
	// ErrUnknownLocale means a locale name is not one of default, tr, de, da
	// (also nb, nn, no) or uk. It is wrapped by ErrInvalidOptions when it
	// comes from New.
	ErrUnknownLocale = errors.New("slug: unknown locale")
)
