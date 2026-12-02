package redirects

import (
	"fmt"
	"strings"
)

// sentinel is the type of the package's comparable error constants.
type sentinel string

func (e sentinel) Error() string { return string(e) }

// Errors of the package, for errors.Is. Rule errors are wrapped with the
// offending value, so compare with errors.Is and never with ==.
const (
	// ErrInvalidConfig is wrapped by every error returned for a bad Config or option.
	ErrInvalidConfig sentinel = "redirects: invalid configuration"
	// ErrMissingField means a required rule field is empty.
	ErrMissingField sentinel = "redirects: a required field is missing"
	// ErrInvalidSource means From can never match a request: it must be a path
	// that starts with "/" and has no query string, fragment or control characters.
	ErrInvalidSource sentinel = "redirects: invalid from path"
	// ErrUnsafeTarget means To is neither a path nor an http(s) URL, or it holds
	// control characters or surrounding whitespace (javascript:, data: and
	// every other scheme are refused).
	ErrUnsafeTarget sentinel = "redirects: unsafe redirect target"
	// ErrTooLong means a value is longer than MaxLength characters.
	ErrTooLong sentinel = "redirects: value too long"
	// ErrInvalidCode means the status code is not one the package sends.
	ErrInvalidCode sentinel = "redirects: invalid status code"
	// ErrCircular means a rule points at its own path.
	ErrCircular sentinel = "redirects: circular redirect"
	// ErrInvalidPattern means From or To has malformed braces, a bad parameter
	// name, or an optional or catch-all parameter that is not the last segment.
	ErrInvalidPattern sentinel = "redirects: invalid pattern"
	// ErrDuplicateParam means a parameter name is used twice in From.
	ErrDuplicateParam sentinel = "redirects: duplicate parameter"
	// ErrUnknownParam means To uses a placeholder that From does not define.
	ErrUnknownParam sentinel = "redirects: unknown parameter"
	// ErrLoop means following the rules leads back to a path already seen, or
	// the chain is longer than MaxChain hops. The error is a *LoopError.
	ErrLoop sentinel = "redirects: redirect loop"
)

// LoopError is returned by FindLoop when a chain of rules loops. It matches
// ErrLoop with errors.Is.
type LoopError struct {
	// Chain is the normalized paths visited, ending with the one that closed the loop.
	Chain []string
}

// Error implements error.
func (e *LoopError) Error() string {
	return fmt.Sprintf("%s: %s", ErrLoop, strings.Join(e.Chain, " -> "))
}

// Is makes errors.Is(err, ErrLoop) true.
func (e *LoopError) Is(target error) bool { return target == ErrLoop }

func wrap(err error, format string, args ...any) error {
	return fmt.Errorf("%w: %s", err, fmt.Sprintf(format, args...))
}
