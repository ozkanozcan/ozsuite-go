package crosssearch

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/crosssearch"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Search is a search over several model queries. Its methods change it and
// return it, so calls chain; it is the counterpart of PHP's Searcher. Start
// with [NewSearch], or with [Add] and [AddFullText]. It is not safe for
// concurrent changes; [Search.Clone] makes an independent copy.
type Search struct {
	sources []*source

	match        Match
	order        Order
	orderByModel []string
	keyCast      string
	orderCast    string
	conn         *db.DB

	begin, end, ignoreCase, escape, noParse *bool
}

// NewSearch returns an empty search.
func NewSearch() *Search { return &Search{} }

// Add starts a search with a model query, see [Search.Add].
func Add[M any](b *model.Builder[M], columns ...string) *Search {
	return NewSearch().Add(b, columns...)
}

// AddFullText starts a search with a model query that is searched with
// full-text search, see [Search.AddFullText].
func AddFullText[M any](b *model.Builder[M], columns []string, opts FullTextOptions) *Search {
	return NewSearch().AddFullText(b, columns, opts)
}

// Clone returns an independent copy of the search.
func (s *Search) Clone() *Search {
	c := *s
	c.sources = make([]*source, len(s.sources))
	for i, src := range s.sources {
		cp := *src
		c.sources[i] = &cp
	}
	c.orderByModel = append([]string(nil), s.orderByModel...)
	return &c
}

// Add adds a model query to search through. The query keeps its scopes (a
// WhereEq, soft-delete conditions) and its eager loads, which also apply to
// the loaded models. A column such as "comments.body" searches the body of
// the model's comments relation ("comments.user.name" goes through two
// relations). Columns are not qualified by the table: if the query has
// joins, set the table with [Source.WithTable] by adding it through [Of].
//
// The models are sorted by their updated_at column when they have one, else
// by their key; change it with [Search.OrderBy].
func (s *Search) Add[M any](b *model.Builder[M], columns ...string) *Search {
	s.sources = append(s.sources, newSource(b, columns, nil))
	return s
}

// AddFullText adds a model query searched with full-text search over columns:
// MATCH ... AGAINST on MySQL, to_tsvector on PostgreSQL and a LIKE based
// simulation on SQLite. Columns of relations are not supported for full-text
// search.
func (s *Search) AddFullText[M any](b *model.Builder[M], columns []string, opts FullTextOptions) *Search {
	s.sources = append(s.sources, newSource(b, columns, &opts))
	return s
}

// AddMany adds models built with [Of] and [FullTextOf], the counterpart of
// PHP's addMany.
func (s *Search) AddMany(sources ...Source) *Search {
	for _, src := range sources {
		if src.s != nil {
			s.sources = append(s.sources, src.s)
		}
	}
	return s
}

// OrderBy sets the order column of the model added last.
func (s *Search) OrderBy(column string) *Search {
	if n := len(s.sources); n > 0 {
		s.sources[n-1].orderColumn = column
	}
	return s
}

// OrderByAsc sorts the results ascending by each model's order column.
func (s *Search) OrderByAsc() *Search { s.order = OrderAsc; return s }

// OrderByDesc sorts the results descending.
func (s *Search) OrderByDesc() *Search { s.order = OrderDesc; return s }

// OrderByRelevance sorts the results by how often the terms occur in the
// searched columns. It does not work with columns of relations, and the
// searched columns must hold text.
func (s *Search) OrderByRelevance() *Search { s.order = OrderRelevance; return s }

// OrderByModel sorts the results first by the position of their model's type
// name (see [TypeName]) in names; models that are not listed come last.
func (s *Search) OrderByModel(names ...string) *Search {
	s.orderByModel = append([]string(nil), names...)
	return s
}

// DontParseTerm keeps the whole input as one term.
func (s *Search) DontParseTerm() *Search { t := true; s.noParse = &t; return s }

// IgnoreCase compares case-insensitively.
func (s *Search) IgnoreCase(state bool) *Search { s.ignoreCase = &state; return s }

