package purifier

import (
	"errors"
	"fmt"
	"reflect"
)

// Sentinel errors, for errors.Is.
var (
	// ErrUnknownProfile means no profile is registered under the requested
	// name. The concrete error is a *ProfileError that carries the name.
	ErrUnknownProfile = errors.New("purifier: unknown profile")
	// ErrInvalidConfig wraps every configuration error: an empty profile name,
	// a negative length limit, an unknown mode or target.
	ErrInvalidConfig = errors.New("purifier: invalid configuration")
	// ErrInvalidTarget means CleanStruct did not get a non-nil pointer to a
	// struct.
	ErrInvalidTarget = errors.New("purifier: target must be a non-nil pointer to a struct")
	// ErrUnsupportedField means a struct field carries a purify tag but has a
	// type that cannot be cleaned (not a string, string pointer, slice of
	// strings or map of strings) or cannot be set (unexported).
	ErrUnsupportedField = errors.New("purifier: unsupported purify field")
)

// ProfileError is the error for a profile name that is not registered. It
// matches ErrUnknownProfile with errors.Is.
type ProfileError struct {
	// Name is the requested profile name.
	Name string
}

// Error implements error.
func (e *ProfileError) Error() string {
	return fmt.Sprintf("purifier: unknown profile %q", e.Name)
}

// Is reports whether target is ErrUnknownProfile.
func (e *ProfileError) Is(target error) bool { return target == ErrUnknownProfile }

// OptionError is the error for text that is not a valid Mode or Target. It
// matches ErrInvalidConfig with errors.Is.
type OptionError struct {
	// Kind says what was parsed: "mode" or "target".
	Kind string
	// Value is the rejected text.
	Value string
}

// Error implements error.
func (e *OptionError) Error() string {
	return fmt.Sprintf("purifier: invalid %s %q", e.Kind, e.Value)
}

// Is reports whether target is ErrInvalidConfig.
func (e *OptionError) Is(target error) bool { return target == ErrInvalidConfig }

func configError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidConfig, fmt.Sprintf(format, args...))
}

func unsupported(owner reflect.Type, field reflect.StructField, why string) error {
	return fmt.Errorf("%w: %s.%s (%s)", ErrUnsupportedField, owner, field.Name, why)
}
