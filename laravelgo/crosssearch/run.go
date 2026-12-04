package crosssearch

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/crosssearch"
	"go.laravel.com/db"
	"go.laravel.com/pagination"
)

// hitRow is a row of the combined query.
type hitRow struct {
	Source int `db:"cs_source"`
	Key    any `db:"cs_key"`
}

// options merges the application defaults with what the search set.
func (s *Search) options(ctx context.Context) Options {
	cfg := configFrom(ctx)
	o := Options{
		BeginWildcard: cfg.BeginWildcard,
		EndWildcard:   cfg.EndWildcard,
		IgnoreCase:    cfg.IgnoreCase,
		EscapeLike:    cfg.EscapeLike,
		DontParseTerm: !cfg.ParseTerms,
		Match:         s.match,
		Order:         s.order,
		OrderByModel:  s.orderByModel,
		KeyCast:       s.keyCast,
		OrderCast:     s.orderCast,
	}
	if s.begin != nil {
		o.BeginWildcard = *s.begin
	}
	if s.end != nil {
		o.EndWildcard = *s.end
	}
	if s.ignoreCase != nil {
		o.IgnoreCase = *s.ignoreCase
	}
	if s.escape != nil {
		o.EscapeLike = *s.escape
	}
	if s.noParse != nil {
		o.DontParseTerm = *s.noParse
	}
	// OrderByModel lists type names; sources without a listed name come last.
	return o
}

// dialectOf returns the dialect of the connection the search runs on.
func (s *Search) dialectOf(ctx context.Context) (d Dialect, err error) {
	conn := s.conn
	if conn == nil {
		defer func() {
			if recover() != nil {
				err = fmt.Errorf("crosssearch: no database connection on the context: %w", core.ErrUnsupportedDriver)
			}
		}()
		conn = db.From(ctx)
	}
	switch conn.Dialect() {
	case db.SQLite:
		return core.SQLite, nil
	case db.MySQL, db.MariaDB:
		return core.MySQL, nil
	case db.Postgres:
		return core.Postgres, nil
	}
	return 0, fmt.Errorf("%w [%s]", core.ErrUnsupportedDriver, conn.Dialect())
}

// prepare builds the plan of one run.
func (s *Search) prepare(ctx context.Context, terms string, withRelevance bool) (*plan, error) {
	if len(s.sources) == 0 {
		return nil, ErrNoSources
	}
	d, err := s.dialectOf(ctx)
	if err != nil {
		return nil, err
	}
	opts := s.options(ctx)
	prep, err := opts.Prepare(d, terms)
	if err != nil {
		return nil, err
	}
	return &plan{
		dialect:   d,
		opts:      opts,
		prep:      prep,
		relevance: withRelevance && opts.Order == OrderRelevance && !prep.Empty(),
	}, nil
}

// union builds the combined query over all sources.
func (s *Search) union(pl *plan) (*db.Query, error) {
	var first *db.Query
	for i, src := range s.sources {
		q, err := src.build(s.conn, pl, i)
		if err != nil {
			return nil, err
		}
		if first == nil {
			first = q
		} else {
			first = first.UnionAll(q)
		}
	}
	return first, nil
}

// outer wraps the union in the ordered query hits are read from.
func (s *Search) outer(pl *plan, union *db.Query, ordered bool) *db.Query {
	q := db.TableSub(union, core.UnionAlias)
	if ordered {
		q = q.OrderByRaw(pl.opts.OrderBySQL(pl.dialect, pl.relevance))
	}
	if s.conn != nil {
		q = q.On(s.conn)
	}
	return q
}

func (s *Search) hitsQuery(ctx context.Context, terms string) (*db.Query, *plan, error) {
	pl, err := s.prepare(ctx, terms, true)
	if err != nil {
		return nil, nil, err
	}
	u, err := s.union(pl)
	if err != nil {
		return nil, nil, err
	}
	return s.outer(pl, u, true).Select(core.ColumnSource, core.ColumnKey), pl, nil
}

