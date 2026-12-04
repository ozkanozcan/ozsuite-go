package lighthouse

import (
	"context"
	"net/http"
	"strings"
	"sync"
)

type ctxKey int

const (
	dataSourceKey ctxKey = iota
	userKey
	httpRequestKey
	requestStateKey
)

// WithDataSource returns a context whose requests run against ds. It takes precedence over
// Config.DataSource, so a host can pick a connection per request.
func WithDataSource(ctx context.Context, ds DataSource) context.Context {
	return context.WithValue(ctx, dataSourceKey, ds)
}

// DataSourceFrom returns the DataSource of a request context: inside a transactional mutation the
// transaction's DataSource, otherwise the request's. It returns nil when there is none.
func DataSourceFrom(ctx context.Context) DataSource {
	ds, _ := ctx.Value(dataSourceKey).(DataSource)
	return ds
}

type userBox struct{ user any }

// WithUser returns a context whose requests run as user, without asking the Authenticator. Pass nil
// to run as a guest.
func WithUser(ctx context.Context, user any) context.Context {
	return context.WithValue(ctx, userKey, userBox{user})
}

// HTTPRequest returns the HTTP request that Server.ServeHTTP is serving, or nil outside of it. An
// Authenticator uses it to read cookies or tokens.
func HTTPRequest(ctx context.Context) *http.Request {
	r, _ := ctx.Value(httpRequestKey).(*http.Request)
	return r
}

// CurrentUser returns the signed-in user of the request in ctx through WithUser or the
// Authenticator, or nil for a guest. guards are passed to the Authenticator.
func CurrentUser(ctx context.Context, guards ...string) (any, error) {
	if box, ok := ctx.Value(userKey).(userBox); ok {
		return box.user, nil
	}
	state, _ := ctx.Value(requestStateKey).(*requestState)
	if state == nil || state.auth == nil {
		return nil, nil
	}
	return state.user(ctx, guards)
}

// requestState is shared by all resolvers of one request.
type requestState struct {
	auth  Authenticator
	mu    sync.Mutex
	users map[string]userResult
}

type userResult struct {
	user any
	err  error
}

func (s *requestState) user(ctx context.Context, guards []string) (any, error) {
	key := strings.Join(guards, ",")
	s.mu.Lock()
	if found, ok := s.users[key]; ok {
		s.mu.Unlock()
		return found.user, found.err
	}
	s.mu.Unlock()

	user, err := s.auth.Authenticate(ctx, guards)

	s.mu.Lock()
	if s.users == nil {
		s.users = map[string]userResult{}
	}
	s.users[key] = userResult{user, err}
	s.mu.Unlock()
	return user, err
}
