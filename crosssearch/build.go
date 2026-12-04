package crosssearch

import (
	"fmt"
	"strings"
)

// Column names of the combined query.
const (
	// ColumnSource is the column that holds the position of the model.
	ColumnSource = "cs_source"
	// ColumnKey is the column that holds the primary key.
	ColumnKey = "cs_key"
	// ColumnSort is the column that holds the order column.
	ColumnSort = "cs_sort"
	// ColumnModel is the column that holds the OrderByModel position.
	ColumnModel = "cs_model"
	// ColumnTerms is the column that holds the relevance (count of terms),
	// present when ordering by relevance.
	ColumnTerms = "cs_terms"
	// UnionAlias is the alias of the combined query.
	UnionAlias = "cs_union"

	colSource = ColumnSource
	colKey    = ColumnKey
	colSort   = ColumnSort
	colModel  = ColumnModel
	colTerms  = ColumnTerms
	union     = UnionAlias
)

func cast(expr, to string) string {
	if to == "" {
		return expr
	}
	return "CAST(" + expr + " AS " + to + ")"
}

// KeyExpr returns the SQL of a key column (already quoted and qualified),
// cast when KeyCast is set.
func (o Options) KeyExpr(quoted string) string { return cast(quoted, o.KeyCast) }

// OrderExpr returns the SQL of an order column (already quoted and
// qualified), cast to OrderCast, to text on PostgreSQL by default.
func (o Options) OrderExpr(d Dialect, quoted string) string {
	to := o.OrderCast
	if to == "" && d == Postgres {
		to = "text"
	}
	return cast(quoted, to)
}

// ModelPosition returns the OrderByModel position of the model called name:
// its index in the list, or the length of the list when it is not listed.
func (o Options) ModelPosition(name string) int {
	for n, listed := range o.OrderByModel {
		if listed == name {
			return n
		}
	}
	return len(o.OrderByModel)
}

// OrderBySQL returns the ORDER BY clause (without the words ORDER BY) for the
// combined query. relevance says whether the relevance column is present.
func (o Options) OrderBySQL(d Dialect, relevance bool) string {
	dir := "ASC"
	if o.Order == OrderDesc {
		dir = "DESC"
	}
	var parts []string
	if len(o.OrderByModel) > 0 {
		parts = append(parts, d.quote(colModel)+" "+dir)
	}
	if relevance {
		parts = append(parts, d.quote(colTerms)+" DESC")
	} else {
		parts = append(parts, d.quote(colSort)+" "+dir)
	}
	parts = append(parts, d.quote(colSource)+" ASC", d.quote(colKey)+" ASC")
	return strings.Join(parts, ", ")
}

// sourceCondition builds the WHERE condition of a source for the terms, or
// false when every row matches.
func (s *Searcher) sourceCondition(src Source, p *Prepared) (Fragment, bool, error) {
	if p.Empty() {
		return Fragment{}, false, nil
	}
	groups, err := src.groups()
	if err != nil {
		return Fragment{}, false, err
	}
	if len(groups) == 0 {
		return Fragment{}, false, fmt.Errorf("%w [%s]", ErrNoColumns, src.name())
	}
	d := s.dialect
	var parts []string
	var args []any
	for _, g := range groups {
		inner := func(alias string) (Fragment, bool, error) {
			quoted := make([]string, len(g.columns))
			for i, c := range g.columns {
				quoted[i] = d.quote(alias) + "." + d.quote(c)
			}
			return s.groupCondition(p, src, quoted)
		}
		var f Fragment
		var ok bool
		if len(g.path) == 0 {
			f, ok, err = inner(src.Table)
		} else {
			f, ok, err = s.exists(src.Table, src.Relations, g.path, 0, inner)
		}
		if err != nil {
			return Fragment{}, false, err
		}
		if ok {
			parts = append(parts, f.SQL)
			args = append(args, f.Args...)
		}
	}
	if len(parts) == 0 {
		return Fragment{}, false, nil
	}
	return Fragment{SQL: orGroup(parts), Args: args}, true, nil
}

func (s *Searcher) groupCondition(p *Prepared, src Source, quoted []string) (Fragment, bool, error) {
	if src.FullText != nil {
		return p.fullText(quoted, *src.FullText)
	}
	var parts []string
	var args []any
	for _, q := range quoted {
		f, ok := p.condition(q)
		if ok {
			parts = append(parts, f.SQL)
			args = append(args, f.Args...)
		}
	}
	if len(parts) == 0 {
		return Fragment{}, false, nil
	}
	return Fragment{SQL: orGroup(parts), Args: args}, true, nil
}

