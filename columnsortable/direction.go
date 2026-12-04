package columnsortable

import "strings"

// Direction is a sort direction.
type Direction string

// The two directions.
const (
	Asc  Direction = "asc"
	Desc Direction = "desc"
)

// String returns "asc" or "desc".
func (d Direction) String() string { return string(d) }

// Reverse returns the other direction.
func (d Direction) Reverse() Direction {
	if d == Desc {
		return Asc
	}

	return Desc
}

// ParseDirection parses asc or desc in any letter case, as the query scope does
// (strtolower in PHP).
func ParseDirection(s string) (Direction, bool) {
	switch strings.ToLower(s) {
	case "asc":
		return Asc, true
	case "desc":
		return Desc, true
	}

	return "", false
}

// ParseDirectionExact parses exactly asc or desc, as the link helper does when
// it decides whether a column is sorted now.
func ParseDirectionExact(s string) (Direction, bool) {
	switch s {
	case "asc":
		return Asc, true
	case "desc":
		return Desc, true
	}

	return "", false
}
