package captcha

import (
	"context"

	"go.laravel.com/web"
)

type clientIPKey struct{}

// WithClientIP returns a context that carries the visitor's IP address. The
// package's global middleware does this for every request, so [Rule] can send
// the IP to the provider; use it directly for a context that does not come
// from a request, such as a test.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// ClientIP returns the visitor's IP address that [WithClientIP] stored in ctx,
// or "" when there is none.
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)

	return ip
}

// rememberClientIP stores the client IP, as resolved through the trusted
// proxies, in the request context. A rule only receives the context, not the
// request.
func rememberClientIP(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(WithClientIP(r.Context(), r.IP())))
}
