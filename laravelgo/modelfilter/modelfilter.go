// Package modelfilter is the Laravel Go adapter of the modelfilter core module
// (github.com/ozkanozcan/ozsuite-go/modelfilter): model filters that map the
// keys of a request's query string to query methods, relation filters,
// pagination that keeps the filters in its links, and the model:filter command.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package tucker-eric/eloquentfilter.
//
// A model returns its filter from a ModelFilter method (PHP guesses a class
// name instead; Go has no reflection over names, so it is explicit):
//
//	func (*User) ModelFilter() *modelfilter.Filter[User] {
//		return modelfilter.NewFilter[User]().
//			Method("name", func(q *model.Builder[User], v any) *model.Builder[User] {
//				text, _ := modelfilter.String(v)
//				return modelfilter.WhereLike(q, "name", text)
//			}).
//			Method("company", func(q *model.Builder[User], v any) *model.Builder[User] {
//				return q.WhereEq("company_id", v)
//			})
//	}
//
//	filtered, err := modelfilter.Of[User](modelfilter.InputFromValues(r.URL.Query()))
//	users, err := filtered.Get(ctx)
//	page, err := filtered.PaginateFilter(ctx, r.Page(0)) // size 0: PAGINATION_LIMIT_DEFAULT
//
// Install the package to read the ELOQUENTFILTER_* and PAGINATION_LIMIT_DEFAULT
// variables and get the model:filter command; the filters work without it:
//
//	Packages: []laravel.Package{modelfilter.New()},
package modelfilter

import (
	"context"
	"errors"

	core "github.com/ozkanozcan/ozsuite-go/modelfilter"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Input is the ordered input of a filter.
	Input = core.Input
	// Applied is the result of handling an input.
	Applied[Q any] = core.Applied[Q]
	// Relation is a relation filter of the core module.
	Relation[Q any] = core.Relation[Q]
	// FilterName is a parsed model:filter argument.
	FilterName = core.FilterName
)

// Filter is the filter of the model T: a core filter on *model.Builder[T].
type Filter[T any] = core.Filter[*model.Builder[T]]

// NewFilter returns an empty filter of T. It is core.New for model queries;
// the package-level New installs the package, see [New].
func NewFilter[T any]() *Filter[T] { return core.New[*model.Builder[T]]() }

// Helpers of the core module.
var (
	// NewInput returns an empty input.
	NewInput = core.NewInput
	// InputFromMap returns an input with the pairs of a map, in key order.
	InputFromMap = core.InputFromMap
	// InputFromValues returns an input from a query string such as r.URL.Query().
	InputFromValues = core.InputFromValues
	// DefaultInclude is the default rule for what counts as filter input.
	DefaultInclude = core.DefaultInclude
	// String converts an input value to text.
	String = core.String
	// Int converts an input value to an integer.
	Int = core.Int
	// Float converts an input value to a float.
	Float = core.Float
	// Bool converts an input value to a boolean.
	Bool = core.Bool
	// Strings converts an input value to a list of text.
	Strings = core.Strings
)

// ErrNotFilterable means the model has no ModelFilter method.
var ErrNotFilterable = errors.New("modelfilter: the model has no ModelFilter method")

// Filterable is implemented, on the pointer receiver, by models that have a
// filter. It is the counterpart of the PHP Filterable trait's modelFilter().
type Filterable[T any] interface {
	// ModelFilter returns the filter of the model.
	ModelFilter() *Filter[T]
}

// Of filters the model T with its own filter (User::filter($input)).
func Of[T any](input *Input) (*Filtered[T], error) {
	var zero T
	filterable, ok := any(&zero).(Filterable[T])
	if !ok {
		return nil, ErrNotFilterable
	}
	return Using(filterable.ModelFilter(), input), nil
}

// Using filters the model T with the given filter, on a new query
// (User::filter($input, AdminFilter::class), the dynamic filters).
func Using[T any](filter *Filter[T], input *Input) *Filtered[T] {
	return ApplyTo(model.Query[T](), filter, input)
}

// ApplyTo filters an existing query, to combine a filter with other clauses.
func ApplyTo[T any](query *model.Builder[T], filter *Filter[T], input *Input) *Filtered[T] {
	applied := filter.Handle(query, input)
	return &Filtered[T]{Query: applied.Query, Input: applied.Input}
}

// Filtered is a filtered query with the input that was used.
type Filtered[T any] struct {
	// Query is the filtered query. Replace it to add clauses.
	Query *model.Builder[T]
	// Input is the input that was used: without empty values and without
	// values a setup pushed ($filtered in the PHP package).
	Input *Input
}

// Scope changes the query, for example to add an order, and returns f.
func (f *Filtered[T]) Scope(clauses func(*model.Builder[T]) *model.Builder[T]) *Filtered[T] {
	f.Query = clauses(f.Query)
	return f
}

// Get runs the query and returns the models.
func (f *Filtered[T]) Get(ctx context.Context) ([]T, error) { return f.Query.Get(ctx) }

// First runs the query and returns the first model.
func (f *Filtered[T]) First(ctx context.Context) (T, error) { return f.Query.First(ctx) }

// page fills in the page size from the configuration when it is below 1
// (PHP's `$perPage ?: config('eloquentfilter.paginate_limit')`).
func page(ctx context.Context, p pagination.Page) pagination.Page {
	if p.Size < 1 {
		p.Size = ConfigFrom(ctx).PaginateLimit
	}
	return p
}

// PaginateFilter paginates the query with the filters appended to the page
// links (paginateFilter). A page size below 1 uses PaginateLimit of the
// configuration (15 by default).
func (f *Filtered[T]) PaginateFilter(ctx context.Context, p pagination.Page) (*pagination.Paginator[T], error) {
	result, err := f.Query.Paginate(ctx, page(ctx, p))
	if err != nil {
		return nil, err
	}
	return result.Appends(f.Input.QueryValues()), nil
}

// SimplePaginateFilter paginates without counting every row, with the filters
// appended to the page links (simplePaginateFilter).
func (f *Filtered[T]) SimplePaginateFilter(ctx context.Context, p pagination.Page) (*pagination.SimplePaginator[T], error) {
	result, err := f.Query.SimplePaginate(ctx, page(ctx, p))
	if err != nil {
		return nil, err
	}
	return result.Appends(f.Input.QueryValues()), nil
}

// WhereLike adds column LIKE %value% (the PHP whereLike scope). The value is
// not escaped: % and _ in it are wildcards, as in the PHP package, because the
// framework's LIKE has no escape clause.
func WhereLike[T any](q *model.Builder[T], column, value string) *model.Builder[T] {
	return q.WhereLike(column, "%"+value+"%", false)
}

// WhereBeginsWith adds column LIKE value% (whereBeginsWith).
func WhereBeginsWith[T any](q *model.Builder[T], column, value string) *model.Builder[T] {
	return q.WhereLike(column, value+"%", false)
}

// WhereEndsWith adds column LIKE %value (whereEndsWith).
func WhereEndsWith[T any](q *model.Builder[T], column, value string) *model.Builder[T] {
	return q.WhereLike(column, "%"+value, false)
}
