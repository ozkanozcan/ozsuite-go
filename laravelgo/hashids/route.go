package hashids

import (
	"context"
	"net/http"

	"go.laravel.com/model"
)

// Laravel Go resolves route parameters to models by a column of the table
// (model.FromRoute), and has no hook for a custom route key. These helpers fill
// that gap: decode the parameter, then look the model up by the decoded number.
//
//	id, err := hashids.RouteID(r, "post")
//	post, err := hashids.FindFromRoute[models.Post](r, "post")
//	link := hashids.Encode(r, post.ID)

// RouteOption changes how a route helper picks the connection.
type RouteOption func(*routeOptions)

type routeOptions struct{ connection string }

// OnConnection selects a named connection instead of the default one.
func OnConnection(name string) RouteOption {
	return func(o *routeOptions) { o.connection = name }
}

func connectionFor(ctx context.Context, opts []RouteOption) (*Connection, error) {
	var o routeOptions
	for _, opt := range opts {
		opt(&o)
	}

	return From(ctx).Connection(o.connection)
}

// NotFoundError reports a route parameter that is not a valid id. It maps to a
// 404 response, like a model that does not exist. It unwraps to [ErrInvalidID]
// or [ErrNotSingle].
type NotFoundError struct {
	// Param is the route parameter name.
	Param string
	err   error
}

// Error implements error.
func (e *NotFoundError) Error() string {
	return "hashids: route parameter " + e.Param + " is not a valid id"
}

// Unwrap returns the reason the id was refused.
func (e *NotFoundError) Unwrap() error { return e.err }

// StatusCode makes the framework answer 404.
func (e *NotFoundError) StatusCode() int { return http.StatusNotFound }

// RouteID decodes the route parameter param, such as the post in /posts/{post}
// for /posts/jR, into its number. An id that does not decode (a plain number,
// another salt, tampering) gives a [*NotFoundError], which answers 404. An
// unknown connection gives an error wrapping [ErrUnknownConnection].
func RouteID(r model.Request, param string, opts ...RouteOption) (uint64, error) {
	conn, err := connectionFor(r, opts)
	if err != nil {
		return 0, err
	}
	id, err := conn.DecodeOne(r.PathValue(param))
	if err != nil {
		return 0, &NotFoundError{Param: param, err: err}
	}

	return id, nil
}

// FindFromRoute decodes the route parameter param and finds the model of type T
// whose primary key is that number. It answers 404 for an invalid id
// ([*NotFoundError]) and for a missing row (*db.NotFoundError). The model's ID
// field must be an unsigned integer type that the framework accepts.
func FindFromRoute[T any](r model.Request, param string, opts ...RouteOption) (T, error) {
	id, err := RouteID(r, param, opts...)
	if err != nil {
		var zero T

		return zero, err
	}

	return model.Find[T](r, id)
}

// Encode encodes a primary key into its id, for building links, using the
// application that ctx carries.
func Encode(ctx context.Context, number uint64, opts ...RouteOption) (string, error) {
	conn, err := connectionFor(ctx, opts)
	if err != nil {
		return "", err
	}

	return conn.EncodeOne(number), nil
}
