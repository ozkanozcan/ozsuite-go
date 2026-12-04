package columnsortable

import (
	"fmt"
	"regexp"

	core "github.com/ozkanozcan/ozsuite-go/columnsortable"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

// HookFunc is a {column}Sortable hook of the PHP package: custom joins and
// ordering for one sort parameter.
type HookFunc[T any] func(*model.Builder[T], Direction) *model.Builder[T]

// Sorter is the PHP Sortable trait for one model: what requests may sort by,
// the hooks and the default sort. Build it once and share it.
type Sorter[T any] struct {
	// Spec says what requests may sort by.
	Spec *Spec
	// Hooks are the hooks by sort parameter ("address", or "detail.address"
	// for a relation column). Their parameters are marked on the spec.
	Hooks map[string]HookFunc[T]
	// Default is the sort for requests without sort and direction. Nil means
	// none, unless DefaultFirstColumn is on.
	Default *DefaultSort
}

// Apply is the sortable() scope: it sorts b by the request's sort and
// direction, or by the default. It uses the settings and the request state the
// package's middleware keeps, so a default sort shows in the links of the same
// page; outside the web group it uses the defaults and a fresh state.
//
// The error wraps [ErrMalformedSort], [ErrUnknownRelation] or [ErrNotJoinable]
// for a sort the model does not accept. Those come from user input.
func (s Sorter[T]) Apply(r *web.Request, b *model.Builder[T]) (*model.Builder[T], error) {
	if sh := sharedFrom(r); sh != nil {
		return s.ApplyState(b, sh.state, sh.opts)
	}

	return s.ApplyState(b, StateOf(r), core.DefaultOptions())
}

// ApplyState is Apply with the request state and options explicit. state is
// updated when a default sort applies and AllowRequestModification is on.
func (s Sorter[T]) ApplyState(b *model.Builder[T], state *RequestState, opts Options) (*model.Builder[T], error) {
	spec := s.Spec
	for parameter := range s.Hooks {
		spec = spec.Hook(parameter)
	}

	plan, err := spec.Resolve(state, s.Default, opts)
	if err != nil {
		return nil, err
	}

	return ApplyPlan(b, plan, s.Hooks)
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ApplyPlan applies a plan to a model query: the join, then the hook or the
// ORDER BY. An alias ($sortableAs) is ordered as it is, so it must be a plain
// identifier; anything else is an error.
func ApplyPlan[T any](b *model.Builder[T], plan Plan, hooks map[string]HookFunc[T]) (*model.Builder[T], error) {
	if j := plan.Join; j != nil {
		on := func(q *db.Query) *db.Query {
			for _, c := range j.On {
				if c.IsValue {
					q = q.Where(c.Left.Qualified(), "=", c.Value)
				} else {
					q = q.WhereColumn(c.Left.Qualified(), "=", c.Right.Qualified())
				}
			}

			return q
		}
		if j.Type == core.JoinInner {
			b = b.JoinOn(j.Source(), on)
		} else {
			b = b.LeftJoinOn(j.Source(), on)
		}
	}

	if plan.Hook != "" {
		if hook := hooks[plan.Hook]; hook != nil {
			return hook(b, plan.Direction), nil
		}

		return b, nil
	}

	o := plan.Order
	if o == nil {
		return b, nil
	}
	if o.Table != "" {
		return b.OrderByDirection(o.Qualified(), direction(o.Direction)), nil
	}
	if !identifier.MatchString(o.Column) {
		return nil, fmt.Errorf("%w: the alias %q is not a plain identifier", ErrInvalidOption, o.Column)
	}

	return b.OrderByRaw(o.Column + " " + string(o.Direction)), nil
}

func direction(d Direction) db.Direction {
	if d == core.Desc {
		return db.Desc
	}

	return db.Asc
}
