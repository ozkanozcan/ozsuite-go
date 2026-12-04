package revisionable

import "strings"

const idSuffix = "_id"

// IsRelatedKey reports whether key names a foreign key: it ends with "_id".
func IsRelatedKey(key string) bool { return strings.HasSuffix(key, idSuffix) }

// RelatedName returns the relation name of a foreign key: "plan_id" is
// "plan". Other keys are returned unchanged.
func RelatedName(key string) string { return strings.TrimSuffix(key, idSuffix) }

// FieldName returns the name to show for the changed column. A name from
// FormattedFieldNames wins. Otherwise a key that contains "_id" after its first
// character has every "_id" removed ("plan_id" is "plan"), and any other key
// is shown as it is.
func FieldName(key string, opts Options) string {
	if name := opts.FormattedFieldNames[key]; name != "" && name != "0" {
		return name
	}
	if i := strings.Index(key, idSuffix); i > 0 {
		return strings.ReplaceAll(key, idSuffix, "")
	}
	return key
}

// RelatedKind says what the row behind a foreign key turned out to be.
type RelatedKind int

const (
	// NotRelated means the column is not a relation: show the stored value.
	NotRelated RelatedKind = iota
	// Named means the related row has an identifying name.
	Named
	// Missing means the related row is gone: show UnknownString.
	Missing
	// Empty means the stored value is empty: show NullString.
	Empty
)

// Related is the outcome of resolving a foreign key.
type Related struct {
	Kind RelatedKind
	// Name is the identifying name when Kind is Named.
	Name string
}

// DisplayValue returns the text to show for a stored value, with the
// formatters of opts applied. A relation that resolved to a name shows the name
// (formatted with the column's formatter), a missing one UnknownString, an
// empty one NullString. accessor is the result of the model's accessor for the
// column, when it has one: it replaces the stored value.
func DisplayValue(key string, raw *string, opts Options, related Related, accessor *string) *string {
	switch related.Kind {
	case Empty:
		return Str(opts.NullString)
	case Missing:
		return FormatValue(key, Str(opts.UnknownString), opts.FormattedFields)
	case Named:
		return FormatValue(key, Str(related.Name), opts.FormattedFields)
	}
	if accessor != nil {
		raw = accessor
	}
	return FormatValue(key, raw, opts.FormattedFields)
}
