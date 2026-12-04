package crosssearch

import (
	"fmt"
	"strings"
)

// Fragment is a piece of SQL with its ? placeholders and their values.
type Fragment struct {
	SQL  string
	Args []any
}

// Prepared holds the search terms of one search, ready to turn into SQL
// conditions for the columns of a model. Build it with Options.Prepare.
type Prepared struct {
	d     Dialect
	opts  Options
	raw   string
	words []string
}

// Prepare parses terms, lowercasing them when IgnoreCase is set, and returns
// what is needed to build conditions. Empty terms are allowed: the result is
// Empty and every model matches.
func (o Options) Prepare(d Dialect, terms string) (*Prepared, error) {
	if !d.Valid() {
		return nil, fmt.Errorf("%w [%s]", ErrUnsupportedDriver, d)
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	var words []string
	if o.DontParseTerm {
		if strings.TrimSpace(terms) != "" {
			words = []string{terms}
		}
	} else {
		words = ParseTerms(terms)
	}
	if o.IgnoreCase {
		for i, w := range words {
			words[i] = strings.ToLower(w)
		}
	}
	return &Prepared{d: d, opts: o, raw: terms, words: words}, nil
}

// Empty reports whether there is nothing to search for.
func (p *Prepared) Empty() bool { return len(p.words) == 0 }

// Words returns the terms without wildcards, lowercased when IgnoreCase is
// set.
func (p *Prepared) Words() []string { return append([]string(nil), p.words...) }

// Raw returns the input the terms were parsed from.
func (p *Prepared) Raw() string { return p.raw }

// Condition returns the condition that matches when any term matches column:
// LIKE, =, LOWER(column) LIKE or a sound-alike test, as the options say. The
// column is a plain identifier path such as title or posts.title. It reports
// false when there are no terms.
func (p *Prepared) Condition(column string) (Fragment, bool, error) {
	q, err := p.d.Quote(column)
	if err != nil {
		return Fragment{}, false, err
	}
	f, ok := p.condition(q)
	return f, ok, nil
}

func (p *Prepared) condition(q string) (Fragment, bool) {
	if p.Empty() {
		return Fragment{}, false
	}
	var parts []string
	var args []any
	for _, w := range p.words {
		f := p.termCondition(q, w)
		parts = append(parts, f.SQL)
		args = append(args, f.Args...)
	}
	return Fragment{SQL: orGroup(parts), Args: args}, true
}

func orGroup(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func (p *Prepared) termCondition(q, word string) Fragment {
	col := q
	if p.opts.IgnoreCase {
		col = "LOWER(" + q + ")"
	}
	switch p.opts.Match {
	case MatchExact:
		return Fragment{col + " = ?", []any{word}}
	case MatchSounds:
		return p.soundsLike(q, strings.ReplaceAll(word, "%", ""))
	}
	pattern := word
	if p.opts.EscapeLike {
		pattern = escapeLike(word)
	}
	if p.opts.BeginWildcard {
		pattern = "%" + pattern
	}
	if p.opts.EndWildcard {
		pattern += "%"
	}
	return Fragment{col + " LIKE ?" + p.escapeClause(), []any{pattern}}
}

func (p *Prepared) escapeClause() string {
	if p.opts.EscapeLike {
		return " ESCAPE '!'"
	}
	return ""
}

func (p *Prepared) soundsLike(q, word string) Fragment {
	switch p.d {
	case MySQL:
		return Fragment{q + " SOUNDS LIKE ?", []any{word}}
	case Postgres:
		return Fragment{"similarity(" + q + ", ?) > 0.3", []any{word}}
	}
	var parts []string
	var args []any
	for _, pattern := range soundexPatterns(word) {
		if p.opts.EscapeLike && !strings.HasPrefix(pattern, "%") {
			pattern = escapeLike(pattern)
		}
		parts = append(parts, "LOWER("+q+") LIKE ?"+p.escapeClause())
		args = append(args, pattern)
	}
	return Fragment{SQL: orGroup(parts), Args: args}
}

// soundexPatterns are the phonetic variants SQLite, which has no SOUNDEX,
// is asked to match: the term, its ph/f, c/k and s/z swaps, its first three
// letters and its last two.
func soundexPatterns(term string) []string {
	term = strings.ToLower(term)
	// Simultaneous swaps. The PHP package replaces one pair after the
	// other, which turns the ph/f swap back into the original term.
	swap := func(s string, pairs ...string) string {
		return strings.NewReplacer(pairs...).Replace(s)
	}
	runes := []rune(term)
	head, tail := runes, runes
	if len(head) > 3 {
		head = head[:3]
	}
	if len(tail) > 2 {
		tail = tail[len(tail)-2:]
	}
	candidates := []string{
		term,
		swap(term, "ph", "f", "f", "ph"),
		swap(term, "c", "k", "k", "c"),
		swap(term, "s", "z", "z", "s"),
		"%" + string(head) + "%",
		"%" + string(tail) + "%",
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range candidates {
		if c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// Relevance returns an SQL expression that counts how many times the terms
// occur in columns, to sort the best matches first. Columns must hold text.
// It reports false when there are no terms.
func (p *Prepared) Relevance(columns []string) (Fragment, bool, error) {
	quoted, err := p.quoteAll(columns)
	if err != nil {
		return Fragment{}, false, err
	}
	f, ok := p.relevance(quoted)
	return f, ok, nil
}

func (p *Prepared) quoteAll(columns []string) ([]string, error) {
	out := make([]string, len(columns))
	for i, c := range columns {
		q, err := p.d.Quote(c)
		if err != nil {
			return nil, err
		}
		out[i] = q
	}
	return out, nil
}

func (p *Prepared) relevance(quoted []string) (Fragment, bool) {
	if p.Empty() || len(quoted) == 0 {
		return Fragment{SQL: "0"}, false
	}
	length := p.d.lengthFunc()
	var parts []string
	var args []any
	for _, q := range quoted {
		for _, w := range p.words {
			lw := strings.ToLower(w)
			parts = append(parts, fmt.Sprintf("COALESCE(%[1]s(LOWER(%[2]s)) - %[1]s(REPLACE(LOWER(%[2]s), ?, ?)), 0)", length, q))
			args = append(args, lw, dropFirstRune(lw))
		}
	}
	return Fragment{SQL: strings.Join(parts, " + "), Args: args}, true
}

// FullText returns the full-text condition for columns: MATCH ... AGAINST on
// MySQL, to_tsvector @@ to_tsquery on PostgreSQL and a LIKE based simulation
// on SQLite. The terms are the raw input, so + and - mark required and
// excluded words. It reports false when the input holds no usable word.
func (p *Prepared) FullText(columns []string, opts FullTextOptions) (Fragment, bool, error) {
	quoted, err := p.quoteAll(columns)
	if err != nil {
		return Fragment{}, false, err
	}
	return p.fullText(quoted, opts)
}

func (p *Prepared) fullText(quoted []string, opts FullTextOptions) (Fragment, bool, error) {
	if len(quoted) == 0 {
		return Fragment{}, false, ErrNoColumns
	}
	if strings.TrimSpace(p.raw) == "" {
		return Fragment{}, false, nil
	}
	switch p.d {
	case MySQL:
		mode := "IN NATURAL LANGUAGE MODE"
		switch {
		case opts.Mode == FullTextBoolean && opts.Expanded:
			return Fragment{}, false, fmt.Errorf("%w: MySQL cannot expand a boolean mode full-text query", ErrUnsupported)
		case opts.Mode == FullTextBoolean:
			mode = "IN BOOLEAN MODE"
		case opts.Expanded:
			mode += " WITH QUERY EXPANSION"
		}
		return Fragment{"MATCH (" + strings.Join(quoted, ", ") + ") AGAINST (? " + mode + ")", []any{p.raw}}, true, nil
	case Postgres:
		return p.postgresFullText(quoted, opts)
	}
	return p.sqliteFullText(quoted), true, nil
}

// splitFullText splits input into the words that must match and the words
// that must not, by their + and - prefixes.
func splitFullText(input string) (positive, negative []string) {
	for _, field := range strings.Fields(input) {
		switch {
		case strings.HasPrefix(field, "-"):
			if w := strings.TrimLeft(field, "-"); w != "" {
				negative = append(negative, w)
			}
		default:
			if w := strings.TrimLeft(field, "+"); w != "" {
				positive = append(positive, w)
			}
		}
	}
	return positive, negative
}

func (p *Prepared) sqliteFullText(quoted []string) Fragment {
	positive, negative := splitFullText(p.raw)
	var parts []string
	var args []any
	like := func(word string) string {
		if p.opts.EscapeLike {
			word = escapeLike(word)
		}
		return "%" + word + "%"
	}
	for _, w := range positive {
		var any1 []string
		for _, q := range quoted {
			any1 = append(any1, q+" LIKE ?"+p.escapeClause())
			args = append(args, like(w))
		}
		parts = append(parts, orGroup(any1))
	}
	for _, w := range negative {
		for _, q := range quoted {
			parts = append(parts, "COALESCE("+q+", '') NOT LIKE ?"+p.escapeClause())
			args = append(args, like(w))
		}
	}
	if len(parts) == 0 {
		return Fragment{}
	}
	return Fragment{SQL: "(" + strings.Join(parts, " AND ") + ")", Args: args}
}

func tsSanitize(word string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("&|!():*<>'\"\\", r) || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, word)
}

func (p *Prepared) postgresFullText(quoted []string, opts FullTextOptions) (Fragment, bool, error) {
	language := opts.Language
	if language == "" {
		language = "english"
	}
	if !isIdentifier(language) {
		return Fragment{}, false, fmt.Errorf("%w: %q is not a text search configuration name", ErrInvalidOption, language)
	}
	positive, negative := splitFullText(p.raw)
	var parts []string
	for _, w := range positive {
		if s := tsSanitize(w); s != "" {
			parts = append(parts, s+":*")
		}
	}
	for _, w := range negative {
		if s := tsSanitize(w); s != "" {
			parts = append(parts, "!"+s+":*")
		}
	}
	if len(parts) == 0 {
		return Fragment{}, false, nil
	}
	vectors := make([]string, len(quoted))
	for i, q := range quoted {
		vectors[i] = "COALESCE(" + q + ", '')"
	}
	sql := "to_tsvector('" + language + "', " + strings.Join(vectors, " || ' ' || ") + ") @@ to_tsquery('" + language + "', ?)"
	return Fragment{sql, []any{strings.Join(parts, " & ")}}, true, nil
}