// BeginWithWildcard puts a wildcard before every term.
func (s *Search) BeginWithWildcard(state bool) *Search { s.begin = &state; return s }

// EndWithWildcard puts a wildcard after every term.
func (s *Search) EndWithWildcard(state bool) *Search { s.end = &state; return s }

// EscapeLike treats % and _ in terms as plain characters.
func (s *Search) EscapeLike(state bool) *Search { s.escape = &state; return s }

// ExactMatch makes every term an exact match.
func (s *Search) ExactMatch() *Search {
	f := false
	s.match, s.begin, s.end = MatchExact, &f, &f
	return s
}

// SoundsLike matches terms that sound alike instead of LIKE: SOUNDS LIKE on
// MySQL, similarity() on PostgreSQL (extension pg_trgm), phonetic patterns on
// SQLite.
func (s *Search) SoundsLike(state bool) *Search {
	if state {
		s.match = MatchSounds
	} else {
		s.match = MatchLike
	}
	return s
}

// KeyCast casts the key columns to an SQL type, for models whose keys have
// different types on PostgreSQL. The hits' keys then come back in that type.
func (s *Search) KeyCast(sqlType string) *Search { s.keyCast = sqlType; return s }

// OrderCast casts the order columns to an SQL type (text on PostgreSQL by
// default).
func (s *Search) OrderCast(sqlType string) *Search { s.orderCast = sqlType; return s }

// On runs the search on conn instead of the connection the context carries.
func (s *Search) On(conn *db.DB) *Search { s.conn = conn; return s }

// ParseTerms returns the terms input is split into, with the search's
// settings.
func (s *Search) ParseTerms(input string) []string {
	if s.noParse != nil && *s.noParse {
		if input == "" {
			return nil
		}
		return []string{input}
	}
	return core.ParseTerms(input)
}

// Result is one search result: the model and which query it came from.
type Result struct {
	// Source is the position of the query in the order it was added.
	Source int
	// Type is the model's type name: its SearchType method, or the Go type
	// name, such as "Post". It is what PHP's includeModelType adds.
	Type string
	// Key is the model's primary key.
	Key any
	// Model is the loaded model, a value of the type the query was added
	// with. Use [As] to get it typed.
	Model any
}

// As returns the model of r as an M, and false when r holds another type.
func As[M any](r Result) (M, bool) {
	m, ok := r.Model.(M)
	return m, ok
}

// Models returns the models of results that are an M, in order.
func Models[M any](results []Result) []M {
	var out []M
	for _, r := range results {
		if m, ok := As[M](r); ok {
			out = append(out, m)
		}
	}
	return out
}

// TypeName returns the type name Results of M carry: M's SearchType method
// when it has one, else the Go type name.
func TypeName[M any]() string {
	t := reflect.TypeFor[M]()
	if v, ok := reflect.New(t).Interface().(interface{ SearchType() string }); ok {
		return v.SearchType()
	}
	if v, ok := reflect.New(t).Elem().Interface().(interface{ SearchType() string }); ok {
		return v.SearchType()
	}
	return t.Name()
}

// Source is a model query with its columns, for [Search.AddMany].
type Source struct{ s *source }

// Of returns a Source for a model query searched with LIKE, as
// [Search.Add] takes it.
func Of[M any](b *model.Builder[M], columns ...string) Source {
	return Source{newSource(b, columns, nil)}
}

// FullTextOf returns a Source for a model query searched with full-text
// search.
func FullTextOf[M any](b *model.Builder[M], columns []string, opts FullTextOptions) Source {
	return Source{newSource(b, columns, &opts)}
}

// OrderBy sets the order column of the model.
func (s Source) OrderBy(column string) Source {
	if s.s != nil {
		s.s.orderColumn = column
	}
	return s
}

// Named sets the type name of the model's results.
func (s Source) Named(name string) Source {
	if s.s != nil {
		s.s.name = name
	}
	return s
}

