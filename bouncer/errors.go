package bouncer

import (
	"errors"
	"fmt"
)

var (
	// ErrUnauthorized is returned by Authorize when the gate refuses.
	ErrUnauthorized = errors.New("bouncer: this action is unauthorized")
	// ErrRoleNotFound wraps the error for a role named in a removal that does not exist.
	ErrRoleNotFound = errors.New("bouncer: role not found")
	// ErrRoleExists is returned by a store when a role name is taken in the scope.
	ErrRoleExists = errors.New("bouncer: role already exists")
	// ErrInvalidArgument wraps argument errors.
	ErrInvalidArgument = errors.New("bouncer: invalid argument")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf(format, args...))
}
