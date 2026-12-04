package laratrust

import (
	"errors"
	"net/http"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

// Holder is implemented by your user type so the middleware, the gate helpers
// and view sharing can find its roles and permissions:
//
//	func (u User) LaratrustSubject() laratrust.Subject { return laratrust.User(u.ID) }
type Holder interface {
	LaratrustSubject() Subject
}

func holderOf[U any](user *U) (Holder, bool) {
	if h, ok := any(user).(Holder); ok {
		return h, true
	}
	h, ok := any(*user).(Holder)
	return h, ok
}

// Middleware is the role, permission and ability middleware of the PHP package
// for the user type U. A guest or a user without the roles or permissions is
// refused the way LARATRUST_MIDDLEWARE_HANDLING says: an error status (403 by
// default) or a redirect with an optional flash message. Attach it after the
// authentication middleware so the user is known.
type Middleware[U any] struct {
	Requirement Requirement
}

// Role requires one of the roles ("admin|editor").
func Role[U any](names string) Middleware[U] {
	return Middleware[U]{Requirement: core.Requirement{Kind: core.RequireRoles, Names: core.Names(names)}}
}

// Permission requires one of the permissions, directly or through a role.
func Permission[U any](names string) Middleware[U] {
	return Middleware[U]{Requirement: core.Requirement{Kind: core.RequirePermissions, Names: core.Names(names)}}
}

// Ability requires roles and permissions together (one of them, or all of them
// with RequireAll).
func Ability[U any](roles, permissions string) Middleware[U] {
	return Middleware[U]{Requirement: core.Requirement{Kind: core.RequireAbility, Names: core.Names(roles), Permissions: core.Names(permissions)}}
}

// Require is a middleware for a requirement parsed with the core module's
// RolesRequirement, PermissionsRequirement or AbilityRequirement.
func Require[U any](r Requirement) Middleware[U] { return Middleware[U]{Requirement: r} }

// InTeam checks inside a team (a key or a name).
func (m Middleware[U]) InTeam(team string) Middleware[U] {
	m.Requirement = m.Requirement.WithTeam(team)
	return m
}

// RequireAll requires every name.
func (m Middleware[U]) RequireAll() Middleware[U] {
	m.Requirement = m.Requirement.WithRequireAll()
	return m
}

// Handle implements the framework's middleware interface.
func (m Middleware[U]) Handle(r *web.Request, next web.Next) *web.Response {
	engine := From(r)
	if user := r.User[U](); user != nil {
		holder, ok := holderOf(user)
		if !ok {
			return web.Fail(errors.New("laratrust: the user type must implement LaratrustSubject() laratrust.Subject"))
		}
		passes, err := m.Requirement.Passes(r, engine.User(holder.LaratrustSubject()))
		if err != nil {
			return web.Fail(err)
		}
		if passes {
			return next(r)
		}
	}
	return unauthorized(r, engine.Settings().Handling)
}

func unauthorized(r *web.Request, h core.Handling) *web.Response {
	if !h.Redirect {
		return web.Abortf(h.AbortCode, "%s", h.AbortMessage)
	}
	if h.RedirectMessage != "" {
		r.Session().Flash(h.RedirectMessageKey, h.RedirectMessage)
	}
	return web.Redirect(h.RedirectURL)
}

// ShareAuthorization is a middleware that shares the signed-in user's roles
// and permissions with every view rendered during the request, as the shared
// value "laratrust" (a [Snapshot] with Roles and Permissions lists), the
// counterpart of the PHP package's @role, @permission and @ability directives:
//
//	{{with shared "laratrust"}}{{range .Roles}}{{.}} {{end}}{{end}}
//
// A guest gets two empty lists. Append it to the web group after the session
// middleware.
type ShareAuthorization[U any] struct{}

// Handle implements the framework's middleware interface.
func (ShareAuthorization[U]) Handle(r *web.Request, next web.Next) *web.Response {
	snapshot := core.Snapshot{Roles: []string{}, Permissions: []string{}}
	if user := r.User[U](); user != nil {
		if holder, ok := holderOf(user); ok {
			var err error
			snapshot, err = From(r).User(holder.LaratrustSubject()).Snapshot(r)
			if err != nil {
				return web.Fail(err)
			}
		}
	}
	return next(view.Share(r, "laratrust", snapshot))
}

// Can reports whether the request's user has the permission ("posts.edit",
// "posts.*" or "a|b"): the counterpart of the PHP package's
// permissions_as_gates. It returns false for a guest and when
// LARATRUST_PERMISSIONS_AS_GATES is off. Teams are not part of this check; use
// From(ctx).User(...).InTeam(...) for team checks.
func Can[U any](r *web.Request, permission string) (bool, error) {
	engine := From(r)
	if !engine.Settings().PermissionsAsGates {
		return false, nil
	}
	user := r.User[U]()
	if user == nil {
		return false, nil
	}
	holder, ok := holderOf(user)
	if !ok {
		return false, nil
	}
	return engine.User(holder.LaratrustSubject()).HasPermission(r, permission)
}

// Authorize is like [Can], but a refusal is a 403 error.
func Authorize[U any](r *web.Request, permission string) error {
	ok, err := Can[U](r, permission)
	if err != nil {
		return err
	}
	if !ok {
		return &web.Error{Status: http.StatusForbidden}
	}
	return nil
}
