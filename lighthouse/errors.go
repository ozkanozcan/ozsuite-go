package lighthouse

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Location is a line and column in a GraphQL document.
type Location struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// Error is a GraphQL error in Lighthouse's format: a message, the locations and path of the field
// that failed, and extensions such as "validation" or "debugMessage".
type Error struct {
	Message    string         `json:"message"`
	Locations  []Location     `json:"locations,omitempty"`
	Path       []any          `json:"path,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// ClientError is an error whose message is safe to show to clients. Return it from a resolver to
// report a problem to the client; any other error becomes "Internal server error".
type ClientError struct {
	Message    string
	Extensions map[string]any
}

func (e *ClientError) Error() string { return e.Message }

// NewClientError returns a ClientError with a formatted message.
func NewClientError(format string, args ...any) *ClientError {
	return &ClientError{Message: fmt.Sprintf(format, args...)}
}

// AuthenticationError reports that no user is signed in where one is required. Its message is
// "Unauthenticated." and extensions.guards lists the guards that were tried.
type AuthenticationError struct {
	Guards []string
}

func (e *AuthenticationError) Error() string { return "Unauthenticated." }

// AuthorizationError reports that the user may not perform an action. Its message is Message, or
// "This action is unauthorized." when empty.
type AuthorizationError struct {
	Message string
}

func (e *AuthorizationError) Error() string {
	if e.Message == "" {
		return "This action is unauthorized."
	}
	return e.Message
}

// ValidationError reports arguments that fail their rules. Messages are keyed by the argument path,
// such as "input.email". Its message is "Validation failed for the field [path]." and the messages go
// to extensions.validation.
type ValidationError struct {
	Messages map[string][]string
	field    string
}

func (e *ValidationError) Error() string {
	return "Validation failed for the field [" + e.field + "]."
}

// Keys returns the argument paths that failed, sorted.
func (e *ValidationError) Keys() []string {
	keys := make([]string, 0, len(e.Messages))
	for key := range e.Messages {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// internalMessage is what clients see for unexpected errors.
const internalMessage = "Internal server error"

// toGraphQLError renders err like Lighthouse's error handlers do.
func toGraphQLError(err error, path []any, locations []Location, debug bool) *Error {
	out := &Error{Path: path, Locations: locations}

	var gqlErr *Error
	var client *ClientError
	var authn *AuthenticationError
	var authz *AuthorizationError
	var validation *ValidationError

	switch {
	case errors.As(err, &gqlErr):
		out.Message = gqlErr.Message
		out.Extensions = gqlErr.Extensions
		if len(gqlErr.Locations) > 0 {
			out.Locations = gqlErr.Locations
		}
		if gqlErr.Path != nil {
			out.Path = gqlErr.Path
		}
	case errors.As(err, &client):
		out.Message = client.Message
		out.Extensions = client.Extensions
	case errors.As(err, &authn):
		guards := authn.Guards
		if guards == nil {
			guards = []string{}
		}
		out.Message = authn.Error()
		out.Extensions = map[string]any{"guards": guards}
	case errors.As(err, &authz):
		out.Message = authz.Error()
	case errors.As(err, &validation):
		field := validation.field
		if field == "" {
			field = pathString(path)
		}
		out.Message = "Validation failed for the field [" + field + "]."
		out.Extensions = map[string]any{"validation": validation.Messages}
	default:
		out.Message = internalMessage
		if debug {
			out.Extensions = map[string]any{"debugMessage": err.Error()}
		}
	}
	return out
}

// pathString joins a response path with dots, as Lighthouse names fields in validation messages.
func pathString(path []any) string {
	parts := make([]string, len(path))
	for i, segment := range path {
		parts[i] = fmt.Sprint(segment)
	}
	return strings.Join(parts, ".")
}

// gqlErrorf returns an Error whose message clients see, for execution errors that the GraphQL
// specification defines.
func gqlErrorf(format string, args ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, args...)}
}
