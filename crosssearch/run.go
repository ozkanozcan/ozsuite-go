package crosssearch

import (
	"context"
	"database/sql"
	"fmt"
)

// Querier runs a query; *sql.DB, *sql.Tx and *sql.Conn are Queriers.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Hit is one search result: which model, and the key of the row.
type Hit struct {
	// Source is the position of the model in the order it was added.
	Source int
	// Type is the Name of the model.
	Type string
	// Key is the primary key as the driver returns it (text columns as
	// string).
	Key any
	// Sort is the value of the order column.
	Sort any
}

// Page is one page of hits.
type Page struct {
	// Hits are the hits of this page.
	Hits []Hit
	// Total is the number of hits of all pages. It is 0 for SimplePaginate.
	Total int
	// PerPage is the page size.
	PerPage int
	// CurrentPage is the 1-based page number.
	CurrentPage int
	// LastPage is the last page number (0 for SimplePaginate).
	LastPage int
	// HasMore reports whether a next page exists.
	HasMore bool
	// Simple is true for SimplePaginate, where Total and LastPage are unknown.
	Simple bool
}

func plain(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}

func (s *Searcher) hits(ctx context.Context, q Querier, terms string, limit, offset int) ([]Hit, error) {
	sqlText, args, relevance, err := s.rowsQuery(terms, limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("crosssearch: %w", err)
	}
	defer rows.Close()
	var out []Hit
	for rows.Next() {
		var source, model int
		var key, sort, count any
		dest := []any{&source, &key, &sort, &model}
		if relevance {
			dest = append(dest, &count)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("crosssearch: %w", err)
		}
		if source < 0 || source >= len(s.sources) {
			return nil, fmt.Errorf("crosssearch: unexpected source %d", source)
		}
		out = append(out, Hit{Source: source, Type: s.sources[source].name(), Key: plain(key), Sort: plain(sort)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("crosssearch: %w", err)
	}
	return out, nil
}

// Search runs the search and returns the hits: all of them, or the current
// page's when Paginate or SimplePaginate was called.
func (s *Searcher) Search(ctx context.Context, q Querier, terms string) ([]Hit, error) {
	limit, offset := s.window()
	hits, err := s.hits(ctx, q, terms, limit, offset)
	if err != nil {
		return nil, err
	}
	if s.simple && len(hits) > s.perPage {
		hits = hits[:s.perPage]
	}
	return hits, nil
}

// SearchPage runs the search as a page. Without Paginate everything is one
// page.
func (s *Searcher) SearchPage(ctx context.Context, q Querier, terms string) (Page, error) {
	limit, offset := s.window()
	hits, err := s.hits(ctx, q, terms, limit, offset)
	if err != nil {
		return Page{}, err
	}
	if !s.paginated {
		return Page{Hits: hits, Total: len(hits), PerPage: len(hits), CurrentPage: 1, LastPage: 1}, nil
	}
	page := Page{PerPage: s.perPage, CurrentPage: s.page, Simple: s.simple}
	if s.simple {
		if len(hits) > s.perPage {
			hits, page.HasMore = hits[:s.perPage], true
		}
		page.Hits = hits
		return page, nil
	}
	page.Hits = hits
	if page.Total, err = s.Count(ctx, q, terms); err != nil {
		return Page{}, err
	}
	page.LastPage = max(1, (page.Total+s.perPage-1)/s.perPage)
	page.HasMore = s.page < page.LastPage
	return page, nil
}

// Count returns the number of hits of all models, ignoring pagination.
func (s *Searcher) Count(ctx context.Context, q Querier, terms string) (int, error) {
	sqlText, args, err := s.countQuery(terms, false)
	if err != nil {
		return 0, err
	}
	rows, err := q.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return 0, fmt.Errorf("crosssearch: %w", err)
	}
	defer rows.Close()
	var n int
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, fmt.Errorf("crosssearch: %w", err)
		}
	}
	return n, rows.Err()
}

// CountBySource returns the number of hits per model, keyed by the model's
// Name. Models without a hit are present with 0.
func (s *Searcher) CountBySource(ctx context.Context, q Querier, terms string) (map[string]int, error) {
	sqlText, args, err := s.countQuery(terms, true)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("crosssearch: %w", err)
	}
	defer rows.Close()
	out := make(map[string]int, len(s.sources))
	for _, src := range s.sources {
		out[src.name()] = 0
	}
	for rows.Next() {
		var source, n int
		if err := rows.Scan(&source, &n); err != nil {
			return nil, fmt.Errorf("crosssearch: %w", err)
		}
		if source >= 0 && source < len(s.sources) {
			out[s.sources[source].name()] += n
		}
	}
	return out, rows.Err()
}
