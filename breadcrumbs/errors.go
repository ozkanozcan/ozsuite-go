package breadcrumbs

import "errors"

// Sentinel errors, matched with errors.Is. The returned errors wrap them with
// the breadcrumb name or the cause.
var (
	// ErrNotDefined means no breadcrumb has the requested name, or one of its
	// parents is not defined (diglactic's InvalidBreadcrumbException).
	ErrNotDefined = errors.New("breadcrumbs: breadcrumb not defined")
	// ErrUnbound means the current route has no breadcrumb (diglactic's
	// UnnamedRouteException and MissingBreadcrumbException). Core never returns
	// it; routing integrations do.
	ErrUnbound = errors.New("breadcrumbs: the current route has no breadcrumb")
	// ErrTooDeep means breadcrumbs reference each other in a loop or nest
	// deeper than [MaxDepth].
	ErrTooDeep = errors.New("breadcrumbs: breadcrumb is nested too deeply or is its own ancestor")
	// ErrDefinition means a definition reported a failure, for example a URL
	// that could not be generated. The cause is wrapped too.
	ErrDefinition = errors.New("breadcrumbs: breadcrumb definition failed")
	// ErrInvalidDefinition means Define got an empty name or a nil function.
	ErrInvalidDefinition = errors.New("breadcrumbs: invalid breadcrumb definition")
	// ErrUnknownStyle means a style name is not bootstrap5 or tailwind.
	ErrUnknownStyle = errors.New("breadcrumbs: unknown style, use bootstrap5 or tailwind")
)
