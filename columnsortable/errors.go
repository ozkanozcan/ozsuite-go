package columnsortable

import (
	"errors"
	"fmt"
)

// Errors of sorting and of building sortable links. The first three mirror the
// codes of the PHP ColumnSortableException; see [Code]. They are caused by user
// input (the sort query parameter), so catch them and answer with a 400 or
// ignore the sorting.
var (
	// ErrMalformedSort means the sort parameter does not split into one relation
	// and one column, as in sort=detail..phone_number (PHP code 0).
	ErrMalformedSort = errors.New("columnsortable: malformed sort parameter")
	// ErrUnknownRelation means the relation is not declared on the model (code 1).
	ErrUnknownRelation = errors.New("columnsortable: not a sortable relation")
	// ErrNotJoinable means the relation is declared but cannot be joined for
	// sorting, such as a has-many relation (code 2).
	ErrNotJoinable = errors.New("columnsortable: relation cannot be joined for sorting")
	// ErrInvalidOption means an option has a value that makes no sense.
	ErrInvalidOption = errors.New("columnsortable: invalid option")
)

// Code returns the code of the PHP ColumnSortableException that err
// corresponds to: 0 malformed parameter, 1 relation not accepted, 2 relation
// not joinable. It reports false for any other error.
func Code(err error) (int, bool) {
	switch {
	case errors.Is(err, ErrMalformedSort):
		return 0, true
	case errors.Is(err, ErrUnknownRelation):
		return 1, true
	case errors.Is(err, ErrNotJoinable):
		return 2, true
	}

	return 0, false
}

func malformed(sort string) error { return fmt.Errorf("%w: %q", ErrMalformedSort, sort) }

func unknownRelation(name string) error { return fmt.Errorf("%w: %q", ErrUnknownRelation, name) }

func notJoinable(name, kind string) error {
	return fmt.Errorf("%w: %q is a %s relation", ErrNotJoinable, name, kind)
}

func invalidOption(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidOption, fmt.Sprintf(format, args...))
}