// WithTable qualifies the model's own columns, key and order column by table,
// for queries with joins.
func (s Source) WithTable(table string) Source {
	if s.s != nil {
		s.s.table = table
	}
	return s
}

// source is a model query with its columns, with the generic parts erased.
type source struct {
	name        string
	table       string
	keyColumn   string
	orderColumn string
	columns     []string
	fullText    *FullTextOptions

	build func(conn *db.DB, pl *plan, index int) (*db.Query, error)
	load  func(ctx context.Context, conn *db.DB, keys []any) (map[string]any, error)
}

// plan is what one run of the search shares between the queries.
type plan struct {
	dialect Dialect
	opts    Options
	prep    *core.Prepared
	// relevance is true when the relevance column is selected.
	relevance bool
}

func columnOf(f reflect.StructField) string {
	if name, _, _ := strings.Cut(f.Tag.Get("db"), ","); name != "" && name != "-" {
		return name
	}
	return strings.ToLower(f.Name)
}

// keyAndOrder returns the key column of M, the key field's index path, and
// updated_at when M has such a field.
func keyAndOrder[M any]() (key string, index []int, order string) {
	t := reflect.TypeFor[M]()
	field, err := model.KeyField(t)
	if err != nil {
		return "id", nil, "id"
	}
	key, index = columnOf(field), field.Index
	order = key
	for i := range t.NumField() {
		f := t.Field(i)
		if f.IsExported() && (columnOf(f) == "updated_at" || f.Name == "UpdatedAt") {
			order = "updated_at"
		}
	}
	return key, index, order
}

func keyString(v any) string {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case driver.Valuer:
		if c, err := x.Value(); err == nil {
			return keyString(c)
		}
	}
	return fmt.Sprint(v)
}

func newSource[M any](b *model.Builder[M], columns []string, ft *FullTextOptions) *source {
	key, index, order := keyAndOrder[M]()
	src := &source{
		name:        TypeName[M](),
		keyColumn:   key,
		orderColumn: order,
		columns:     append([]string(nil), columns...),
		fullText:    ft,
	}
	withConn := func(conn *db.DB) *model.Builder[M] {
		if conn != nil {
			return b.On(conn)
		}
		return b
	}
	src.build = func(conn *db.DB, pl *plan, i int) (q *db.Query, err error) {
		defer func() {
			if r := recover(); r != nil {
				q, err = nil, fmt.Errorf("crosssearch: %s: %v", src.name, r)
			}
		}()
		qb, err := restrict(withConn(conn), src, pl)
		if err != nil {
			return nil, err
		}
		return src.selectList(qb.Select(), pl, i)
	}
	src.load = func(ctx context.Context, conn *db.DB, keys []any) (map[string]any, error) {
		models, err := withConn(conn).WhereIn(src.keyColumn, keys).Get(ctx)
		if err != nil {
			return nil, fmt.Errorf("crosssearch: %w", err)
		}
		out := make(map[string]any, len(models))
		for _, m := range models {
			out[keyString(reflect.ValueOf(m).FieldByIndex(index).Interface())] = m
		}
		return out, nil
	}
	return src
}

func (src *source) qualify(column string) string {
	if src.table != "" {
		return src.table + "." + column
	}
	return column
}

// selectList turns a model query into one branch of the union: the source
// position, key, sort value, model order position and, when ordering by
// relevance, the term count.
func (src *source) selectList(q *db.Query, pl *plan, index int) (*db.Query, error) {
	d := pl.dialect
	quote := func(name string) string { return quoteName(d, name) }
	key := pl.opts.KeyExpr(quote(src.qualify(src.keyColumn)))
	sort := pl.opts.OrderExpr(d, quote(src.qualify(src.orderColumn)))
	q = q.Reselect().Reorder().
		SelectRaw(fmt.Sprintf("%d AS %s", index, quote(core.ColumnSource))).
		SelectRaw(key + " AS " + quote(core.ColumnKey)).
		SelectRaw(sort + " AS " + quote(core.ColumnSort)).
		SelectRaw(fmt.Sprintf("%d AS %s", pl.opts.ModelPosition(src.name), quote(core.ColumnModel)))
	if pl.relevance {
		for _, c := range src.columns {
			if strings.Contains(c, ".") {
				return nil, fmt.Errorf("%w [%s]", ErrRelevanceRelation, src.name)
			}
		}
		columns := make([]string, len(src.columns))
		for i, c := range src.columns {
			columns[i] = src.qualify(c)
		}
		f, _, err := pl.prep.Relevance(columns)
		if err != nil {
			return nil, err
		}
		q = q.SelectRaw(f.SQL+" AS "+quote(core.ColumnTerms), f.Args...)
	}
	return q, nil
}

