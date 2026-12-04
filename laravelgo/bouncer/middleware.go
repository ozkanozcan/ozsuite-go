package bouncer

import (
	"context"
	"net/http"

	core "github.com/ozkanozcan/ozsuite-go/bouncer"
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// TenantResolver decides the tenant of a request; ok false leaves it unscoped.
type TenantResolver func(r *web.Request) (id int64, ok bool)

// ForRequest returns the bouncer for a request, scoped by the resolver of
// [ScopeBouncer] when that ran. Without it, the plain bouncer.
func ForRequest(r *web.Request) *Bouncer {
	b := From(r)
	if sc, ok := r.Context().Value(scopeKey{}).(core.Scope); ok {
		return b.WithScope(sc)
	}
	return b
}

type scopeKey struct{}

// ScopeBouncer is middleware that scopes [ForRequest] to a tenant, like the
// ScopeBouncer middleware the PHP package publishes.
type ScopeBouncer struct {
	// Resolve picks the tenant of a request.
	Resolve TenantResolver
	// OnlyRelations scopes only assignments and permissions.
	OnlyRelations bool
}

// Handle implements the middleware interface.
func (m ScopeBouncer) Handle(r *web.Request, next web.Next) *web.Response {
	sc := core.Scope{}.OnlyRelations(m.OnlyRelations)
	if m.Resolve != nil {
		if id, ok := m.Resolve(r); ok {
			sc = sc.To(id)
		}
	}
	return next(r.WithContext(context.WithValue(r.Context(), scopeKey{}, sc)))
}

// CanAbility lets only users who have an ability through: guests get 401,
// users without it 403. U is your user type; *U must implement [core.Authority].
type CanAbility[U any] struct {
	// Ability is the required ability.
	Ability string
	// On optionally names the model the ability is about.
	On *core.Entity
}

// Handle implements the middleware interface.
func (m CanAbility[U]) Handle(r *web.Request, next web.Next) *web.Response {
	user, resp := currentUser[U](r)
	if resp != nil {
		return resp
	}
	var args []core.Entity
	if m.On != nil {
		args = append(args, *m.On)
	}
	ok, err := ForRequest(r).Can(r.Context(), user, m.Ability, args...)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

// RequiresRole lets only users who have the roles through.
type RequiresRole[U any] struct {
	// Roles are role names.
	Roles []string
	// All needs every role; None needs no role; the default needs at least one.
	All, None bool
}

// Handle implements the middleware interface.
func (m RequiresRole[U]) Handle(r *web.Request, next web.Next) *web.Response {
	user, resp := currentUser[U](r)
	if resp != nil {
		return resp
	}
	roles := make([]any, len(m.Roles))
	for i, n := range m.Roles {
		roles[i] = n
	}
	is := ForRequest(r).Is(user)
	var ok bool
	var err error
	switch {
	case m.None:
		ok, err = is.NotA(r.Context(), roles...)
	case m.All:
		ok, err = is.All(r.Context(), roles...)
	default:
		ok, err = is.A(r.Context(), roles...)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

func currentUser[U any](r *web.Request) (core.Authority, *web.Response) {
	if !auth.Check(r) {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	user, ok := any(auth.User[U](r)).(core.Authority)
	if !ok {
		return nil, web.Abort(http.StatusInternalServerError)
	}
	return user, nil
}
