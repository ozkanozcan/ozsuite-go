package breadcrumbs

// Crumb is one step of a trail: a title and, usually, a link.
type Crumb struct {
	// Title is the text shown to the visitor.
	Title string `json:"title"`
	// URL is where the crumb links to. The last crumb often has none.
	URL string `json:"url,omitempty"`
	// Data is extra data set with [Builder.Data], for custom templates.
	Data map[string]any `json:"data,omitempty"`
}

// Trail is a finished trail, from the root to the current page. It marshals
// as a JSON array of crumbs, so it can be an Inertia prop or API response as
// it is. Render it with [Trail.HTML] or [Trail.JSONLD].
type Trail []Crumb

// Current returns the current page, the last crumb. ok is false for an empty
// trail.
func (t Trail) Current() (Crumb, bool) {
	if len(t) == 0 {
		return Crumb{}, false
	}

	return t[len(t)-1], true
}
