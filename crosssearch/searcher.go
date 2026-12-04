// Package crosssearch searches several tables (models) at once and returns
// one combined, sorted and paginated list of hits. Each model brings its own
// columns, scope, order column and relations; the terms are matched with
// LIKE (with begin and end wildcards, exact, ignoring case, sounding alike)
// or with full-text search, and the results can be ordered by the order
// column, by model or by relevance.
//
// It is the Go counterpart of protonemedia/laravel-cross-eloquent-search for
// PHP Laravel (see NOTICE for the original license). This is a community
// package, not an official Laravel package.
//
// The package uses only the standard library. It compiles one UNION query
// over the sources for SQLite, MySQL/MariaDB or PostgreSQL and runs it over
// database/sql, returning Hits (which model, which key). Loading the models
// for the hits is up to the caller: the adapter module
// github.com/ozkanozcan/ozsuite-go/laravelgo/crosssearch does it for Laravel
// Go models, including scopes and relations.
//
//	s := crosssearch.New(crosssearch.SQLite).
//		Add(crosssearch.Source{Table: "posts", Columns: []string{"title", "body"}}).
//		Add(crosssearch.Source{Table: "videos", Columns: []string{"title"}}).
//		OrderByRelevance().
//		Paginate(15, 1)
//	page, err := s.SearchPage(ctx, db, "laravel eloquent")
package crosssearch

// Searcher is a search over several sources. Its methods change it and return
// it, so calls chain; use Clone to branch a configuration. It is not safe for
// concurrent changes.
type Searcher struct {
	dialect   Dialect
	opts      Options
	sources   []Source
	perPage   int
	page      int
	paginated bool
	simple    bool
}

// New returns a Searcher for dialect with DefaultOptions.
func New(dialect Dialect) *Searcher {
	return &Searcher{dialect: dialect, opts: DefaultOptions()}
}

// NewWithOptions returns a Searcher with the given options.
func NewWithOptions(dialect Dialect, opts Options) *Searcher {
	return &Searcher{dialect: dialect, opts: opts}
}

// Clone returns an independent copy.
func (s *Searcher) Clone() *Searcher {
	c := *s
	c.sources = append([]Source(nil), s.sources...)
	c.opts.OrderByModel = append([]string(nil), s.opts.OrderByModel...)
	return &c
}

// Dialect returns the SQL dialect.
func (s *Searcher) Dialect() Dialect { return s.dialect }

// Options returns the current options.
func (s *Searcher) Options() Options { return s.opts }

// Sources returns the sources added so far, in order.
func (s *Searcher) Sources() []Source { return append([]Source(nil), s.sources...) }

// Add adds a model to search through.
func (s *Searcher) Add(src Source) *Searcher {
	s.sources = append(s.sources, src)
	return s
}

// AddFullText adds a model searched with the database's full-text search.
func (s *Searcher) AddFullText(src Source, opts FullTextOptions) *Searcher {
	src.FullText = &opts
	return s.Add(src)
}

// AddMany adds several models.
func (s *Searcher) AddMany(sources ...Source) *Searcher {
	s.sources = append(s.sources, sources...)
	return s
}

// OrderBy sets the order column of the model added last.
func (s *Searcher) OrderBy(column string) *Searcher {
	if n := len(s.sources); n > 0 {
		s.sources[n-1].OrderColumn = column
	}
	return s
}

// OrderByAsc sorts the results ascending.
func (s *Searcher) OrderByAsc() *Searcher { s.opts.Order = OrderAsc; return s }

// OrderByDesc sorts the results descending.
func (s *Searcher) OrderByDesc() *Searcher { s.opts.Order = OrderDesc; return s }

// OrderByRelevance sorts the results by relevance.
func (s *Searcher) OrderByRelevance() *Searcher { s.opts.Order = OrderRelevance; return s }

// OrderByModel sorts the results by the position of their model's name in
// names first.
func (s *Searcher) OrderByModel(names ...string) *Searcher {
	s.opts.OrderByModel = append([]string(nil), names...)
	return s
}

// DontParseTerm disables splitting the input into terms.
func (s *Searcher) DontParseTerm() *Searcher { s.opts.DontParseTerm = true; return s }

// IgnoreCase compares case-insensitively.
func (s *Searcher) IgnoreCase(state bool) *Searcher { s.opts.IgnoreCase = state; return s }

// BeginWithWildcard puts a wildcard before every term.
func (s *Searcher) BeginWithWildcard(state bool) *Searcher { s.opts.BeginWildcard = state; return s }

// EndWithWildcard puts a wildcard after every term.
func (s *Searcher) EndWithWildcard(state bool) *Searcher { s.opts.EndWildcard = state; return s }

// EscapeLike treats % and _ in terms as plain characters.
func (s *Searcher) EscapeLike(state bool) *Searcher { s.opts.EscapeLike = state; return s }

// ExactMatch makes every term an exact match.
func (s *Searcher) ExactMatch() *Searcher {
	s.opts.Match = MatchExact
	s.opts.BeginWildcard, s.opts.EndWildcard = false, false
	return s
}

// SoundsLike matches terms that sound alike instead of LIKE.
func (s *Searcher) SoundsLike(state bool) *Searcher {
	if state {
		s.opts.Match = MatchSounds
	} else {
		s.opts.Match = MatchLike
	}
	return s
}

// KeyCast casts the key columns to an SQL type.
func (s *Searcher) KeyCast(sqlType string) *Searcher { s.opts.KeyCast = sqlType; return s }

// OrderCast casts the order columns to an SQL type.
func (s *Searcher) OrderCast(sqlType string) *Searcher { s.opts.OrderCast = sqlType; return s }

// Paginate returns one page of perPage hits at a time, with a total count.
// Values below 1 are 1.
func (s *Searcher) Paginate(perPage, page int) *Searcher {
	s.perPage, s.page, s.paginated, s.simple = max(perPage, 1), max(page, 1), true, false
	return s
}

// SimplePaginate is like Paginate without the total count: it only learns
// whether a next page exists.
func (s *Searcher) SimplePaginate(perPage, page int) *Searcher {
	s.Paginate(perPage, page)
	s.simple = true
	return s
}

// ParseTerms is the package function of the same name, for the Searcher's
// settings: it returns the terms input is split into.
func (s *Searcher) ParseTerms(input string) []string {
	if s.opts.DontParseTerm {
		if input == "" {
			return nil
		}
		return []string{input}
	}
	return ParseTerms(input)
}

// SQL returns the query Search runs for terms and its arguments, with ?
// placeholders on SQLite and MySQL and $1, $2 on PostgreSQL, for logging and
// tests.
func (s *Searcher) SQL(terms string) (string, []any, error) {
	limit, offset := s.window()
	sql, args, _, err := s.rowsQuery(terms, limit, offset)
	return sql, args, err
}

func (s *Searcher) window() (limit, offset int) {
	if !s.paginated {
		return 0, 0
	}
	limit = s.perPage
	if s.simple {
		limit++
	}
	return limit, (s.page - 1) * s.perPage
}
