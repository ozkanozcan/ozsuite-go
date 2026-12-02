package breadcrumbs

import (
	"fmt"
	"strings"
)

// Style is a built-in HTML template.
type Style string

// Built-in styles.
const (
	// StyleBootstrap5 renders nav > ol.breadcrumb > li.breadcrumb-item. It is
	// the default.
	StyleBootstrap5 Style = "bootstrap5"
	// StyleTailwind renders Tailwind CSS utility classes with chevron
	// separators, as in Flowbite's breadcrumb.
	StyleTailwind Style = "tailwind"
)

// ParseStyle reads a style name, ignoring case and surrounding space. It
// accepts bootstrap5, bootstrap, bootstrap-5, tailwind and tailwindcss and
// returns an error wrapping [ErrUnknownStyle] for anything else. An empty name
// is the default, [StyleBootstrap5].
func ParseStyle(name string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "bootstrap5", "bootstrap", "bootstrap-5":
		return StyleBootstrap5, nil
	case "tailwind", "tailwindcss":
		return StyleTailwind, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownStyle, name)
	}
}

// HTMLOptions say how a trail is rendered to HTML. The zero value renders
// Bootstrap 5 with a plain-text current page and aria-label "breadcrumb".
type HTMLOptions struct {
	// Style is the template. Empty means [StyleBootstrap5].
	Style Style
	// LinkCurrent links the last crumb too. By default the current page is
	// plain text, as Bootstrap recommends.
	LinkCurrent bool
	// AriaLabel is the aria-label of the nav element. Empty means "breadcrumb".
	AriaLabel string
}

// Validate returns an error wrapping [ErrUnknownStyle] when Style is not a
// built-in style. [Trail.HTML] renders an unknown style as Bootstrap 5.
func (o HTMLOptions) Validate() error {
	if o.Style == "" || o.Style == StyleBootstrap5 || o.Style == StyleTailwind {
		return nil
	}

	return fmt.Errorf("%w: %q", ErrUnknownStyle, string(o.Style))
}
