package breadcrumbs

import (
	"context"
	"fmt"
)

// Builder is what a [Definition] receives to build its part of the trail,
// like diglactic's $trail. Failures are recorded, not returned, so a
// definition reads as a plain list of calls; [Registry.Generate] reports the
// first one.
type Builder struct {
	reg    *Registry
	ctx    context.Context
	crumbs []Crumb
	depth  int
	err    error
}

// Context returns the context passed to [Registry.Generate]. A definition uses
// it to generate URLs, for example with the Laravel Go urls package.
func (b *Builder) Context() context.Context { return b.ctx }

// Parent starts the trail with another breadcrumb, generated without
// parameters.
func (b *Builder) Parent(name string) *Builder { return b.ParentWith(name, nil) }

// ParentWith starts the trail with another breadcrumb, generated with params.
// Call it before the Push methods so the parent's crumbs come first.
func (b *Builder) ParentWith(name string, params Params) *Builder {
	if b.err != nil {
		return b
	}
	if b.depth >= MaxDepth {
		b.err = fmt.Errorf("%w: %q", ErrTooDeep, name)

		return b
	}

	crumbs, err := b.reg.build(b.ctx, name, params, b.depth+1)
	if err != nil {
		b.err = err

		return b
	}

	b.crumbs = append(crumbs, b.crumbs...)

	return b
}

// Push adds a crumb with a link.
func (b *Builder) Push(title, url string) *Builder {
	b.crumbs = append(b.crumbs, Crumb{Title: title, URL: url})

	return b
}

// PushTitle adds a crumb without a link, usually the current page.
func (b *Builder) PushTitle(title string) *Builder {
	b.crumbs = append(b.crumbs, Crumb{Title: title})

	return b
}

// PushURL adds a crumb whose URL may have failed to generate, so the result of
// a URL generator can be passed straight in:
//
//	url, err := urls.Route(b.Context(), "blog.index")
//	b.PushURL("Blog", url, err)
//
// A non-nil err is recorded and [Registry.Generate] returns it wrapped in
// [ErrDefinition].
func (b *Builder) PushURL(title, url string, err error) *Builder {
	if err != nil {
		return b.Fail(err)
	}

	return b.Push(title, url)
}

// Data attaches custom data to the most recent crumb. It is ignored while the
// trail is still empty.
func (b *Builder) Data(key string, value any) *Builder {
	if len(b.crumbs) == 0 {
		return b
	}

	last := &b.crumbs[len(b.crumbs)-1]
	if last.Data == nil {
		last.Data = map[string]any{}
	}
	last.Data[key] = value

	return b
}

// Fail records that the definition cannot build its crumbs, for example
// because a record is missing. The first failure wins and
// [Registry.Generate] returns it wrapped in [ErrDefinition]. A nil err is
// ignored.
func (b *Builder) Fail(err error) *Builder {
	if err != nil && b.err == nil {
		b.err = fmt.Errorf("%w: %w", ErrDefinition, err)
	}

	return b
}
