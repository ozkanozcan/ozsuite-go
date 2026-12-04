package revisionable

import (
	"context"
	"strconv"

	"go.laravel.com/auth"
)

type userKey struct{}
type silencedKey struct{}

// WithUser returns a copy of ctx whose revisions name userID (nil stores them
// without a user). Use it in jobs, commands and tests; requests normally take
// the user from the authenticated session.
func WithUser(ctx context.Context, userID *int64) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// Without returns a copy of ctx that stores no revisions, such as for a bulk
// import or a seeder.
func Without(ctx context.Context) context.Context {
	return context.WithValue(ctx, silencedKey{}, true)
}

func silenced(ctx context.Context) bool {
	v, _ := ctx.Value(silencedKey{}).(bool)
	return v
}

// CurrentUserID returns the id of the user who is making the change, or nil.
// The PHP package asks the auth facade; here the id comes from [WithUser], then
// from the authenticated user of ctx (go.laravel.com/auth). A guest, a context
// without authentication or a user id that is not an integer give nil.
func CurrentUserID(ctx context.Context) *int64 {
	if v, ok := ctx.Value(userKey{}).(*int64); ok {
		return v
	}
	text := auth.ID(ctx)
	if text == "" {
		return nil
	}
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil
	}
	return &id
}