// exists wraps the condition of the columns of a relation in EXISTS
// subqueries, one per relation of the path.
func (s *Searcher) exists(parent string, rels map[string]Relation, path []string, depth int, inner func(alias string) (Fragment, bool, error)) (Fragment, bool, error) {
	d := s.dialect
	rel, ok := rels[path[0]]
	if !ok {
		return Fragment{}, false, fmt.Errorf("%w [%s]", ErrUnknownRelation, path[0])
	}
	foreign := rel.ForeignKey
	if rel.Pivot != nil {
		foreign = orDefault(foreign, "id")
	}
	for _, name := range []string{rel.Table, foreign, orDefault(rel.OwnerKey, "id")} {
		if !isIdentifier(name) {
			return Fragment{}, false, fmt.Errorf("%w [relation %s: %q]", ErrInvalidIdentifier, path[0], name)
		}
	}
	alias := fmt.Sprintf("cs_r%d", depth+1)
	var body Fragment
	var has bool
	var err error
	if len(path) == 1 {
		body, has, err = inner(alias)
	} else {
		body, has, err = s.exists(alias, rel.Relations, path[1:], depth+1, inner)
	}
	if err != nil || !has {
		return Fragment{}, false, err
	}
	owner := d.quote(parent) + "." + d.quote(orDefault(rel.OwnerKey, "id"))
	var from, link string
	if rel.Pivot == nil {
		from = d.quote(rel.Table) + " AS " + d.quote(alias)
		link = d.quote(alias) + "." + d.quote(foreign) + " = " + owner
	} else {
		pv := rel.Pivot
		for _, name := range []string{pv.Table, pv.ParentKey, pv.RelatedKey} {
			if !isIdentifier(name) {
				return Fragment{}, false, fmt.Errorf("%w [pivot of %s: %q]", ErrInvalidIdentifier, path[0], name)
			}
		}
		pa := fmt.Sprintf("cs_p%d", depth+1)
		relatedKey := foreign
		from = d.quote(rel.Table) + " AS " + d.quote(alias) + " INNER JOIN " + d.quote(pv.Table) + " AS " + d.quote(pa) +
			" ON " + d.quote(pa) + "." + d.quote(pv.RelatedKey) + " = " + d.quote(alias) + "." + d.quote(relatedKey)
		link = d.quote(pa) + "." + d.quote(pv.ParentKey) + " = " + owner
	}
	return Fragment{
		SQL:  "EXISTS (SELECT 1 FROM " + from + " WHERE " + link + " AND " + body.SQL + ")",
		Args: body.Args,
	}, true, nil
}

// unionQuery builds the UNION ALL of the per-model selects.
func (s *Searcher) unionQuery(p *Prepared, withTerms bool) (string, []any, error) {
	d := s.dialect
	var selects []string
	var args []any
	relevance := withTerms && s.opts.Order == OrderRelevance && !p.Empty()
	for i, src := range s.sources {
		if err := src.validate(); err != nil {
			return "", nil, err
		}
		cond, hasCond, err := s.sourceCondition(src, p)
		if err != nil {
			return "", nil, err
		}
		modelOrder := s.opts.ModelPosition(src.name())
		table := d.quote(src.Table)
		key := s.opts.KeyExpr(table + "." + d.quote(src.key()))
		sortc := s.opts.OrderExpr(d, table+"."+d.quote(src.order()))
		cols := fmt.Sprintf("%d AS %s, %s AS %s, %s AS %s, %d AS %s", i, d.quote(colSource), key, d.quote(colKey), sortc, d.quote(colSort), modelOrder, d.quote(colModel))
		if relevance {
			if src.hasRelationColumns() {
				return "", nil, fmt.Errorf("%w [%s]", ErrRelevanceRelation, src.name())
			}
			quoted := make([]string, len(src.Columns))
			for n, c := range src.Columns {
				quoted[n] = table + "." + d.quote(c)
			}
			f, _ := p.relevance(quoted)
			cols += ", " + f.SQL + " AS " + d.quote(colTerms)
			args = append(args, f.Args...)
		}
		sql := "SELECT " + cols + " FROM " + table
		var where []string
		if hasCond {
			where = append(where, cond.SQL)
			args = append(args, cond.Args...)
		}
		if src.Where != "" {
			where = append(where, "("+src.Where+")")
			args = append(args, src.Args...)
		}
		if len(where) > 0 {
			sql += " WHERE " + strings.Join(where, " AND ")
		}
		selects = append(selects, sql)
	}
	return strings.Join(selects, " UNION ALL "), args, nil
}

func (s *Searcher) check() error {
	if !s.dialect.Valid() {
		return fmt.Errorf("%w [%s]", ErrUnsupportedDriver, s.dialect)
	}
	if len(s.sources) == 0 {
		return ErrNoSources
	}
	return s.opts.validate()
}

// rowsQuery compiles the query that returns the hits.
func (s *Searcher) rowsQuery(terms string, limit, offset int) (string, []any, bool, error) {
	if err := s.check(); err != nil {
		return "", nil, false, err
	}
	p, err := s.opts.Prepare(s.dialect, terms)
	if err != nil {
		return "", nil, false, err
	}
	u, args, err := s.unionQuery(p, true)
	if err != nil {
		return "", nil, false, err
	}
	relevance := s.opts.Order == OrderRelevance && !p.Empty()
	d := s.dialect
	cols := []string{colSource, colKey, colSort, colModel}
	if relevance {
		cols = append(cols, colTerms)
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = d.quote(c)
	}
	sql := "SELECT " + strings.Join(quoted, ", ") + " FROM (" + u + ") AS " + d.quote(union) + " ORDER BY " + s.opts.OrderBySQL(d, relevance)
	if limit > 0 {
		sql += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	}
	return d.rebind(sql), args, relevance, nil
}

// countQuery compiles the count of all hits, or of the hits per model.
func (s *Searcher) countQuery(terms string, perSource bool) (string, []any, error) {
	if err := s.check(); err != nil {
		return "", nil, err
	}
	p, err := s.opts.Prepare(s.dialect, terms)
	if err != nil {
		return "", nil, err
	}
	u, args, err := s.unionQuery(p, false)
	if err != nil {
		return "", nil, err
	}
	d := s.dialect
	var sql string
	if perSource {
		sql = "SELECT " + d.quote(colSource) + ", COUNT(*) FROM (" + u + ") AS " + d.quote(union) + " GROUP BY " + d.quote(colSource) + " ORDER BY " + d.quote(colSource)
	} else {
		sql = "SELECT COUNT(*) FROM (" + u + ") AS " + d.quote(union)
	}
	return d.rebind(sql), args, nil
}
