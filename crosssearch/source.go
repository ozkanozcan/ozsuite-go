package crosssearch

import (
	"fmt"
	"strings"
)

// Source is one model (table) to search through.
type Source struct {
	// Name labels the model in the results (Hit.Type) and in
	// Options.OrderByModel. Default: Table.
	Name string
	// Table is the table to search.
	Table string
	// KeyColumn is the primary key column (default "id").
	KeyColumn string
	// Columns are the columns to search. A column such as comments.body
	// searches the body column of the related table that the Relations entry
	// "comments" describes; comments.user.name goes through two relations.
	Columns []string
	// OrderColumn sorts the results of this model among the others (default
	// KeyColumn; the PHP package uses updated_at when the model has one).
	OrderColumn string
	// Relations describe the relations the columns go through.
	Relations map[string]Relation
	// FullText searches the columns with the database's full-text search
	// instead of LIKE (AddFullText in the PHP package). Nil means LIKE.
	FullText *FullTextOptions
	// Where is an extra SQL condition every searched row must meet, the
	// counterpart of passing a scoped query to the PHP add method, for
	// example "published = ?". Placeholders are ?, whatever the database.
	Where string
	// Args are the values of the placeholders in Where.
	Args []any
}

// Relation describes how a related table links to its parent.
//
// Without Pivot, rows of Table are related to the parent when
// Table.ForeignKey equals the parent's OwnerKey (default "id"):
//
//	// posts has many comments
//	Relation{Table: "comments", ForeignKey: "post_id"}
//	// posts belongs to a user (posts.user_id references users.id)
//	Relation{Table: "users", ForeignKey: "id", OwnerKey: "user_id"}
//
// With Pivot the two are linked through a pivot table: ForeignKey is the key
// column of Table that the pivot references (default "id") and OwnerKey the
// parent column the pivot references (default "id").
type Relation struct {
	// Table is the related table.
	Table string
	// ForeignKey is the column of Table that equals the parent's OwnerKey.
	ForeignKey string
	// OwnerKey is the column of the parent table (default "id").
	OwnerKey string
	// Pivot links a many-to-many relation.
	Pivot *Pivot
	// Relations describe the relations of the related table, for columns that
	// go through more than one relation.
	Relations map[string]Relation
}

// Pivot is the pivot table of a many-to-many relation.
type Pivot struct {
	// Table is the pivot table.
	Table string
	// ParentKey is the pivot column that holds the parent's key.
	ParentKey string
	// RelatedKey is the pivot column that holds the related table's key.
	RelatedKey string
}

func (s Source) name() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Table
}

func (s Source) key() string {
	if s.KeyColumn != "" {
		return s.KeyColumn
	}
	return "id"
}

func (s Source) order() string {
	if s.OrderColumn != "" {
		return s.OrderColumn
	}
	return s.key()
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// group is the columns of a source that sit on the same relation path.
type group struct {
	path    []string
	columns []string
}

// groups splits the columns by relation path, direct columns first.
func (s Source) groups() ([]group, error) {
	var out []group
	index := map[string]int{}
	for _, c := range s.Columns {
		parts := strings.Split(c, ".")
		path, column := parts[:len(parts)-1], parts[len(parts)-1]
		if !isIdentifier(column) {
			return nil, fmt.Errorf("%w [%s]", ErrInvalidIdentifier, c)
		}
		for _, seg := range path {
			if !isIdentifier(seg) {
				return nil, fmt.Errorf("%w [%s]", ErrInvalidIdentifier, c)
			}
		}
		k := strings.Join(path, ".")
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, group{path: path})
		}
		out[i].columns = append(out[i].columns, column)
	}
	return out, nil
}

func (s Source) hasRelationColumns() bool {
	for _, c := range s.Columns {
		if strings.Contains(c, ".") {
			return true
		}
	}
	return false
}

func (s Source) validate() error {
	if !isIdentifier(s.Table) {
		return fmt.Errorf("%w [table %q]", ErrInvalidIdentifier, s.Table)
	}
	for _, c := range []string{s.key(), s.order()} {
		if !isIdentifier(c) {
			return fmt.Errorf("%w [%s]", ErrInvalidIdentifier, c)
		}
	}
	if s.FullText != nil {
		if s.FullText.Language != "" && !isIdentifier(s.FullText.Language) {
			return fmt.Errorf("%w: %q is not a text search configuration name", ErrInvalidOption, s.FullText.Language)
		}
	}
	return nil
}
