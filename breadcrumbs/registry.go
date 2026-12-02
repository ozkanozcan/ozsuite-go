package breadcrumbs

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Definition adds the crumbs of one breadcrumb to the builder: call
// [Builder.Parent] first to start with another breadcrumb, then
// [Builder.Push] the crumb itself. It must not keep the builder.
type Definition func(b *Builder, params Params)

// Registry holds the named breadcrumbs of an application, like diglactic's
// Breadcrumbs facade, but as a value you own. It is safe for concurrent use.
// Create it with [NewRegistry].
type Registry struct {
	mu          sync.RWMutex
	definitions map[string]Definition
	bindings    map[string]string
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		definitions: map[string]Definition{},
		bindings:    map[string]string{},
	}
}

// Define registers a breadcrumb. Defining a name twice replaces the first
// definition. It returns [ErrInvalidDefinition] for an empty name or a nil
// function.
func (r *Registry) Define(name string, def Definition) error {
	if name == "" || def == nil {
		return fmt.Errorf("%w: name %q", ErrInvalidDefinition, name)
	}

	r.mu.Lock()
	r.definitions[name] = def
	r.mu.Unlock()

	return nil
}

// Exists reports whether a breadcrumb with that name is defined.
func (r *Registry) Exists(name string) bool {
	r.mu.RLock()
	_, ok := r.definitions[name]
	r.mu.RUnlock()

	return ok
}

// Names returns the defined names in alphabetical order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	names := make([]string, 0, len(r.definitions))
	for name := range r.definitions {
		names = append(names, name)
	}
	r.mu.RUnlock()

	sort.Strings(names)

	return names
}

// Generate builds the trail of a breadcrumb, from the root down to it. ctx is
// handed to the definitions through [Builder.Context]. params may be nil.
//
// It returns an error wrapping [ErrNotDefined] when the name or one of its
// parents is not defined, [ErrTooDeep] for a parent loop and [ErrDefinition]
// when a definition reports a failure. The trail is never nil on success.
func (r *Registry) Generate(ctx context.Context, name string, params Params) (Trail, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	crumbs, err := r.build(ctx, name, params, 0)
	if err != nil {
		return nil, err
	}

	return Trail(crumbs), nil
}

func (r *Registry) build(ctx context.Context, name string, params Params, depth int) ([]Crumb, error) {
	r.mu.RLock()
	def, ok := r.definitions[name]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotDefined, name)
	}

	b := &Builder{reg: r, ctx: ctx, depth: depth, crumbs: []Crumb{}}
	def(b, params)

	if b.err != nil {
		return nil, b.err
	}

	return b.crumbs, nil
}

// Bind maps a routing key, such as a route name, to a breadcrumb name for
// [Registry.NameFor]. Routing integrations choose the keys. Binding the same
// key again replaces the first binding.
func (r *Registry) Bind(key, name string) {
	r.mu.Lock()
	r.bindings[key] = name
	r.mu.Unlock()
}

// NameFor returns the breadcrumb name bound to a routing key.
func (r *Registry) NameFor(key string) (string, bool) {
	r.mu.RLock()
	name, ok := r.bindings[key]
	r.mu.RUnlock()

	return name, ok
}