// hydrate loads the models of rows, in the order of the rows. A row whose
// model no longer exists is skipped.
func (s *Search) hydrate(ctx context.Context, rows []hitRow) ([]Result, error) {
	keys := make(map[int][]any)
	for _, r := range rows {
		if r.Source < 0 || r.Source >= len(s.sources) {
			return nil, fmt.Errorf("crosssearch: unexpected source %d", r.Source)
		}
		keys[r.Source] = append(keys[r.Source], r.Key)
	}
	loaded := make(map[int]map[string]any, len(keys))
	for i, ks := range keys {
		models, err := s.sources[i].load(ctx, s.conn, ks)
		if err != nil {
			return nil, err
		}
		loaded[i] = models
	}
	results := make([]Result, 0, len(rows))
	for _, r := range rows {
		m, ok := loaded[r.Source][keyString(r.Key)]
		if !ok {
			continue
		}
		results = append(results, Result{Source: r.Source, Type: s.sources[r.Source].name, Key: r.Key, Model: m})
	}
	return results, nil
}

func (s *Search) fetch(ctx context.Context, q *db.Query) ([]Result, error) {
	rows, err := q.Get[hitRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("crosssearch: %w", err)
	}
	return s.hydrate(ctx, rows)
}

// Search runs the search and returns every matching model, combined from all
// queries and sorted. Empty terms match every row of every query.
func (s *Search) Search(ctx context.Context, terms string) ([]Result, error) {
	q, _, err := s.hitsQuery(ctx, terms)
	if err != nil {
		return nil, err
	}
	return s.fetch(ctx, q)
}

func (s *Search) pageOf(ctx context.Context, page pagination.Page) pagination.Page {
	if page.Size < 1 {
		page.Size = configFrom(ctx).PerPage
	}
	return page
}

// Paginate runs the search and returns one page of models with the total
// count. Build the page with r.Page(15) in a handler, or pagination.Page{}
// elsewhere; a page without a size uses CROSS_SEARCH_PER_PAGE. Call
// WithQueryString on the paginator to keep the search term in the links.
func (s *Search) Paginate(ctx context.Context, page pagination.Page, terms string) (*pagination.Paginator[Result], error) {
	q, _, err := s.hitsQuery(ctx, terms)
	if err != nil {
		return nil, err
	}
	return q.PaginateFunc(ctx, s.pageOf(ctx, page), func(ctx context.Context, q *db.Query) ([]Result, error) {
		return s.fetch(ctx, q)
	})
}

// SimplePaginate is like Paginate without the total count: it only learns
// whether a next page exists.
func (s *Search) SimplePaginate(ctx context.Context, page pagination.Page, terms string) (*pagination.SimplePaginator[Result], error) {
	q, _, err := s.hitsQuery(ctx, terms)
	if err != nil {
		return nil, err
	}
	return q.SimplePaginateFunc(ctx, s.pageOf(ctx, page), func(ctx context.Context, q *db.Query) ([]Result, error) {
		return s.fetch(ctx, q)
	})
}

// Count returns the number of matching rows over all queries.
func (s *Search) Count(ctx context.Context, terms string) (int, error) {
	pl, err := s.prepare(ctx, terms, false)
	if err != nil {
		return 0, err
	}
	u, err := s.union(pl)
	if err != nil {
		return 0, err
	}
	n, err := s.outer(pl, u, false).Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("crosssearch: %w", err)
	}
	return n, nil
}

// CountBySource returns the number of matching rows per model type name.
// Types without a match are present with 0.
func (s *Search) CountBySource(ctx context.Context, terms string) (map[string]int, error) {
	pl, err := s.prepare(ctx, terms, false)
	if err != nil {
		return nil, err
	}
	u, err := s.union(pl)
	if err != nil {
		return nil, err
	}
	type row struct {
		Source int `db:"cs_source"`
		Total  int `db:"total"`
	}
	q := s.outer(pl, u, false).
		Select(core.ColumnSource).
		SelectRaw("COUNT(*) AS " + quoteName(pl.dialect, "total")).
		GroupBy(core.ColumnSource)
	rows, err := q.Get[row](ctx)
	if err != nil {
		return nil, fmt.Errorf("crosssearch: %w", err)
	}
	out := make(map[string]int, len(s.sources))
	for _, src := range s.sources {
		out[src.name] = 0
	}
	for _, r := range rows {
		if r.Source >= 0 && r.Source < len(s.sources) {
			out[s.sources[r.Source].name] += r.Total
		}
	}
	return out, nil
}

// ToSQL returns the query Search runs for terms and its arguments, for
// logging and tests. Models are loaded by further queries.
func (s *Search) ToSQL(ctx context.Context, terms string) (string, []any, error) {
	q, _, err := s.hitsQuery(ctx, terms)
	if err != nil {
		return "", nil, err
	}
	return q.ToSQL(ctx)
}