func quoteName(d Dialect, name string) string {
	q, _ := d.Quote(name)
	return q
}

// restrict adds the search condition of src to b: the columns of the model
// itself through raw conditions, the columns of relations through the
// framework's relation filters.
func restrict[M any](b *model.Builder[M], src *source, pl *plan) (*model.Builder[M], error) {
	if pl.prep.Empty() {
		return b, nil
	}
	if len(src.columns) == 0 {
		return nil, fmt.Errorf("%w [%s]", ErrNoColumns, src.name)
	}
	var direct []string
	type relColumn struct{ relation, column string }
	var related []relColumn
	for _, c := range src.columns {
		if i := strings.LastIndex(c, "."); i >= 0 {
			related = append(related, relColumn{c[:i], c[i+1:]})
		} else {
			direct = append(direct, src.qualify(c))
		}
	}

	var frags []core.Fragment
	if src.fullText != nil {
		if len(related) > 0 {
			return nil, fmt.Errorf("%w: full-text search through a relation (%s.%s) is not available, search the related model on its own", ErrUnsupported, related[0].relation, related[0].column)
		}
		f, ok, err := pl.prep.FullText(direct, *src.fullText)
		if err != nil {
			return nil, err
		}
		if ok {
			frags = append(frags, f)
		}
	} else {
		for _, c := range direct {
			f, ok, err := pl.prep.Condition(c)
			if err != nil {
				return nil, err
			}
			if ok {
				frags = append(frags, f)
			}
		}
	}

	type relFilter struct {
		relation, column, op string
		value                any
	}
	var filters []relFilter
	if len(related) > 0 {
		o := pl.opts
		switch {
		case o.Match == MatchSounds:
			return nil, fmt.Errorf("%w: sounds-like search through a relation", ErrUnsupported)
		case o.EscapeLike:
			return nil, fmt.Errorf("%w: EscapeLike through a relation", ErrUnsupported)
		case o.IgnoreCase && pl.dialect == core.Postgres:
			return nil, fmt.Errorf("%w: IgnoreCase through a relation on PostgreSQL, whose LIKE is case-sensitive", ErrUnsupported)
		case o.IgnoreCase && o.Match == MatchExact:
			return nil, fmt.Errorf("%w: IgnoreCase with ExactMatch through a relation", ErrUnsupported)
		}
		for _, rc := range related {
			if !core.IsIdentifierPath(rc.relation) || strings.Contains(rc.column, ".") {
				return nil, fmt.Errorf("%w [%s.%s]", ErrInvalidIdentifier, rc.relation, rc.column)
			}
			for _, w := range pl.prep.Words() {
				op, value := "like", w
				if o.Match == MatchExact {
					op = "="
				} else {
					if o.BeginWildcard {
						value = "%" + value
					}
					if o.EndWildcard {
						value += "%"
					}
				}
				filters = append(filters, relFilter{rc.relation, rc.column, op, value})
			}
		}
	}
	if len(frags) == 0 && len(filters) == 0 {
		return b, nil
	}
	return b.WhereGroup(func(g *model.Builder[M]) *model.Builder[M] {
		for _, f := range frags {
			g = g.OrWhereRaw(f.SQL, f.Args...)
		}
		for _, f := range filters {
			g = g.OrWhereRelation(f.relation, f.column, f.op, f.value)
		}
		return g
	}), nil
}
