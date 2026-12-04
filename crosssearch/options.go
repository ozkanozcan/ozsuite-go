package crosssearch

import (
	"fmt"
	"regexp"
)

// Match is how a term is compared with a column.
type Match int

const (
	// MatchLike compares with LIKE; wildcards are added around the term as
	// the options say. This is the default.
	MatchLike Match = iota
	// MatchExact compares with =.
	MatchExact
	// MatchSounds finds terms that sound alike: SOUNDS LIKE on MySQL,
	// similarity() > 0.3 on PostgreSQL (extension pg_trgm) and a set of
	// phonetic LIKE patterns on SQLite.
	MatchSounds
)

// Order is how the combined results are sorted.
type Order int

const (
	// OrderAsc sorts by the order column of each model, ascending. This is
	// the default.
	OrderAsc Order = iota
	// OrderDesc sorts by the order column of each model, descending.
	OrderDesc
	// OrderRelevance sorts by the number of times the terms occur in the
	// searched columns, most first. Searching through relations is not
	// supported with it.
	OrderRelevance
)

// Options are the settings of a search. DefaultOptions has the defaults of
// the PHP package; the zero value is not usable as it lacks the end wildcard.
type Options struct {
	// Match is how terms are compared (default MatchLike).
	Match Match
	// BeginWildcard puts a % before every term (default false).
	BeginWildcard bool
	// EndWildcard puts a % after every term (default true).
	EndWildcard bool
	// IgnoreCase lowercases the terms and the columns before comparing
	// (default false).
	IgnoreCase bool
	// EscapeLike treats % and _ typed in a term as the characters themselves
	// instead of wildcards (default false, as in the PHP package).
	EscapeLike bool
	// DontParseTerm keeps the whole input as one term instead of splitting it
	// on spaces and quotes (default false).
	DontParseTerm bool
	// Order is how results are sorted (default OrderAsc).
	Order Order
	// OrderByModel sorts the results first by the position of their model's
	// name in this list; models that are not listed come last.
	OrderByModel []string
	// KeyCast is an SQL type to cast the key columns to, such as "text" or
	// "varchar(36)". Needed only when the sources have key columns of
	// different types and the database refuses to union them (PostgreSQL).
	KeyCast string
	// OrderCast is an SQL type to cast the order columns to. It defaults to
	// "text" on PostgreSQL, which refuses to union a timestamp with a number,
	// and to no cast elsewhere. Set it, such as "timestamp", when all order
	// columns have that type and a text order would sort wrongly.
	OrderCast string
}

// DefaultOptions returns the defaults: LIKE with an end wildcard, ascending.
func DefaultOptions() Options { return Options{EndWildcard: true} }

var castPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ ]*(\(\s*[0-9]+(\s*,\s*[0-9]+)?\s*\))?$`)

func checkCast(name, value string) error {
	if value != "" && !castPattern.MatchString(value) {
		return fmt.Errorf("%w: %s %q is not an SQL type name", ErrInvalidOption, name, value)
	}
	return nil
}

func (o Options) validate() error {
	if o.Match < MatchLike || o.Match > MatchSounds {
		return fmt.Errorf("%w: unknown match %d", ErrInvalidOption, o.Match)
	}
	if o.Order < OrderAsc || o.Order > OrderRelevance {
		return fmt.Errorf("%w: unknown order %d", ErrInvalidOption, o.Order)
	}
	if err := checkCast("KeyCast", o.KeyCast); err != nil {
		return err
	}
	return checkCast("OrderCast", o.OrderCast)
}

// FullTextMode is how a MySQL full-text search reads the terms.
type FullTextMode int

const (
	// FullTextNatural is natural language mode (default).
	FullTextNatural FullTextMode = iota
	// FullTextBoolean is boolean mode, with + - and * operators.
	FullTextBoolean
)

// FullTextOptions tune the full-text search of a source.
type FullTextOptions struct {
	// Mode is the MySQL search mode (default natural language).
	Mode FullTextMode
	// Expanded searches with query expansion on MySQL.
	Expanded bool
	// Language is the PostgreSQL text search configuration (default
	// "english").
	Language string
}
