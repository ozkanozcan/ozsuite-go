package lighthouse

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
	"go.laravel.com/auth"
	"go.laravel.com/hash"
)

// User is the user @guard, @auth and @can see when the package was not told the application's user
// type with [Auth]: it only knows the id of the signed-in user.
type User struct {
	ID string `json:"id"`
}

// Auth tells the package the application's user type U, so @auth returns the real user record and
// policies receive a *U. The user comes from the guard of the route (auth.Session in the web group,
// auth.Via on an api route). It is safe on routes without a guard: they see a guest.
func Auth[U any]() Option {
	return func(s *spec) {
		s.auth = core.AuthenticatorFunc(func(ctx context.Context, _ []string) (user any, err error) {
			if auth.ID(ctx) == "" {
				return nil, nil
			}
			defer func() {
				if r := recover(); r != nil {
					user, err = nil, fmt.Errorf("lighthouse: reading the user of type %T: %v", *new(U), r)
				}
			}()
			found := auth.User[U](ctx)
			if found == nil {
				return nil, nil
			}
			return found, nil
		})
	}
}

// Policy registers the check of an ability, for @can(ability: "name") (and the other directives
// that check abilities). Laravel Go has no named gates, so abilities are registered here. The
// function receives the signed-in user (guests are denied before it runs) and the check, which
// carries the model type, the subject and the directive arguments. Auth[U] must be set for the same
// U, or the user is a *User.
func Policy[U any](ability string, check func(ctx context.Context, user *U, check core.GateCheck) (bool, error)) Option {
	return func(s *spec) {
		if s.policies == nil {
			s.policies = map[string]func(context.Context, core.GateCheck) (bool, error){}
		}
		s.policies[ability] = func(ctx context.Context, c core.GateCheck) (bool, error) {
			user, ok := c.User.(*U)
			if !ok || user == nil {
				return false, nil
			}
			return check(ctx, user, c)
		}
	}
}

func (p *Package) authenticator() core.Authenticator {
	if p.spec.auth != nil {
		return p.spec.auth
	}
	return core.AuthenticatorFunc(func(ctx context.Context, _ []string) (any, error) {
		if id := auth.ID(ctx); id != "" {
			return &User{ID: id}, nil
		}
		return nil, nil
	})
}

func (p *Package) gate() core.Gate {
	abilities := core.Abilities{}
	for name, fn := range p.spec.policies {
		abilities[name] = fn
	}
	return abilities
}

// hasher is the framework's bcrypt hasher.
type hasher struct{}

func (hasher) Hash(ctx context.Context, value string) (string, error) {
	return hash.Make(ctx, value)
}
