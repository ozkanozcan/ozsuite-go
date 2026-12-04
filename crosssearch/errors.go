package crosssearch

import "errors"

// Errors of the package. They are wrapped with details, so test them with
// errors.Is.
var (
	// ErrUnsupportedDriver means a database driver name that is not SQLite,
	// MySQL, MariaDB or PostgreSQL.
	ErrUnsupportedDriver = errors.New("crosssearch: unsupported database driver")
	// ErrInvalidIdentifier means a table or column name that is not a plain
	// identifier (letters, digits and underscores).
	ErrInvalidIdentifier = errors.New("crosssearch: invalid identifier")
	// ErrNoSources means a search without any model to search through.
	ErrNoSources = errors.New("crosssearch: no models to search through")
	// ErrNoColumns means a source without columns, which cannot be searched.
	ErrNoColumns = errors.New("crosssearch: no columns to search through")
	// ErrUnknownRelation means a column through a relation that the source
	// does not define.
	ErrUnknownRelation = errors.New("crosssearch: unknown relation")
	// ErrRelevanceRelation means ordering by relevance on a source that
	// searches through a relation. Relevance counts occurrences in the
	// columns of the row itself, as in the PHP package.
	ErrRelevanceRelation = errors.New("crosssearch: cannot order by relevance when searching through relations")
	// ErrUnsupported means an option that the database or the kind of
	// column cannot do, such as full-text search through a relation in the
	// Laravel Go adapter.
	ErrUnsupported = errors.New("crosssearch: unsupported option")
	// ErrInvalidOption means an option value that cannot be used, such as a
	// column cast that is not a type name.
	ErrInvalidOption = errors.New("crosssearch: invalid option")
)
