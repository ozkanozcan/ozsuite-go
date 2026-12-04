package columnsortable

import "strings"

// DefaultSort is the default sort of a query (sortable('name') or
// sortable(['name' => 'desc']) in PHP). It applies when the request has no
// usable sort and direction.
type DefaultSort struct {
	Column string
	// Direction is asc or desc; empty means Options.DefaultDirection.
	Direction Direction
}

// RequestState is the part of the current request that sortable links and the
// sort scope read: the path and the query string. Laravel's request() is global
// in PHP; here the state is a value.
type RequestState struct {
	path    string
	params  Query
	baseURL string
}

// NewRequestState returns the state for a request path (/users) and its raw
// query string (sort=name&direction=asc, without the ?).
func NewRequestState(path, rawQuery string) *RequestState {
	return &RequestState{path: path, params: ParseQuery(rawQuery)}
}

// WithBaseURL makes links absolute with base (https://example.com). The
// default is empty: links are root-relative (/users?sort=name).
func (r *RequestState) WithBaseURL(base string) *RequestState {
	r.baseURL = strings.TrimRight(base, "/")

	return r
}

// Path returns the path.
func (r *RequestState) Path() string { return r.path }

// BaseURL returns the base URL links are made absolute with.
func (r *RequestState) BaseURL() string { return r.baseURL }

// Params returns the query parameters.
func (r *RequestState) Params() Query { return r.params }

// Merge sets a query parameter for the rest of the request (request()->merge()).
func (r *RequestState) Merge(key string, value any) { r.params = r.params.Set(key, value) }

// Sort returns the sort parameter.
func (r *RequestState) Sort() (string, bool) { return r.params.GetString("sort") }

// Direction returns the direction parameter.
func (r *RequestState) Direction() (string, bool) { return r.params.GetString("direction") }

// Input returns the sort and direction of the request.
func (r *RequestState) Input() Input {
	sort, _ := r.Sort()
	direction, _ := r.Direction()

	return Input{Sort: sort, Direction: direction}
}

// QueryString returns the raw query string, as [Query.Build] writes it.
func (r *RequestState) QueryString() string { return r.params.Build() }

// Clone returns a copy.
func (r *RequestState) Clone() *RequestState {
	c := *r

	return &c
}

// Resolve is the sortable() scope: it resolves the request, or the default sort
// when the request has no sort and direction, into a plan.
//
// def is the argument of sortable(). Without it, opts.DefaultFirstColumn makes
// the first sortable column the default. When a default applies and
// opts.AllowRequestModification is on, its sort and direction are merged into
// req, so the links of the same request show the column as sorted.
func (s *Spec) Resolve(req *RequestState, def *DefaultSort, opts Options) (Plan, error) {
	if req.params.Filled("sort") && req.params.Filled("direction") {
		return s.Plan(req.Input(), opts)
	}

	if def == nil && opts.DefaultFirstColumn {
		if first, ok := s.FirstColumn(); ok {
			def = &DefaultSort{Column: first}
		}
	}
	if def == nil || def.Column == "" {
		return Plan{}, nil
	}

	direction := def.Direction
	if direction == "" {
		direction = opts.DefaultDirection
	}
	if direction == "" {
		direction = Asc
	}

	if opts.AllowRequestModification {
		req.Merge("sort", def.Column)
		req.Merge("direction", string(direction))
	}

	return s.Plan(Input{Sort: def.Column, Direction: string(direction)}, opts)
}
