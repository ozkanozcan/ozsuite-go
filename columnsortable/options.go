package columnsortable

import (
	"strings"
)

// JoinType is how the table of a relation sort is attached.
type JoinType string

// Join types.
const (
	// JoinLeft keeps parents without a related row (default).
	JoinLeft JoinType = "left"
	// JoinInner drops parents without a related row.
	JoinInner JoinType = "inner"
)

// ParseJoinType parses left, leftJoin, inner or join.
func ParseJoinType(s string) (JoinType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left", "leftjoin", "left_join", "":
		return JoinLeft, nil
	case "inner", "join":
		return JoinInner, nil
	}

	return "", invalidOption("%q is not a join type (left or inner)", s)
}

// TitleFormat is the function applied to link titles (formatting_function).
// A nil TitleFormat leaves titles alone.
type TitleFormat func(string) string

// The named formats, after the PHP functions of the same names.
var (
	// Ucfirst upper-cases the first ASCII letter (the default).
	Ucfirst TitleFormat = func(s string) string { return mapFirst(s, upperASCII) }
	// Lcfirst lower-cases the first ASCII letter.
	Lcfirst TitleFormat = func(s string) string { return mapFirst(s, lowerASCII) }
	// Ucwords upper-cases the first ASCII letter of every word.
	Ucwords TitleFormat = ucwords
	// Lower lower-cases everything.
	Lower TitleFormat = strings.ToLower
	// Upper upper-cases everything.
	Upper TitleFormat = strings.ToUpper
)

func upperASCII(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 32
	}

	return r
}

func lowerASCII(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}

	return r
}

func mapFirst(s string, fn func(rune) rune) string {
	for i, r := range s {
		return string(fn(r)) + s[i+len(string(r)):]
	}

	return ""
}

func ucwords(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if start {
			b.WriteRune(upperASCII(r))
		} else {
			b.WriteRune(r)
		}
		start = r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\f' || r == '\v'
	}

	return b.String()
}

// ParseTitleFormat returns the format named like the PHP function: none, null
// and the empty string turn formatting off (nil), then ucfirst, lcfirst,
// ucwords, strtolower (lower) and strtoupper (upper).
func ParseTitleFormat(name string) (TitleFormat, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "none", "null", "false":
		return nil, nil
	case "ucfirst":
		return Ucfirst, nil
	case "lcfirst":
		return Lcfirst, nil
	case "ucwords":
		return Ucwords, nil
	case "strtolower", "lower", "lowercase":
		return Lower, nil
	case "strtoupper", "upper", "uppercase":
		return Upper, nil
	}

	return nil, invalidOption("%q is not a title format (none, ucfirst, lcfirst, ucwords, strtolower, strtoupper)", name)
}

// ColumnType is one entry of the columns option: the column names of a type and
// the icon class they get when sorted.
type ColumnType struct {
	Name  string
	Rows  []string
	Class string
}

// Options are the framework-independent settings of sorting and links: every key
// of config/columnsortable.php. Start from [DefaultOptions].
type Options struct {
	// Columns are the column types and their icon classes. A later type wins
	// when a column is listed in several.
	Columns []ColumnType
	// EnableIcons renders an icon next to the link.
	EnableIcons bool
	// DefaultIconSet is the icon class of a sorted column of no type.
	DefaultIconSet string
	// SortableIcon is the icon class of a column that is not sorted.
	SortableIcon string
	// ClickableIcon puts the icon inside the anchor.
	ClickableIcon bool
	// IconTextSeparator is the text between link and icon.
	IconTextSeparator string
	// AscSuffix and DescSuffix are appended to the icon class of a sorted column.
	AscSuffix, DescSuffix string
	// AnchorClass is a class every anchor gets.
	AnchorClass string
	// ActiveAnchorClass is a class the anchor of the sorted column gets.
	ActiveAnchorClass string
	// DirectionAnchorClassPrefix prefixes the suffix to a class that names the
	// direction on the sorted column's anchor.
	DirectionAnchorClassPrefix string
	// URIRelationColumnSeparator separates relation and column in sort=relation.column.
	URIRelationColumnSeparator string
	// FormattingFunction is applied to link titles. Nil turns formatting off.
	FormattingFunction TitleFormat
	// FormatCustomTitles applies the formatting to custom titles too.
	FormatCustomTitles bool
	// InjectTitleAs adds the formatted title to the query under this key.
	InjectTitleAs string
	// AllowRequestModification makes a default sort visible to the links of the
	// same request.
	AllowRequestModification bool
	// DefaultDirection is the direction of a default sort and of an invalid direction.
	DefaultDirection Direction
	// DefaultDirectionUnsorted is the direction a link of an unsorted column points to.
	DefaultDirectionUnsorted Direction
	// DefaultFirstColumn uses the first sortable column as the default sort.
	DefaultFirstColumn bool
	// JoinType is the join of a relation sort.
	JoinType JoinType
	// OverrideQueryString lets a link's own query parameters win over the
	// current query string.
	OverrideQueryString bool
}

// DefaultOptions returns the defaults of the PHP config file.
func DefaultOptions() Options {
	return Options{
		Columns: []ColumnType{
			{Name: "alpha", Rows: []string{"description", "email", "name", "slug"}, Class: "fa fa-sort-alpha"},
			{Name: "amount", Rows: []string{"amount", "price"}, Class: "fa fa-sort-amount"},
			{Name: "numeric", Rows: []string{"created_at", "updated_at", "level", "id", "phone_number"}, Class: "fa fa-sort-numeric"},
		},
		EnableIcons:                true,
		DefaultIconSet:             "fa fa-sort",
		SortableIcon:               "fa fa-sort",
		IconTextSeparator:          " ",
		AscSuffix:                  "-asc",
		DescSuffix:                 "-desc",
		URIRelationColumnSeparator: ".",
		FormattingFunction:         Ucfirst,
		FormatCustomTitles:         true,
		AllowRequestModification:   true,
		DefaultDirection:           Asc,
		DefaultDirectionUnsorted:   Asc,
		JoinType:                   JoinLeft,
	}
}

// IconFor returns the icon class of a sorted column: the class of the last
// column type that lists it, or DefaultIconSet.
func (o Options) IconFor(column string) string {
	icon := o.DefaultIconSet
	for _, t := range o.Columns {
		for _, row := range t.Rows {
			if row == column {
				icon = t.Class
			}
		}
	}

	return icon
}

// FontAwesome5 returns the options with the Font Awesome 5 suffixes (-up and -down).
func (o Options) FontAwesome5() Options {
	o.AscSuffix, o.DescSuffix = "-up", "-down"

	return o
}
